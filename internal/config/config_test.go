package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileStartsEmpty(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "app_data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.SchemeNames()) != 0 {
		t.Fatalf("schemes: %v", s.SchemeNames())
	}
	if p := s.Placeholder("任意"); p.Type != "entry" {
		t.Fatalf("default type %q", p.Type)
	}
}

func TestLoadOriginalFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app_data.json")
	raw := `{
  "config": {"last_template_dir": "D:/模板", "last_output_dir": "D:/out"},
  "placeholder_configs": {"账户类型": {"type": "combobox", "options": ["基本账户", "一般账户"]}},
  "user_inputs": {"方案A": {"单位名称": "甲"}},
  "schemes": {"方案A": {"template_files": ["D:/模板/a.docx"], "placeholder_order": ["单位名称"]}},
  "history": {"方案A": [{"单位名称": "甲", "__timestamp__": "2025-08-25 10:00:00"}]}
}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Settings().LastOutputDir; got != "D:/out" {
		t.Fatalf("settings: %+v", s.Settings())
	}
	if p := s.Placeholder("账户类型"); p.Type != "combobox" || len(p.Options) != 2 {
		t.Fatalf("placeholder: %+v", p)
	}
	if got := s.Inputs("方案A")["单位名称"]; got != "甲" {
		t.Fatalf("inputs: %v", got)
	}
	if scheme, ok := s.Scheme("方案A"); !ok || scheme.TemplateFiles[0] != "D:/模板/a.docx" {
		t.Fatalf("scheme: %+v %v", scheme, ok)
	}
	if h := s.History("方案A"); len(h) != 1 || h[0]["单位名称"] != "甲" {
		t.Fatalf("history: %v", h)
	}
}

func TestHistoryCapAndDedupe(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "app_data.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.AddHistory("方案", map[string]string{"a": "1"})
	s.AddHistory("方案", map[string]string{"a": "1"})
	if got := len(s.History("方案")); got != 1 {
		t.Fatalf("dedupe kept %d records", got)
	}
	for i := 0; i < HistoryLimit+5; i++ {
		s.AddHistory("方案", map[string]string{"a": string(rune('a' + i))})
	}
	if got := len(s.History("方案")); got != HistoryLimit {
		t.Fatalf("cap kept %d records", got)
	}
	s.DeleteHistory("方案", 0)
	if got := len(s.History("方案")); got != HistoryLimit-1 {
		t.Fatalf("delete left %d records", got)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app_data.json")
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	s.SetSettings(Settings{LastOutputDir: "D:/out"})
	s.SetScheme("方案", Scheme{TemplateFiles: []string{"a.docx"}, PlaceholderOrder: []string{"甲"}})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if again.Settings().LastOutputDir != "D:/out" {
		t.Fatalf("settings lost: %+v", again.Settings())
	}
	if _, ok := again.Scheme("方案"); !ok {
		t.Fatal("scheme lost")
	}
}
