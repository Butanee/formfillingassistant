// Package fill turns a scheme and one set of inputs into filled documents,
// under the output folder the scheme names and the sub folder its folder
// placeholder names.
package fill

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"formfilling/internal/config"
	"formfilling/internal/docx"
	"formfilling/internal/xlsx"
)

// SanitizeFolder turns a filled value into a folder name Windows accepts: the
// characters a path cannot hold become '_', and the spaces and dots Windows
// drops from the end are dropped here too.
func SanitizeFolder(value string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(value) {
		switch r {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|':
			b.WriteRune('_')
		default:
			if r < 0x20 {
				b.WriteRune('_')
				continue
			}
			b.WriteRune(r)
		}
	}
	return strings.TrimRight(b.String(), ". ")
}

// Root is the folder the documents of a scheme go into: outDir, then the value
// of the scheme's folder placeholder as a sub folder. A scheme that names no
// folder placeholder writes straight into outDir, as it always did, and a blank
// value falls back to a timestamped name so no run is lost.
func Root(scheme config.Scheme, values map[string]string, outDir string) string {
	if scheme.FolderPlaceholder == "" {
		return outDir
	}
	name := SanitizeFolder(values[scheme.FolderPlaceholder])
	if name == "" {
		name = "未命名_" + time.Now().Format("20060102_150405")
	}
	return filepath.Join(outDir, name)
}

// Target names the filled copy of a template: "<原文件名>_已填充<ext>" in root.
func Target(template, root string) string {
	base := filepath.Base(template)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	return filepath.Join(root, name+"_已填充"+strings.ToLower(ext))
}

// Targets returns the output path of every template of a scheme.
func Targets(templates []string, root string) []string {
	out := make([]string, len(templates))
	for i, t := range templates {
		out[i] = Target(t, root)
	}
	return out
}

// Existing returns the targets that already exist on disk, in scheme order, so
// the caller can ask before overwriting them.
func Existing(templates []string, root string) []string {
	var found []string
	for _, t := range Targets(templates, root) {
		if _, err := os.Stat(t); err == nil {
			found = append(found, t)
		}
	}
	return found
}

// Generate fills every template of scheme with values into outDir, under the
// sub folder its folder placeholder names, and returns the written paths. A
// template that cannot be handled fails the whole run, and the error names it.
func Generate(scheme config.Scheme, values map[string]string, outDir string) ([]string, error) {
	if len(scheme.TemplateFiles) == 0 {
		return nil, fmt.Errorf("scheme has no template files")
	}
	if outDir == "" {
		return nil, fmt.Errorf("no output folder chosen")
	}
	root := Root(scheme, values, outDir)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	written := make([]string, 0, len(scheme.TemplateFiles))
	for _, src := range scheme.TemplateFiles {
		dst := Target(src, root)
		var err error
		switch strings.ToLower(filepath.Ext(src)) {
		case ".docx":
			err = docx.Fill(src, dst, values)
		case ".xlsx":
			err = xlsx.Fill(src, dst, values)
		default:
			return written, fmt.Errorf("%s: unsupported template type %s", filepath.Base(src), filepath.Ext(src))
		}
		if err != nil {
			return written, fmt.Errorf("%s: %w", filepath.Base(src), err)
		}
		written = append(written, dst)
	}
	return written, nil
}
