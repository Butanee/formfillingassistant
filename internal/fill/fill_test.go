package fill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"formfilling/internal/config"
)

func TestSanitizeFolder(t *testing.T) {
	cases := []struct{ in, want string }{
		{"某某有限公司", "某某有限公司"},
		{"  甲公司  ", "甲公司"},
		{"A/B:C*D?E\"F<G>H|I", "A_B_C_D_E_F_G_H_I"},
		{"结尾点...", "结尾点"},
		{"结尾空格  ", "结尾空格"},
		{"", ""},
	}
	for _, c := range cases {
		if got := SanitizeFolder(c.in); got != c.want {
			t.Errorf("SanitizeFolder(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRootWithoutFolderPlaceholder(t *testing.T) {
	scheme := config.Scheme{TemplateFiles: []string{"a.docx"}}
	if got, want := Root(scheme, map[string]string{"单位名称": "甲"}, "D:/out"), "D:/out"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRootWithFolderPlaceholder(t *testing.T) {
	scheme := config.Scheme{FolderPlaceholder: "单位名称"}
	got := Root(scheme, map[string]string{"单位名称": "甲/乙 公司"}, "D:/out")
	want := filepath.Join("D:/out", "甲_乙 公司")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRootFallsBackOnBlankValue(t *testing.T) {
	scheme := config.Scheme{FolderPlaceholder: "单位名称"}
	got := Root(scheme, map[string]string{"单位名称": "   "}, "D:/out")
	base := filepath.Base(got)
	if !strings.HasPrefix(base, "未命名_") {
		t.Fatalf("blank value gave %q", base)
	}
}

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

// TestGenerateIntoFolder writes into the sub folder the placeholder names.
func TestGenerateIntoFolder(t *testing.T) {
	files := sampleTemplates(t, 2)
	out := t.TempDir()
	values := map[string]string{"单位名称": "某某有限公司", "法定代表人": "张三"}
	scheme := config.Scheme{
		TemplateFiles:     files,
		PlaceholderOrder:  []string{"单位名称", "法定代表人"},
		FolderPlaceholder: "单位名称",
	}
	written, err := Generate(scheme, values, out)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	sub := filepath.Join(out, "某某有限公司")
	for _, p := range written {
		if filepath.Dir(p) != sub {
			t.Fatalf("%q not under %q", p, sub)
		}
		if info, err := os.Stat(p); err != nil || info.Size() == 0 {
			t.Fatalf("%q: %v", p, err)
		}
	}
	if got := Existing(files, sub); len(got) != len(files) {
		t.Fatalf("Existing found %d of %d written files", len(got), len(files))
	}
}

// TestGenerateWithoutFolderPlaceholderKeepsOldBehaviour covers version 2 stores.
func TestGenerateWithoutFolderPlaceholderKeepsOldBehaviour(t *testing.T) {
	files := sampleTemplates(t, 1)
	out := t.TempDir()
	scheme := config.Scheme{TemplateFiles: files}
	written, err := Generate(scheme, map[string]string{}, out)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if filepath.Dir(written[0]) != filepath.Clean(out) {
		t.Fatalf("wrote to %q, want directly under %q", filepath.Dir(written[0]), out)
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
