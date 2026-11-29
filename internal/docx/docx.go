// Package docx reads and rewrites Word (.docx) templates without a third-party
// dependency.
//
// Word splits the text of one paragraph across several runs as soon as a
// document is edited, so a placeholder such as {姓名} is often stored as
// "{姓" and "名}". This package concatenates the text of a whole paragraph
// before matching, then writes the replacement back into the runs that held
// the token, which keeps the formatting of the untouched text.
//
// Only the character data of w:t elements is touched: every other byte of the
// package is copied through unchanged, so styles, images, tables, text boxes,
// headers, footers, footnotes and content controls survive a round trip.
package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// tokenPattern matches a placeholder: a single brace pair around a name that
// holds no closing brace, as in {单位名称}.
const tokenPattern = `\{([^}]+)\}`

var tokenRe = regexp.MustCompile(tokenPattern)

// textParts lists the package parts this package rewrites.
func isTextPart(name string) bool {
	base := path.Base(name)
	if !strings.HasSuffix(base, ".xml") || strings.Contains(name, "/_rels/") {
		return false
	}
	switch base {
	case "document.xml", "footnotes.xml", "endnotes.xml":
		return true
	}
	return strings.HasPrefix(base, "header") || strings.HasPrefix(base, "footer")
}

// Placeholders returns the distinct placeholder names of a document, in the
// order they first appear.
func Placeholders(file string) ([]string, error) {
	seen := map[string]bool{}
	var names []string
	err := walk(file, func(text string) string {
		for _, m := range tokenRe.FindAllStringSubmatch(text, -1) {
			if name := m[1]; !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
		return text
	})
	return names, err
}

// Fill copies src to dst, replacing every placeholder that has a value in
// values. Placeholders without a value are left as they are.
func Fill(src, dst string, values map[string]string) error {
	return walkTo(src, dst, func(text string) string {
		return tokenRe.ReplaceAllStringFunc(text, func(token string) string {
			name := token[1 : len(token)-1]
			if v, ok := values[name]; ok {
				return v
			}
			return token
		})
	})
}

// Rename turns every {oldName} of file into {newName}, in place.
func Rename(file, oldName, newName string) error {
	from, to := "{"+oldName+"}", "{"+newName+"}"
	return walkTo(file, file, func(text string) string {
		return strings.ReplaceAll(text, from, to)
	})
}

// Delete removes every {name} of file, in place.
func Delete(file, name string) error {
	token := "{" + name + "}"
	return walkTo(file, file, func(text string) string {
		return strings.ReplaceAll(text, token, "")
	})
}

// walk rewrites file in memory through fn and writes it back.
func walk(file string, fn func(text string) string) error {
	return walkTo(file, file, fn)
}

// walkTo rewrites every text part of src through fn and writes the result to
// dst. src and dst may be the same file.
func walkTo(src, dst string, fn func(text string) string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer zr.Close()

	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("read %s: %w", f.Name, err)
		}
		raw, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return fmt.Errorf("read %s: %w", f.Name, err)
		}
		if isTextPart(f.Name) {
			if raw, err = rewritePart(raw, fn); err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
		}
		hdr := &zip.FileHeader{Name: f.Name, Method: f.Method, Modified: f.Modified}
		hdr.SetMode(f.Mode())
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		if _, err := w.Write(raw); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(dst, out.Bytes(), 0o644)
}

// run is the character data of one w:t element, and where it sits in the part.
type run struct {
	segs []span
	text string
}

type span struct{ begin, end int64 }

// paraBuf collects the runs of the paragraph being read.
type paraBuf struct {
	runs []*run
	open *run
	inT  bool
}

// rewritePart applies fn to the text of every paragraph of one XML part and
// returns the part with changed text written back.
func rewritePart(src []byte, fn func(text string) string) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(src))
	dec.Strict = false

	var (
		stack []*paraBuf
		edits []edit
		off   int64
	)
	flush := func() error {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		e, err := rewriteParagraph(b, fn)
		if err != nil {
			return err
		}
		edits = append(edits, e...)
		return nil
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		begin := off
		off = dec.InputOffset()
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) > 0 {
				b := stack[len(stack)-1]
				if t.Name.Local == "t" {
					b.inT = true
					b.open = &run{}
				}
				if t.Name.Local == "p" {
					stack = append(stack, &paraBuf{})
				}
			} else if t.Name.Local == "p" {
				stack = append(stack, &paraBuf{})
			}
		case xml.CharData:
			if len(stack) > 0 {
				b := stack[len(stack)-1]
				if b.inT && b.open != nil {
					b.open.segs = append(b.open.segs, span{begin: begin, end: off})
					b.open.text += string(t)
				}
			}
		case xml.EndElement:
			if len(stack) == 0 {
				continue
			}
			b := stack[len(stack)-1]
			switch t.Name.Local {
			case "t":
				if b.open != nil && b.inT {
					b.runs = append(b.runs, b.open)
				}
				b.open = nil
				b.inT = false
			case "p":
				if err := flush(); err != nil {
					return nil, err
				}
			}
		}
	}
	for len(stack) > 0 {
		if err := flush(); err != nil {
			return nil, err
		}
	}
	return applyEdits(src, edits), nil
}

// rewriteParagraph computes the replacement text of every run of one
// paragraph, given the paragraph's concatenated text run through fn.
func rewriteParagraph(b *paraBuf, fn func(string) string) ([]edit, error) {
	if len(b.runs) == 0 {
		return nil, nil
	}
	var sb strings.Builder
	for _, r := range b.runs {
		sb.WriteString(r.text)
	}
	old := sb.String()
	if old == "" {
		return nil, nil
	}
	next := fn(old)
	if next == old {
		return nil, nil
	}
	// The changed span is what sits between the common prefix and suffix; the
	// replacement goes into the run that holds its first character, so the
	// token keeps the formatting of that run.
	pre := commonPrefix(old, next)
	suf := commonSuffix(old[pre:], next[pre:])
	cutLo, cutHi := pre, len(old)-suf
	inserted := next[pre : len(next)-suf]

	var edits []edit
	placed := false
	for i, r := range b.runs {
		start := 0
		for j := 0; j < i; j++ {
			start += len(b.runs[j].text)
		}
		end := start + len(r.text)

		var piece strings.Builder
		if start < cutLo {
			piece.WriteString(old[start:min(end, cutLo)])
		}
		if !placed && cutLo >= start && (cutLo < end || (end == start && cutLo == start && i == len(b.runs)-1)) {
			piece.WriteString(inserted)
			placed = true
		}
		if end > cutHi {
			piece.WriteString(old[max(start, cutHi):end])
		}
		if piece.String() == r.text {
			continue
		}
		edits = append(edits, runEdits(r, piece.String())...)
	}
	return edits, nil
}

// runEdits replaces the character data of a run: the first segment carries the
// whole new text, later segments are emptied.
func runEdits(r *run, text string) []edit {
	if len(r.segs) == 0 {
		return nil
	}
	out := make([]edit, 0, len(r.segs))
	out = append(out, edit{begin: r.segs[0].begin, end: r.segs[0].end, text: escapeText(text)})
	for _, s := range r.segs[1:] {
		out = append(out, edit{begin: s.begin, end: s.end})
	}
	return out
}

type edit struct {
	begin, end int64
	text       string
}

func applyEdits(src []byte, edits []edit) []byte {
	if len(edits) == 0 {
		return src
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].begin < edits[j].begin })
	var out bytes.Buffer
	out.Grow(len(src))
	var at int64
	for _, e := range edits {
		if e.begin < at || e.end < e.begin || e.end > int64(len(src)) {
			continue
		}
		out.Write(src[at:e.begin])
		out.WriteString(e.text)
		at = e.end
	}
	out.Write(src[at:])
	return out.Bytes()
}

func escapeText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case utf8.RuneError:
			// Keep undecodable bytes out of the document.
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func commonPrefix(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	// Do not cut a UTF-8 sequence in half.
	for i > 0 && (a[i-1]&0xC0) == 0x80 {
		i--
	}
	return i
}

func commonSuffix(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for i < n && a[len(a)-1-i] == b[len(b)-1-i] {
		i++
	}
	for i > 0 && a[len(a)-i]&0xC0 == 0x80 {
		i--
	}
	return i
}
