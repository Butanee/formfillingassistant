package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestOldStoreGetsVersion3 keeps an original app_data.json loadable and marks it
// as the current version without touching its values.
func TestOldStoreGetsVersion3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app_data.json")
	raw := `{"config":{"last_output_dir":"D:/out"},"schemes":{"旧方案":{"template_files":["D:/t/a.docx"],"placeholder_order":["单位名称"]}}}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	scheme, ok := s.Scheme("旧方案")
	if !ok {
		t.Fatal("scheme lost")
	}
	if scheme.FolderPlaceholder != "" || scheme.OutputDir != "" {
		t.Fatalf("old scheme should have no folder settings: %+v", scheme)
	}
	s.Do(func(d *Data) {
		if d.Version != 3 {
			t.Fatalf("version %d, want 3", d.Version)
		}
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Do(func(d *Data) {
		if d.Version != 3 {
			t.Fatalf("saved version %d, want 3", d.Version)
		}
	})
}
