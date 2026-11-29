// Package config reads and writes app_data.json, the single JSON store the
// app keeps its settings, placeholder types, saved inputs, schemes and history
// in. The shape matches the original Python tool, so an existing app_data.json
// keeps working.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// HistoryLimit is how many input records are kept per scheme, newest first.
const HistoryLimit = 20

// timestampKey marks the time of a history record inside its input map.
const timestampKey = "__timestamp__"

// Placeholder is how one placeholder is entered: "entry", "combobox" or "date".
type Placeholder struct {
	Type    string   `json:"type"`
	Options []string `json:"options,omitempty"`
}

// Scheme groups template files with the placeholder order the form shows.
type Scheme struct {
	TemplateFiles    []string `json:"template_files"`
	PlaceholderOrder []string `json:"placeholder_order"`
	// OutputDir is where this scheme writes; empty falls back to the global last output folder.
	OutputDir string `json:"output_dir,omitempty"`
	// FolderPlaceholder names the placeholder whose value becomes a sub folder of OutputDir.
	FolderPlaceholder string `json:"folder_placeholder,omitempty"`
}

// Settings is the config key of the store.
type Settings struct {
	LastTemplateDir string `json:"last_template_dir"`
	LastOutputDir   string `json:"last_output_dir"`
}

// Data is the whole store. History records are raw input maps that also carry a
// timestampKey entry, as in the original file.
type Data struct {
	Version            int                            `json:"version"`
	Config             Settings                       `json:"config"`
	PlaceholderConfigs map[string]Placeholder         `json:"placeholder_configs"`
	UserInputs         map[string]map[string]string   `json:"user_inputs"`
	Schemes            map[string]Scheme              `json:"schemes"`
	History            map[string][]map[string]string `json:"history"`
}

// Store is a Data guarded by a mutex, backed by one file.
type Store struct {
	mu   sync.Mutex
	path string
	data Data
}

// DefaultPath returns the store next to the executable, or in the user config
// directory when that folder is not writable, so the app stays portable when it
// can.
func DefaultPath() string {
	dir := "."
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	if writable(dir) {
		return filepath.Join(dir, "app_data.json")
	}
	if base, err := os.UserConfigDir(); err == nil {
		dir = filepath.Join(base, "TianDanAssistant")
		_ = os.MkdirAll(dir, 0o755)
		return filepath.Join(dir, "app_data.json")
	}
	return "app_data.json"
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".write-check-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// Load reads path, or returns an empty store when the file does not exist yet.
func Load(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.data = Data{}
		s.data.ensure()
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, err
	}
	s.data.ensure()
	return s, nil
}

func (d *Data) ensure() {
	if d.Version < 3 {
		d.Version = 3
	}
	if d.PlaceholderConfigs == nil {
		d.PlaceholderConfigs = map[string]Placeholder{}
	}
	if d.UserInputs == nil {
		d.UserInputs = map[string]map[string]string{}
	}
	if d.Schemes == nil {
		d.Schemes = map[string]Scheme{}
	}
	if d.History == nil {
		d.History = map[string][]map[string]string{}
	}
}

// Path is the file the store lives in.
func (s *Store) Path() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.path
}

// Do runs fn on the data under the store's lock.
func (s *Store) Do(fn func(d *Data)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.data)
	s.data.ensure()
}

// Save writes the whole store atomically.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Settings returns a copy of the config key.
func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Config
}

// SetSettings replaces the config key.
func (s *Store) SetSettings(v Settings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Config = v
}

// Placeholder returns the input type of name, defaulting to "entry".
func (s *Store) Placeholder(name string) Placeholder {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.data.PlaceholderConfigs[name]
	if !ok || p.Type == "" {
		return Placeholder{Type: "entry"}
	}
	return p
}

// SetPlaceholder records how name is entered. An empty or "entry" type forgets
// it.
func (s *Store) SetPlaceholder(name string, p Placeholder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.Type == "" || p.Type == "entry" {
		delete(s.data.PlaceholderConfigs, name)
		return
	}
	s.data.PlaceholderConfigs[name] = p
}

// SchemeNames returns scheme names in sorted order.
func (s *Store) SchemeNames() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.data.Schemes))
	for name := range s.data.Schemes {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Scheme returns the named scheme and whether it exists.
func (s *Store) Scheme(name string) (Scheme, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.data.Schemes[name]
	return v, ok
}

// SetScheme stores a scheme, replacing any scheme of the same name.
func (s *Store) SetScheme(name string, v Scheme) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Schemes[name] = v
}

// DeleteScheme removes a scheme with its saved inputs and history.
func (s *Store) DeleteScheme(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data.Schemes, name)
	delete(s.data.UserInputs, name)
	delete(s.data.History, name)
}

// Inputs returns a copy of the last saved inputs of a scheme.
func (s *Store) Inputs(scheme string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]string, len(s.data.UserInputs[scheme]))
	for k, v := range s.data.UserInputs[scheme] {
		out[k] = v
	}
	return out
}

// SaveInputs stores the inputs of a scheme.
func (s *Store) SaveInputs(scheme string, values map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := make(map[string]string, len(values))
	for k, v := range values {
		copied[k] = v
	}
	s.data.UserInputs[scheme] = copied
}

// History returns the records of a scheme, newest first.
func (s *Store) History(scheme string) []map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]string(nil), s.data.History[scheme]...)
}

// AddHistory appends a record, skipping an exact repeat of the newest one and
// keeping at most HistoryLimit records.
func (s *Store) AddHistory(scheme string, record map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := s.data.History[scheme]
	if len(records) > 0 && sameInputs(records[0], record) {
		return
	}
	records = append([]map[string]string{record}, records...)
	if len(records) > HistoryLimit {
		records = records[:HistoryLimit]
	}
	s.data.History[scheme] = records
}

// DeleteHistory removes one record by index.
func (s *Store) DeleteHistory(scheme string, index int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := s.data.History[scheme]
	if index < 0 || index >= len(records) {
		return
	}
	s.data.History[scheme] = append(records[:index], records[index+1:]...)
}

func sameInputs(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if k == timestampKey {
			continue
		}
		if b[k] != v {
			return false
		}
	}
	return true
}
