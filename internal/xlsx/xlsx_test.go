package xlsx

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

const (
	sampleSheet  = "占位符"
	sampleSource = "../../testdata/templates/对公调额/20241230附件2.企业金融服务平台申请表（网络金融）.xlsx"
)

func newFixture(t *testing.T) string {
	t.Helper()
	f := excelize.NewFile()
	if err := f.SetSheetName("Sheet1", sampleSheet); err != nil {
		t.Fatal(err)
	}
	for cell, value := range map[string]string{
		"A1": "{单位名称}",
		"B1": "{单位",
		"C1": "名称}",
		"A2": "日期：{日期}",
		"B2": "{未知}",
		"D1": "<占位符>",
	} {
		if err := f.SetCellStr(sampleSheet, cell, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SetCellFormula(sampleSheet, "D2", `"{"&A1&"}"`); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellInt(sampleSheet, "E2", 42); err != nil {
		t.Fatal(err)
	}
	if err := f.MergeCell(sampleSheet, "D1", "E1"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fixture.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func open(t *testing.T, path string) *excelize.File {
	t.Helper()
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func cellValue(t *testing.T, path, cell string) string {
	t.Helper()
	value, err := open(t, path).GetCellValue(sampleSheet, cell)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func cellFormula(t *testing.T, path, cell string) string {
	t.Helper()
	formula, err := open(t, path).GetCellFormula(sampleSheet, cell)
	if err != nil {
		t.Fatal(err)
	}
	return formula
}

func mergedCells(t *testing.T, path string) []string {
	t.Helper()
	f := open(t, path)
	var merged []string
	for _, sheet := range f.GetSheetList() {
		cells, err := f.GetMergeCells(sheet)
		if err != nil {
			t.Fatal(err)
		}
		for _, cell := range cells {
			merged = append(merged, sheet+"!"+cell.GetStartAxis()+"-"+cell.GetEndAxis())
		}
	}
	slices.Sort(merged)
	return merged
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read sample %s: %v", src, err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPlaceholders(t *testing.T) {
	names, err := Placeholders(newFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	// B1/C1 split a name across two cells: single-cell semantics, so no match there.
	if want := []string{"单位名称", "日期", "未知"}; !slices.Equal(names, want) {
		t.Fatalf("Placeholders() = %q, want %q", names, want)
	}
}

func TestFill(t *testing.T) {
	src := newFixture(t)
	dst := filepath.Join(t.TempDir(), "filled.xlsx")
	values := map[string]string{"单位名称": "某某公司", "日期": "2024-12-30"}
	if err := Fill(src, dst, values); err != nil {
		t.Fatal(err)
	}
	if got := cellValue(t, dst, "A1"); got != "某某公司" {
		t.Errorf("A1 = %q, want %q", got, "某某公司")
	}
	if got := cellValue(t, dst, "A2"); got != "日期：2024-12-30" {
		t.Errorf("A2 = %q", got)
	}
	for cell, want := range map[string]string{
		"B1": "{单位",
		"C1": "名称}",
		"B2": "{未知}",
		"D1": "<占位符>",
		"D2": "",
	} {
		if got := cellValue(t, dst, cell); got != want {
			t.Errorf("%s = %q, want %q", cell, got, want)
		}
	}
	if got := cellFormula(t, dst, "D2"); got != `"{"&A1&"}"` {
		t.Errorf("formula = %q, not preserved", got)
	}
	if got := mergedCells(t, dst); !slices.Equal(got, []string{"占位符!D1-E1"}) {
		t.Errorf("merged = %q", got)
	}
}

func TestFillRealTemplate(t *testing.T) {
	names, err := Placeholders(sampleSource)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatalf("no placeholders in %s", sampleSource)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "source.xlsx")
	copyFile(t, sampleSource, src)
	dst := filepath.Join(dir, "filled.xlsx")
	if err := Fill(src, dst, map[string]string{"公司名": "测试科技有限公司"}); err != nil {
		t.Fatal(err)
	}
	filled, err := Placeholders(dst)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(filled, "公司名") {
		t.Errorf("公司名 still present after Fill: %q", filled)
	}
	if want := names[1:]; !slices.Equal(filled, want) {
		t.Errorf("remaining placeholders = %q, want %q", filled, want)
	}
	if !slices.Equal(mergedCells(t, src), mergedCells(t, dst)) {
		t.Error("merged cells changed by Fill")
	}
	found := false
	f := open(t, dst)
	for _, sheet := range f.GetSheetList() {
		rows, err := f.GetRows(sheet)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if slices.ContainsFunc(row, func(cell string) bool { return strings.Contains(cell, "测试科技有限公司") }) {
				found = true
			}
		}
	}
	if !found {
		t.Error("filled value not found in saved workbook")
	}
	// Original sample must stay untouched.
	original, err := Placeholders(sampleSource)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(original, "公司名") {
		t.Error("original sample was modified")
	}
}

func TestRename(t *testing.T) {
	path := newFixture(t)
	if err := Rename(path, "单位名称", "企业名称"); err != nil {
		t.Fatal(err)
	}
	names, err := Placeholders(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"企业名称", "日期", "未知"}; !slices.Equal(names, want) {
		t.Fatalf("Placeholders() = %q, want %q", names, want)
	}
	if got := cellValue(t, path, "A1"); got != "{企业名称}" {
		t.Errorf("A1 = %q", got)
	}
	if got := cellValue(t, path, "B1"); got != "{单位" {
		t.Errorf("B1 = %q, split cells must stay untouched", got)
	}
}
