package docx

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeDocx builds a minimal .docx whose document.xml is body.
func writeDocx(t *testing.T, body string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	w, err = zw.Create("[Content_Types].xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(`<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "t.docx")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const ns = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`

// splitDoc holds {姓名} across two runs, as Word does after an edit.
func splitDoc() string {
	return ns + `<w:p><w:r><w:t xml:space="preserve">甲方{姓</w:t></w:r>` +
		`<w:r><w:t>名}乙方</w:t></w:r><w:r><w:t>尾</w:t></w:r></w:p>` +
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>{单位名称}</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`</w:body></w:document>`
}

func TestPlaceholdersAcrossRuns(t *testing.T) {
	path := writeDocx(t, splitDoc())
	names, err := Placeholders(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"姓名", "单位名称"}
	if len(names) != len(want) {
		t.Fatalf("got %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("got %v, want %v", names, want)
		}
	}
}

func TestFillAcrossRuns(t *testing.T) {
	path := writeDocx(t, splitDoc())
	dst := filepath.Join(t.TempDir(), "out.docx")
	err := Fill(path, dst, map[string]string{"姓名": "张三", "单位名称": "某某公司"})
	if err != nil {
		t.Fatal(err)
	}
	left, err := Placeholders(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("placeholders left behind: %v", left)
	}
	zr, err := zip.OpenReader(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if _, err := b.ReadFrom(rc); err != nil {
			t.Fatal(err)
		}
		rc.Close()
		got := b.String()
		if !strings.Contains(got, "甲方") || !strings.Contains(got, "张三") ||
			!strings.Contains(got, "乙方") || !strings.Contains(got, "某某公司") {
			t.Fatalf("unexpected document: %s", got)
		}
		if strings.Contains(got, "{姓") || strings.Contains(got, "名}") {
			t.Fatalf("split token survived: %s", got)
		}
	}
}

func TestRenameAndDelete(t *testing.T) {
	path := writeDocx(t, splitDoc())
	if err := Rename(path, "单位名称", "客户名称"); err != nil {
		t.Fatal(err)
	}
	names, err := Placeholders(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, ",") != "姓名,客户名称" {
		t.Fatalf("after rename: %v", names)
	}
	if err := Delete(path, "姓名"); err != nil {
		t.Fatal(err)
	}
	names, err = Placeholders(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, ",") != "客户名称" {
		t.Fatalf("after delete: %v", names)
	}
}

// TestRealTemplates scans the sample documents the tool was built for.
func TestRealTemplates(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "templates")
	var checked int
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return filepath.SkipAll
			}
			return err
		}
		if info.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".docx") ||
			strings.HasPrefix(info.Name(), "~$") {
			return nil
		}
		names, err := Placeholders(p)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			return nil
		}
		checked++
		if len(names) == 0 {
			return nil
		}
		values := map[string]string{}
		for _, n := range names {
			values[n] = "测试" + n
		}
		dst := filepath.Join(t.TempDir(), "out.docx")
		if err := Fill(p, dst, values); err != nil {
			t.Errorf("%s: fill: %v", p, err)
			return nil
		}
		left, err := Placeholders(dst)
		if err != nil {
			t.Errorf("%s: rescan: %v", p, err)
			return nil
		}
		if len(left) != 0 {
			t.Errorf("%s: %d placeholders left after fill: %v", p, len(left), left)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Skip("no sample templates")
	}
	t.Logf("checked %d templates", checked)
}
