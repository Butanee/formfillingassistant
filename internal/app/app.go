// Package app is the window of TianDanAssistant: the entry form, the scheme
// editor, the template maker and the options page.
package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"formfilling/internal/config"
	"formfilling/internal/docx"
	"formfilling/internal/fill"
	"formfilling/internal/xlsx"
)

// App is the state of the window, rebuilt into the interface on every frame.
type App struct {
	store   *config.Store
	version string
	win     *mygo.Window

	tab    int
	status string
	busy   bool
	mu     sync.Mutex

	// 数据录入
	schemeNames []string
	schemeList  ui.ListState
	schemeIdx   int
	schemeName  string
	scheme      config.Scheme
	fields      []*field
	outDir      string
	overwrite   []string
	histChoice  string
	histOptions []string

	// 配置文档组合
	editName   string
	edit       config.Scheme
	editIdx    int
	editList   ui.ListState
	tplSel     ui.ListState
	orderList  ui.ListState
	phList     ui.ListState
	tplIdx     int
	orderIdx   int
	phIdx      int
	typeIdx    int
	typeKind   string
	typeOpts   string
	folderPick string

	// 配置文档模板
	tplDir       string
	tplFiles     []string
	tplList      ui.ListState
	fileIdx      int
	placeholders []string
	newName      string
	convertLog   string
}

// field is one input of the entry form.
type field struct {
	name    string
	kind    string
	options []string
	text    string
	date    time.Time
}

// Value is what the document gets for this field.
func (f *field) Value() string {
	if f.kind == "date" {
		return f.date.Format("2006年01月02日")
	}
	return f.text
}

// New opens the store next to the executable.
func New(version string) (*App, error) { return NewAt(version, config.DefaultPath()) }

// NewAt opens the store at path, as tests and other callers do.
func NewAt(version, path string) (*App, error) {
	store, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	a := &App{store: store, version: version}
	a.schemeList.Selected = &a.schemeIdx
	a.editList.Selected = &a.editIdx
	a.tplSel.Selected = &a.tplIdx
	a.orderList.Selected = &a.orderIdx
	a.phList.Selected = &a.phIdx
	a.tplList.Selected = &a.fileIdx
	a.outDir = store.Settings().LastOutputDir
	a.tplDir = store.Settings().LastTemplateDir
	a.refreshSchemes()
	if len(a.schemeNames) > 0 {
		a.loadScheme(a.schemeNames[0])
	}
	return a, nil
}

// Attach gives the app its window, for background work to refresh it.
func (a *App) Attach(w *mygo.Window) { a.win = w }

// View builds one frame of the window.
func (a *App) View(c *ui.Context) {
	ui.Column(c).Fill().Padding(12).Gap(10).Children(func() {
		ui.Tabs(c, &a.tab, "数据录入", "配置文档组合", "配置文档模板", "选项设置")
		switch a.tab {
		case 0:
			a.entryTab(c)
		case 1:
			a.schemeTab(c)
		case 2:
			a.templateTab(c)
		default:
			a.optionsTab(c)
		}
		ui.Divider(c)
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, a.status).FontSize(12).TextColor(c.Theme().TextMuted).Grow(1)
			if a.busy {
				ui.Spinner(c)
			}
		})
	})
}

func (a *App) setStatus(format string, args ...any) {
	a.status = fmt.Sprintf(format, args...)
}

// refreshSchemes reloads the scheme names from the store.
func (a *App) refreshSchemes() {
	a.schemeNames = a.store.SchemeNames()
	if a.schemeIdx >= len(a.schemeNames) {
		a.schemeIdx = max(0, len(a.schemeNames)-1)
	}
}

// refresh redraws the window after state changed off the UI thread.
func (a *App) refresh() {
	if a.win != nil {
		a.win.Invalidate()
	}
}

// runOnMain applies fn on the UI thread and redraws.
func (a *App) runOnMain(fn func()) {
	mygo.RunOnMain(func() {
		fn()
		a.refresh()
	})
}

// pickFolder asks for a folder, off the UI thread.
func (a *App) pickFolder(done func(string)) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择文件夹", Directory: true})
		if err != nil || len(paths) == 0 {
			return
		}
		a.runOnMain(func() { done(paths[0]) })
	}()
}

// pickFiles asks for template files, off the UI thread.
func (a *App) pickFiles(done func([]string)) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:    "选择模板文件",
			Multiple: true,
			Filters: []mygo.FileFilter{
				{Name: "Word / Excel 模板", Extensions: []string{"docx", "xlsx"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.runOnMain(func() { done(paths) })
	}()
}

// confirm asks a yes/no question, off the UI thread.
func (a *App) confirm(message, detail string, done func(bool)) {
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Type:    mygo.MessageQuestion,
			Message: message,
			Detail:  detail,
			Buttons: []string{"继续", "取消"},
		})
		a.runOnMain(func() { done(err == nil && res.Button == 0) })
	}()
}

func (a *App) errorf(err error) {
	if err == nil {
		return
	}
	a.setStatus("错误： %v", err)
	mygo.Dialog.Error("出错了", err.Error())
}

// openFolder shows a folder in Explorer.
func openFolder(dir string) error {
	if dir == "" {
		return fmt.Errorf("还没有选择文件夹")
	}
	return exec.Command("explorer", filepath.Clean(dir)).Start()
}

// placeholdersOf returns the distinct placeholders of a set of templates, in
// the order they first appear.
func placeholdersOf(files []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		var names []string
		var err error
		switch strings.ToLower(filepath.Ext(f)) {
		case ".docx":
			names, err = docx.Placeholders(f)
		case ".xlsx":
			names, err = xlsx.Placeholders(f)
		default:
			continue
		}
		if err != nil {
			return out, fmt.Errorf("%s: %w", filepath.Base(f), err)
		}
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out, nil
}

// sortFiles keeps a folder listing readable.
func sortFiles(files []string) {
	sort.Slice(files, func(i, j int) bool { return files[i] < files[j] })
}

// listTemplates returns the Word and Excel files of a folder.
func listTemplates(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), "~$") {
			continue
		}
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".docx", ".xlsx", ".doc", ".wps", ".wpt", ".xls", ".et":
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sortFiles(files)
	return files, nil
}

// values collects what the entry form holds right now.
func (a *App) values() map[string]string {
	out := make(map[string]string, len(a.fields))
	for _, f := range a.fields {
		out[f.name] = f.Value()
	}
	return out
}

// setOutputDir gives the current scheme its own output folder and remembers it.
func (a *App) setOutputDir(dir string) {
	a.outDir = dir
	settings := a.store.Settings()
	settings.LastOutputDir = dir
	a.store.SetSettings(settings)
	if a.schemeName != "" {
		scheme := a.scheme
		scheme.OutputDir = dir
		a.scheme = scheme
		a.edit = scheme
		a.store.SetScheme(a.schemeName, scheme)
	}
	if err := a.store.Save(); err != nil {
		a.errorf(err)
	}
}

// generate writes the filled documents, asking first about overwrites.
func (a *App) generate() {
	if a.busy {
		return
	}
	if len(a.scheme.TemplateFiles) == 0 {
		a.setStatus("这个方案还没有模板文件，先到「配置文档组合」里添加")
		return
	}
	if a.outDir == "" {
		a.setStatus("先选择输出文件夹")
		return
	}
	values := a.values()
	root := fill.Root(a.scheme, values, a.outDir)
	if existing := fill.Existing(a.scheme.TemplateFiles, root); len(existing) > 0 && len(a.overwrite) == 0 {
		a.overwrite = existing
		a.setStatus("「%s」里已有 %d 个同名文件", filepath.Base(root), len(existing))
		return
	}
	a.overwrite = nil
	scheme := a.scheme
	dir := a.outDir
	a.busy = true
	a.setStatus("正在生成 %d 份文档…", len(scheme.TemplateFiles))
	go func() {
		written, err := fill.Generate(scheme, values, dir)
		a.runOnMain(func() {
			a.busy = false
			if err != nil {
				a.errorf(err)
				return
			}
			a.store.SaveInputs(a.schemeName, values)
			record := map[string]string{"__timestamp__": time.Now().Format("2006-01-02 15:04:05")}
			for k, v := range values {
				record[k] = v
			}
			a.store.AddHistory(a.schemeName, record)
			settings := a.store.Settings()
			settings.LastOutputDir = dir
			a.store.SetSettings(settings)
			if err := a.store.Save(); err != nil {
				a.errorf(err)
				return
			}
			a.refreshHistory()
			a.setStatus("已生成 %d 份文档到 %s", len(written), root)
		})
	}()
}
