// Package office converts legacy WPS/Office files to OOXML and opens documents
// in WPS or Microsoft Office. Both operations go through PowerShell COM, so
// this package needs no COM library at build time.
package office

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// powerShell is the interpreter every COM call goes through.
const powerShell = "powershell.exe"

// Available reports whether powershell.exe can be started.
func Available() bool {
	return exec.Command(powerShell, "-NoProfile", "-NonInteractive", "-Command", "exit 0").Run() == nil
}

var (
	// wordLegacyExts are legacy word processing extensions, converted to .docx.
	wordLegacyExts = map[string]bool{".doc": true, ".wps": true, ".wpt": true}
	// sheetLegacyExts are legacy spreadsheet extensions, converted to .xlsx.
	sheetLegacyExts = map[string]bool{".xls": true, ".et": true}
	// ooxmlExts are already OOXML and need no conversion.
	ooxmlExts = map[string]bool{".docx": true, ".xlsx": true}
)

// conversion is one input path with the OOXML path it maps to.
type conversion struct {
	input  string // path as the caller passed it
	abs    string // absolute path handed to the script
	output string // OOXML path returned to the caller
	legacy bool   // true when the file must be converted through COM
}

// planConversions validates every path and maps it to its OOXML target.
func planConversions(paths []string) ([]conversion, error) {
	plan := make([]conversion, 0, len(paths))
	for _, p := range paths {
		ext := strings.ToLower(filepath.Ext(p))
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, fmt.Errorf("office: resolve %s: %w", p, err)
		}
		switch {
		case wordLegacyExts[ext], sheetLegacyExts[ext]:
			plan = append(plan, conversion{input: p, abs: abs, output: ooxmlPath(p, ext), legacy: true})
		case ooxmlExts[ext]:
			plan = append(plan, conversion{input: p, abs: abs, output: p})
		default:
			return nil, fmt.Errorf("office: unsupported file type %q: %s", ext, p)
		}
	}
	return plan, nil
}

// ooxmlPath swaps the legacy extension for its OOXML counterpart.
func ooxmlPath(p, ext string) string {
	if sheetLegacyExts[ext] {
		return p[:len(p)-len(ext)] + ".xlsx"
	}
	return p[:len(p)-len(ext)] + ".docx"
}

// conversionResult is one parsed OK/ERR line of a script report.
type conversionResult struct {
	ok      bool
	path    string // OK: resulting OOXML path
	message string // ERR: failure message
}

// ConvertToOOXML converts legacy Office files to .docx/.xlsx in place, next to
// the original, and returns the resulting paths in the same order as inputs.
// Already-OOXML inputs are returned unchanged. Unsupported inputs return an
// error naming the file.
func ConvertToOOXML(paths []string) ([]string, error) {
	plan, err := planConversions(paths)
	if err != nil {
		return nil, err
	}
	outputs := make([]string, len(plan))
	var legacy []string
	for i, c := range plan {
		outputs[i] = c.output
		if c.legacy {
			legacy = append(legacy, c.abs)
		}
	}
	if len(legacy) == 0 {
		return outputs, nil
	}

	stdout, stderr, runErr := runScript(convertScript, legacy)
	results, err := parseReport(stdout, len(legacy))
	if err != nil {
		return nil, fmt.Errorf("office: convert: %w (powershell: %v, stderr: %s)", err, runErr, strings.TrimSpace(stderr))
	}

	var failures []string
	for i, r := range results {
		if !r.ok {
			failures = append(failures, fmt.Sprintf("%s: %s", legacy[i], r.message))
		}
	}
	if runErr != nil && len(failures) == 0 {
		failures = append(failures, fmt.Sprintf("powershell exited with error: %v", runErr))
	}
	if len(failures) > 0 {
		return nil, fmt.Errorf("office: conversion failed: %s", strings.Join(failures, "; "))
	}
	return outputs, nil
}

// OpenDocument opens path in WPS or Word/Excel, whichever the system has.
func OpenDocument(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("office: open %s: %w", path, err)
	}
	st, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("office: open %s: %w", path, err)
	}
	if st.IsDir() {
		return fmt.Errorf("office: open %s: is a directory", path)
	}

	stdout, stderr, runErr := runScript(openScript, []string{abs})
	results, err := parseReport(stdout, 1)
	if err != nil {
		return fmt.Errorf("office: open %s: %w (powershell: %v, stderr: %s)", path, err, runErr, strings.TrimSpace(stderr))
	}
	if !results[0].ok {
		return fmt.Errorf("office: open %s: %s", path, results[0].message)
	}
	if runErr != nil {
		return fmt.Errorf("office: open %s: %w", path, runErr)
	}
	return nil
}

// parseReport reads the OK/ERR lines the scripts print, one per script input.
// Lines that are neither (Office apps sometimes chatter on stdout) are ignored.
func parseReport(stdout string, n int) ([]conversionResult, error) {
	results := make([]conversionResult, n)
	seen := make([]bool, n)
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimRight(line, "\r")
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) < 2 || (fields[0] != "OK" && fields[0] != "ERR") {
			continue
		}
		index, err := strconv.Atoi(fields[1])
		if err != nil || index < 0 || index >= n {
			continue
		}
		if len(fields) < 3 {
			return nil, fmt.Errorf("malformed report line %q", line)
		}
		if seen[index] {
			return nil, fmt.Errorf("duplicate result for file %d", index)
		}
		seen[index] = true
		if fields[0] == "OK" {
			results[index] = conversionResult{ok: true, path: fields[2]}
		} else {
			results[index] = conversionResult{message: fields[2]}
		}
	}
	for i, ok := range seen {
		if !ok {
			return nil, fmt.Errorf("missing result for file %d", i)
		}
	}
	return results, nil
}

// runScript writes script to a temp file, runs it once with args, and deletes it.
func runScript(script string, args []string) (stdout, stderr string, err error) {
	dir, err := os.MkdirTemp("", "tidan-office-*")
	if err != nil {
		return "", "", fmt.Errorf("office: temp dir: %w", err)
	}
	defer os.RemoveAll(dir)

	file := filepath.Join(dir, "office.ps1")
	if err := os.WriteFile(file, []byte(script), 0o600); err != nil {
		return "", "", fmt.Errorf("office: write script: %w", err)
	}

	argv := append([]string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file}, args...)
	cmd := exec.Command(powerShell, argv...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}
