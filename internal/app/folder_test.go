package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"formfilling/internal/config"
)

// TestEntryTakesOutputDirFromScheme keeps the scheme's own folder over the global one.
func TestEntryTakesOutputDirFromScheme(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app_data.json")
	store, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "输出")
	store.SetSettings(config.Settings{LastOutputDir: "D:/别的目录"})
	store.SetScheme("开户", config.Scheme{
		TemplateFiles:     []string{sampleTemplate(t)},
		PlaceholderOrder:  []string{"单位名称"},
		OutputDir:         out,
		FolderPlaceholder: "单位名称",
	})
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	a, err := NewAt("test", path)
	if err != nil {
		t.Fatal(err)
	}
	if a.outDir != out {
		t.Fatalf("outDir %q, want %q", a.outDir, out)
	}
	a.tab = 0
	tester := ui.NewTester(a.View, 980, 740)
	tester.Frame()
	texts := strings.Join(tester.Texts(), " | ")
	if !strings.Contains(texts, "实际落盘") {
		t.Fatalf("entry page does not show the target folder: %s", texts)
	}
}
