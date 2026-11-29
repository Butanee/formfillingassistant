package office

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanConversions(t *testing.T) {
	cases := []struct {
		name   string
		in     string
		out    string
		legacy bool
	}{
		{"docx unchanged", `C:\t\报告.docx`, `C:\t\报告.docx`, false},
		{"xlsx unchanged", `C:\t\表格 1.xlsx`, `C:\t\表格 1.xlsx`, false},
		{"doc to docx", `C:\t\a.doc`, `C:\t\a.docx`, true},
		{"wps to docx", `C:\t\授权委托书.wps`, `C:\t\授权委托书.docx`, true},
		{"wpt to docx", `C:\t\template.wpt`, `C:\t\template.docx`, true},
		{"upper case doc", `C:\t\OLD.DOC`, `C:\t\OLD.docx`, true},
		{"xls to xlsx", `C:\t\e.xls`, `C:\t\e.xlsx`, true},
		{"et to xlsx", `C:\t\费用 表.et`, `C:\t\费用 表.xlsx`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			plan, err := planConversions([]string{c.in})
			if err != nil {
				t.Fatalf("planConversions(%q): %v", c.in, err)
			}
			if len(plan) != 1 {
				t.Fatalf("got %d conversions, want 1", len(plan))
			}
			if plan[0].output != c.out {
				t.Errorf("output = %q, want %q", plan[0].output, c.out)
			}
			if plan[0].legacy != c.legacy {
				t.Errorf("legacy = %v, want %v", plan[0].legacy, c.legacy)
			}
			if !filepath.IsAbs(plan[0].abs) {
				t.Errorf("abs = %q, want absolute", plan[0].abs)
			}
		})
	}
}

func TestPlanConversionsUnsupported(t *testing.T) {
	for _, name := range []string{"notes.txt", "report", "sheet.csv"} {
		plan, err := planConversions([]string{name})
		if err == nil {
			t.Fatalf("planConversions(%q) = %v, want error", name, plan)
		}
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not name %q", err, name)
		}
	}
}

func TestParseReport(t *testing.T) {
	cases := []struct {
		name    string
		stdout  string
		n       int
		want    []conversionResult
		wantErr bool
	}{
		{
			name:   "ok and err",
			stdout: "OK\t0\tC:\\t\\a.docx\nERR\t1\tsave failed\n",
			n:      2,
			want:   []conversionResult{{ok: true, path: "C:\\t\\a.docx"}, {message: "save failed"}},
		},
		{
			name:   "crlf and noise",
			stdout: "some office noise\r\nOK\t0\tC:\\t\\a.docx\r\ntrailing\r\n",
			n:      1,
			want:   []conversionResult{{ok: true, path: "C:\\t\\a.docx"}},
		},
		{
			name:   "message keeps tabs",
			stdout: "ERR\t0\tbad\tvalue\n",
			n:      1,
			want:   []conversionResult{{message: "bad\tvalue"}},
		},
		{name: "missing line", stdout: "OK\t0\tC:\\t\\a.docx\n", n: 2, wantErr: true},
		{name: "empty output", stdout: "", n: 1, wantErr: true},
		{name: "duplicate", stdout: "OK\t0\ta\nOK\t0\tb\n", n: 1, wantErr: true},
		{name: "out of range", stdout: "OK\t7\ta\n", n: 1, wantErr: true},
		{name: "malformed", stdout: "OK\t0\n", n: 1, wantErr: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseReport(c.stdout, c.n)
			if c.wantErr {
				if err == nil {
					t.Fatalf("parseReport(%q) = %v, want error", c.stdout, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseReport: %v", err)
			}
			if len(got) != len(c.want) {
				t.Fatalf("got %d results, want %d", len(got), len(c.want))
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("result %d = %+v, want %+v", i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestScripts(t *testing.T) {
	for _, want := range []string{"KWPS.Application", "Word.Application", "Ket.Application", "KET.Application", "Excel.Application", "'OK'", "'ERR'"} {
		if !strings.Contains(convertScript, want) {
			t.Errorf("convert script misses %q", want)
		}
	}
	for _, want := range []string{"SaveAs($target, 12)", "SaveAs($target, 51)", "ReleaseComObject", "$app.Quit()"} {
		if !strings.Contains(convertScript, want) {
			t.Errorf("convert script misses %q", want)
		}
	}
	for _, want := range []string{"KWPS.Application", "KET.Application", "$app.Visible = $true", "Workbooks.Open", "Documents.Open"} {
		if !strings.Contains(openScript, want) {
			t.Errorf("open script misses %q", want)
		}
	}
}

func TestConvertToOOXMLKeepsOOXML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "已有模板.docx")
	if err := os.WriteFile(path, []byte("placeholder"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ConvertToOOXML([]string{path})
	if err != nil {
		t.Fatalf("ConvertToOOXML: %v", err)
	}
	if len(got) != 1 || got[0] != path {
		t.Fatalf("got %v, want %q unchanged", got, path)
	}
}

func TestConvertToOOXMLUnsupported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ConvertToOOXML([]string{path}); err == nil || !strings.Contains(err.Error(), "notes.txt") {
		t.Fatalf("got %v, %v; want error naming notes.txt", got, err)
	}
}

// sampleFile copies a real template into the test's temp dir, keeping its name.
func sampleFile(t *testing.T, parts ...string) string {
	t.Helper()
	src := filepath.Join(append([]string{"..", "..", "testdata", "templates"}, parts...)...)
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skipf("sample not available: %v", err)
	}
	dst := filepath.Join(t.TempDir(), parts[len(parts)-1])
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestConvertLegacyReal(t *testing.T) {
	if os.Getenv("TIANDAN_OFFICE_TEST") == "" {
		t.Skip("set TIANDAN_OFFICE_TEST=1 to run COM conversions")
	}
	if !Available() {
		t.Skip("powershell.exe not available")
	}
	inWPS := sampleFile(t, "开户", "源文件", "授权委托书.wps")
	inET := sampleFile(t, "票据签约", "源文件", "电子商业汇票业务签约维护申请表（ABC〔2025〕1016-2）.et")
	want := []string{
		strings.TrimSuffix(inWPS, ".wps") + ".docx",
		strings.TrimSuffix(inET, ".et") + ".xlsx",
	}
	got, err := ConvertToOOXML([]string{inWPS, inET})
	if err != nil {
		t.Fatalf("ConvertToOOXML: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("result %d = %q, want %q", i, got[i], want[i])
		}
		if _, err := os.Stat(want[i]); err != nil {
			t.Errorf("converted file missing: %v", err)
		}
	}
}

func TestOpenDocumentReal(t *testing.T) {
	if os.Getenv("TIANDAN_OFFICE_TEST") == "" {
		t.Skip("set TIANDAN_OFFICE_TEST=1 to run COM opens")
	}
	if !Available() {
		t.Skip("powershell.exe not available")
	}
	if err := OpenDocument(sampleFile(t, "开户", "源文件", "授权委托书.wps")); err != nil {
		t.Fatalf("OpenDocument: %v", err)
	}
}

func TestOpenDocumentMissing(t *testing.T) {
	err := OpenDocument(filepath.Join(t.TempDir(), "nope.docx"))
	if err == nil {
		t.Fatal("want error for missing file")
	}
}
