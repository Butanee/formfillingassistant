package fill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"formfilling/internal/config"
)

// sampleTemplates returns the first n .docx templates under testdata.
func sampleTemplates(t *testing.T, n int) []string {
	t.Helper()
	root := filepath.Join("..", "..", "testdata", "templates")
	var files []string
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || len(files) >= n {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(p), ".docx") && !strings.HasPrefix(info.Name(), "~$") {
			files = append(files, p)
		}
		return nil
	})
	if len(files) < n {
		t.Skipf("need %d sample templates, found %d", n, len(files))
	}
	return files
}

func TestTarget(t *testing.T) {
	got := Target(`D:/模板/单位授权书.docx`, `D:/out`)
	want := filepath.Join("D:/out", "单位授权书_已填充.docx")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestGenerateRealTemplates(t *testing.T) {
	files := sampleTemplates(t, 2)
	out := t.TempDir()
	values := map[string]string{
		"单位名称":  "某某有限公司",
		"法定代表人": "张三",
	}
	scheme := config.Scheme{TemplateFiles: files, PlaceholderOrder: []string{"单位名称", "法定代表人"}}
	written, err := Generate(scheme, values, out)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(written) != len(files) {
		t.Fatalf("wrote %d of %d", len(written), len(files))
	}
	for _, p := range written {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if info.Size() == 0 {
			t.Fatalf("%s is empty", p)
		}
	}
	if got := Existing(files, out); len(got) != len(files) {
		t.Fatalf("Existing found %d of %d written files", len(got), len(files))
	}
}

func TestGenerateRejectsUnknownType(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "a.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(config.Scheme{TemplateFiles: []string{src}}, nil, t.TempDir()); err == nil {
		t.Fatal("expected an error for a .txt template")
	}
}
