// Package fill turns a scheme and one set of inputs into filled documents.
package fill

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"formfilling/internal/config"
	"formfilling/internal/docx"
	"formfilling/internal/xlsx"
)

// Target names the filled copy of a template: "<原文件名>_已填充<ext>" in outDir.
func Target(template, outDir string) string {
	base := filepath.Base(template)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	return filepath.Join(outDir, name+"_已填充"+strings.ToLower(ext))
}

// Targets returns the output path of every template of a scheme.
func Targets(templates []string, outDir string) []string {
	out := make([]string, len(templates))
	for i, t := range templates {
		out[i] = Target(t, outDir)
	}
	return out
}

// Existing returns the targets that already exist on disk, in scheme order, so
// the caller can ask before overwriting them.
func Existing(templates []string, outDir string) []string {
	var found []string
	for _, t := range Targets(templates, outDir) {
		if _, err := os.Stat(t); err == nil {
			found = append(found, t)
		}
	}
	return found
}

// Generate fills every template of scheme with values into outDir and returns
// the written paths. Templates that cannot be handled fail the whole run, and
// the error names the template.
func Generate(scheme config.Scheme, values map[string]string, outDir string) ([]string, error) {
	if len(scheme.TemplateFiles) == 0 {
		return nil, fmt.Errorf("scheme has no template files")
	}
	if outDir == "" {
		return nil, fmt.Errorf("no output folder chosen")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	written := make([]string, 0, len(scheme.TemplateFiles))
	for _, src := range scheme.TemplateFiles {
		dst := Target(src, outDir)
		ext := strings.ToLower(filepath.Ext(src))
		var err error
		switch ext {
		case ".docx":
			err = docx.Fill(src, dst, values)
		case ".xlsx":
			err = xlsx.Fill(src, dst, values)
		default:
			return written, fmt.Errorf("%s: unsupported template type %s", filepath.Base(src), ext)
		}
		if err != nil {
			return written, fmt.Errorf("%s: %w", filepath.Base(src), err)
		}
		written = append(written, dst)
	}
	return written, nil
}
