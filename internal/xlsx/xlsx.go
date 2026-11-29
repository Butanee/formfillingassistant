// Package xlsx scans and replaces single-brace placeholders in Excel workbooks.
package xlsx

import (
	"regexp"
	"strings"

	"github.com/xuri/excelize/v2"
)

// placeholderPattern matches a token such as {name}; the name cannot contain '}'.
var placeholderPattern = regexp.MustCompile(`\{([^}]+)\}`)

// Placeholders returns distinct placeholder names found in a workbook, in document order of first appearance.
func Placeholders(path string) ([]string, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var names []string
	seen := make(map[string]struct{})
	err = eachTextCell(f, func(_, _, text string) (string, error) {
		for _, m := range placeholderPattern.FindAllStringSubmatch(text, -1) {
			name := m[1]
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			names = append(names, name)
		}
		return text, nil
	})
	if err != nil {
		return nil, err
	}
	return names, nil
}

// Fill copies src to dst, replacing every placeholder with its value from values; unknown placeholders are left untouched.
func Fill(src, dst string, values map[string]string) error {
	f, err := excelize.OpenFile(src)
	if err != nil {
		return err
	}
	defer f.Close()
	err = eachTextCell(f, func(_, _, text string) (string, error) {
		return placeholderPattern.ReplaceAllStringFunc(text, func(token string) string {
			name := token[1 : len(token)-1]
			if value, ok := values[name]; ok {
				return value
			}
			return token
		}), nil
	})
	if err != nil {
		return err
	}
	return f.SaveAs(dst)
}

// Rename replaces token {old} with token {new} in place, across all sheets.
func Rename(path, oldName, newName string) error {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return err
	}
	defer f.Close()
	oldToken, newToken := "{"+oldName+"}", "{"+newName+"}"
	err = eachTextCell(f, func(_, _, text string) (string, error) {
		return strings.ReplaceAll(text, oldToken, newToken), nil
	})
	if err != nil {
		return err
	}
	return f.Save()
}

// eachTextCell calls fn for every string cell that holds a '{' and writes back changed text.
// Formula cells are skipped: their cached results are not placeholder carriers.
func eachTextCell(f *excelize.File, fn func(sheet, cell, text string) (string, error)) error {
	for _, sheet := range f.GetSheetList() {
		rows, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
		if err != nil {
			return err
		}
		for r, row := range rows {
			for c, text := range row {
				if !strings.Contains(text, "{") {
					continue
				}
				cell, err := excelize.CoordinatesToCellName(c+1, r+1)
				if err != nil {
					return err
				}
				if !isTextCell(f, sheet, cell) {
					continue
				}
				replaced, err := fn(sheet, cell, text)
				if err != nil {
					return err
				}
				if replaced == text {
					continue
				}
				if err := f.SetCellStr(sheet, cell, replaced); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// isTextCell reports whether the cell stores a string value rather than a formula or a number.
func isTextCell(f *excelize.File, sheet, cell string) bool {
	typ, err := f.GetCellType(sheet, cell)
	if err != nil {
		return false
	}
	return typ == excelize.CellTypeSharedString || typ == excelize.CellTypeInlineString
}
