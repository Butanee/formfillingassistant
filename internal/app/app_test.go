package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"formfilling/internal/config"
)

// newTestApp opens an app on an empty store, optionally with a scheme loaded.
func newTestApp(t *testing.T, templates []string) (*App, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app_data.json")
	store, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	store.SetScheme("测试方案", config.Scheme{
		TemplateFiles:    templates,
		PlaceholderOrder: []string{"单位名称", "日期"},
	})
	store.SetPlaceholder("单位名称", config.Placeholder{Type: "combobox", Options: []string{"甲公司", "乙公司"}})
	store.SetPlaceholder("日期", config.Placeholder{Type: "date"})
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	a, err := NewAt("test", path)
	if err != nil {
		t.Fatal(err)
	}
	return a, path
}

func sampleTemplate(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..", "testdata", "templates")
	var found string
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || found != "" || info.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(p), ".docx") && !strings.HasPrefix(info.Name(), "~$") {
			found = p
		}
		return nil
	})
	if found == "" {
		t.Skip("no sample template")
	}
	return found
}

// TestViewRendersEveryTab renders each page of the window without a display.
func TestViewRendersEveryTab(t *testing.T) {
	a, _ := newTestApp(t, []string{sampleTemplate(t)})
	tester := ui.NewTester(a.View, 980, 740)
	want := []string{"数据录入", "配置文档组合", "配置文档模板", "选项设置"}
	for tab := range want {
		a.tab = tab
		tester.Frame()
		texts := strings.Join(tester.Texts(), " | ")
		if !strings.Contains(texts, want[tab]) {
			t.Fatalf("tab %d did not render %q: %s", tab, want[tab], texts)
		}
	}
	tester.Frame()
	if got := strings.Join(tester.Texts(), " | "); !strings.Contains(got, "文档表格批量填写助手") {
		t.Fatalf("options page missing: %s", got)
	}
}

// TestEntryFormShowsSchemePlaceholders checks the form is built from the
// placeholders of the loaded scheme.
func TestEntryFormShowsSchemePlaceholders(t *testing.T) {
	a, _ := newTestApp(t, []string{sampleTemplate(t)})
	a.tab = 0
	tester := ui.NewTester(a.View, 980, 740)
	tester.Frame()
	texts := strings.Join(tester.Texts(), " | ")
	for _, want := range []string{"单位名称", "日期", "生成文档"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("entry form missing %q: %s", want, texts)
		}
	}
}

// TestFieldValueFormatsDate keeps the document date format the Python tool used.
func TestFieldValueFormatsDate(t *testing.T) {
	a, _ := newTestApp(t, nil)
	a.buildFields()
	for _, f := range a.fields {
		if f.name != "日期" {
			continue
		}
		got := f.Value()
		if len(got) != len("2025年08月25日") || !strings.HasSuffix(got, "日") {
			t.Fatalf("date format: %q", got)
		}
		return
	}
	t.Fatal("no 日期 field")
}

// TestParseDateAcceptsWrittenFormats covers what the store holds.
func TestParseDateAcceptsWrittenFormats(t *testing.T) {
	for _, in := range []string{"2025年08月25日", "2025-08-25", "2025/08/25"} {
		got := parseDate(in)
		if got.Format("2006-01-02") != "2025-08-25" {
			t.Fatalf("%q parsed as %v", in, got)
		}
	}
	if parseDate("").IsZero() {
		t.Fatal("empty date should fall back to today")
	}
}
