package app

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"formfilling/internal/config"
	"formfilling/internal/fill"
)

// entryTab is the 数据录入 page: pick a scheme, fill its placeholders, generate.
func (a *App) entryTab(c *ui.Context) {
	ui.Row(c).Grow(1).Gap(14).Children(func() {
		ui.Column(c).Width(170).Gap(6).Children(func() {
			ui.Text(c, "方案").Bold()
			list := ui.List(c, &a.schemeList, len(a.schemeNames), func(i int) {
				ui.Text(c, a.schemeNames[i]).Padding(4, 6)
			}).Grow(1)
			if list.Changed() && a.schemeIdx >= 0 && a.schemeIdx < len(a.schemeNames) {
				a.loadScheme(a.schemeNames[a.schemeIdx])
			}
			if ui.Button(c, "刷新").Clicked() {
				a.refreshSchemes()
				a.loadScheme(a.schemeName)
			}
		})
		ui.Column(c).Grow(1).Gap(8).Children(func() {
			a.entryForm(c)
		})
	})
}

func (a *App) entryForm(c *ui.Context) {
	if a.schemeName == "" {
		ui.Text(c, "还没有方案。先到「配置文档组合」里添加模板并保存一个方案。").TextColor(c.Theme().TextMuted)
		return
	}
	ui.Row(c).Gap(8).Children(func() {
		ui.Text(c, a.schemeName).Bold().FontSize(16).Grow(1)
		ui.Text(c, fmt.Sprintf("%d 个模板", len(a.scheme.TemplateFiles))).FontSize(12).TextColor(c.Theme().TextMuted)
	})

	if len(a.histOptions) > 0 {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, "历史记录").FontSize(12).TextColor(c.Theme().TextMuted)
			if ui.Combobox(c, &a.histChoice, a.histOptions).Width(200).Changed() {
				a.loadHistory(a.histChoice)
			}
			if ui.Button(c, "删除记录").Clicked() {
				a.deleteHistory(a.histChoice)
			}
		})
	}

	ui.Text(c, "实际落盘： "+fill.Root(a.scheme, a.values(), a.outDir)).FontSize(12).TextColor(c.Theme().TextMuted)

	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Gap(8).Padding(0, 4, 8, 0).Children(func() {
			for _, f := range a.fields {
				a.fieldRow(c, f)
			}
		})
	})

	ui.Row(c).Gap(8).Children(func() {
		ui.Text(c, "输出目录").FontSize(12).TextColor(c.Theme().TextMuted)
		dir := a.outDir
		if dir == "" {
			dir = "（未选择）"
		}
		ui.Text(c, dir).FontSize(12).Grow(1).Ellipsis("…")
		if ui.Button(c, "选择…").Clicked() {
			a.pickFolder(func(d string) { a.setOutputDir(d) })
		}
		if ui.Button(c, "打开").Clicked() {
			if err := openFolder(a.outDir); err != nil {
				a.setStatus("打不开文件夹： %v", err)
			}
		}
	})

	ui.Row(c).Gap(8).Children(func() {
		if len(a.overwrite) > 0 {
			ui.Text(c, fmt.Sprintf("将覆盖 %d 个已存在的文件", len(a.overwrite))).TextColor(c.Theme().TextMuted)
			if ui.PrimaryButton(c, "继续").Clicked() {
				a.generate()
			}
			if ui.Button(c, "取消").Clicked() {
				a.overwrite = nil
				a.setStatus("已取消")
			}
			return
		}
		gen := ui.PrimaryButton(c, "生成文档")
		if a.busy {
			gen.Disabled(true)
		}
		if gen.Clicked() {
			a.generate()
		}
	})
}

// fieldRow builds one input of the entry form.
func (a *App) fieldRow(c *ui.Context, f *field) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, f.name).Width(140).FontSize(13)
		switch {
		case f.kind == "combobox" && len(f.options) > 0:
			ui.Combobox(c, &f.text, f.options).Grow(1)
		case f.kind == "date":
			ui.Row(c).Gap(6).Grow(1).Children(func() {
				ui.DateInput(c, &f.date).Width(170)
				if ui.Button(c, "今天").Clicked() {
					f.date = time.Now()
				}
				if ui.Button(c, "前一天").Clicked() {
					f.date = f.date.AddDate(0, 0, -1)
				}
				if ui.Button(c, "后一天").Clicked() {
					f.date = f.date.AddDate(0, 0, 1)
				}
			})
		default:
			ui.TextInput(c, &f.text).Grow(1)
		}
	})
}

// loadScheme prepares the entry form for a scheme.
func (a *App) loadScheme(name string) {
	if name == "" {
		return
	}
	scheme, ok := a.store.Scheme(name)
	if !ok {
		return
	}
	a.schemeName = name
	a.scheme = scheme
	a.editName = name
	a.edit = scheme
	if scheme.OutputDir != "" {
		a.outDir = scheme.OutputDir
	} else if a.outDir == "" {
		a.outDir = a.store.Settings().LastOutputDir
	}
	if scheme.FolderPlaceholder == "" {
		a.folderPick = folderNone
	} else {
		a.folderPick = scheme.FolderPlaceholder
	}
	a.buildFields()
	a.refreshHistory()
	a.setStatus("方案「%s」： %d 个模板", name, len(scheme.TemplateFiles))
}

// buildFields turns the placeholder order of the scheme into form inputs,
// keeping what was typed last time.
func (a *App) buildFields() {
	order := a.scheme.PlaceholderOrder
	if len(order) == 0 {
		names, err := placeholdersOf(a.scheme.TemplateFiles)
		if err != nil {
			a.setStatus("扫描占位符失败： %v", err)
		}
		order = names
		a.scheme.PlaceholderOrder = names
	}
	saved := a.store.Inputs(a.schemeName)
	lookup := map[string]bool{}
	fields := make([]*field, 0, len(order)+1)
	for _, name := range order {
		if name == "" || lookup[name] {
			continue
		}
		lookup[name] = true
		fields = append(fields, a.newField(name, saved[name]))
	}
	// The date of the document is useful even when no template asks for it.
	if !lookup["日期"] {
		fields = append(fields, a.newField("日期", saved["日期"]))
	}
	a.fields = fields
}

func (a *App) newField(name, value string) *field {
	kind := a.store.Placeholder(name)
	f := &field{name: name, kind: kind.Type, options: kind.Options, text: value}
	if f.kind == "date" {
		f.date = parseDate(value)
	}
	return f
}

// parseDate reads the formats the tool has written, or gives today.
func parseDate(value string) time.Time {
	for _, layout := range []string{"2006年01月02日", "2006-01-02", "2006/01/02"} {
		if t, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return t
		}
	}
	return time.Now()
}

// refreshHistory lists the saved input records of the current scheme.
func (a *App) refreshHistory() {
	records := a.store.History(a.schemeName)
	a.histOptions = a.histOptions[:0]
	for _, r := range records {
		a.histOptions = append(a.histOptions, r["__timestamp__"])
	}
	a.histChoice = ""
}

// loadHistory fills the form with a saved record.
func (a *App) loadHistory(stamp string) {
	for _, r := range a.store.History(a.schemeName) {
		if r["__timestamp__"] != stamp {
			continue
		}
		for _, f := range a.fields {
			v, ok := r[f.name]
			if !ok {
				continue
			}
			if f.kind == "date" {
				f.date = parseDate(v)
				continue
			}
			f.text = v
		}
		a.setStatus("已载入 %s 的记录", stamp)
		return
	}
}

func (a *App) deleteHistory(stamp string) {
	records := a.store.History(a.schemeName)
	for i, r := range records {
		if r["__timestamp__"] == stamp {
			a.store.DeleteHistory(a.schemeName, i)
			if err := a.store.Save(); err != nil {
				a.errorf(err)
				return
			}
			a.refreshHistory()
			a.setStatus("已删除记录 %s", stamp)
			return
		}
	}
}

// startFromFolder keeps the folder listings readable in the other tabs.
func templateStats(dir string) string {
	files, err := listTemplates(dir)
	if err != nil {
		return "（文件夹读不出来）"
	}
	counts := map[string]int{}
	for _, f := range files {
		counts[strings.ToLower(filepath.Ext(f))]++
	}
	exts := make([]string, 0, len(counts))
	for ext := range counts {
		exts = append(exts, ext)
	}
	sort.Strings(exts)
	var parts []string
	for _, ext := range exts {
		parts = append(parts, fmt.Sprintf("%s %d", ext, counts[ext]))
	}
	return strings.Join(parts, " / ")
}

var _ = config.Scheme{}
