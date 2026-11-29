package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"formfilling/internal/config"
)

// schemeTab is the 配置文档组合 page: a scheme is a name, template files and a
// placeholder order.
func (a *App) schemeTab(c *ui.Context) {
	ui.Row(c).Grow(1).Gap(14).Children(func() {
		ui.Column(c).Width(170).Gap(6).Children(func() {
			ui.Text(c, "方案").Bold()
			list := ui.List(c, &a.editList, len(a.schemeNames), func(i int) {
				ui.Text(c, a.schemeNames[i]).Padding(4, 6)
			}).Grow(1)
			if list.Changed() && a.editIdx >= 0 && a.editIdx < len(a.schemeNames) {
				a.loadScheme(a.schemeNames[a.editIdx])
			}
		})
		ui.Column(c).Grow(1).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "方案名").FontSize(12).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &a.editName).Grow(1)
				if ui.Button(c, "新建").Clicked() {
					a.editName = ""
					a.edit = config.Scheme{OutputDir: a.store.Settings().LastOutputDir}
					a.folderPick = folderNone
					a.setStatus("输入方案名，加好模板后点保存")
				}
				if ui.PrimaryButton(c, "保存").Clicked() {
					a.saveEditScheme()
				}
				if ui.Button(c, "删除").Clicked() {
					a.deleteEditScheme()
				}
			})

			ui.Divider(c)

			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf("模板文件（%d）", len(a.edit.TemplateFiles))).FontSize(12).Grow(1)
				if ui.Button(c, "添加文件").Clicked() {
					a.pickFiles(func(paths []string) {
						a.edit.TemplateFiles = append(a.edit.TemplateFiles, paths...)
						a.setStatus("已添加 %d 个模板", len(paths))
					})
				}
				if ui.Button(c, "移除选中").Clicked() {
					a.removeTemplate()
				}
			})
			ui.List(c, &a.tplSel, len(a.edit.TemplateFiles), func(i int) {
				ui.Text(c, filepath.Base(a.edit.TemplateFiles[i])).Padding(4, 6)
			}).Height(130)

			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf("占位符顺序（%d）", len(a.edit.PlaceholderOrder))).FontSize(12).Grow(1)
				if ui.Button(c, "检测占位符").Clicked() {
					a.detectPlaceholders()
				}
				if ui.Button(c, "上移").Clicked() {
					a.movePlaceholder()
				}
			})
			list := ui.List(c, &a.orderList, len(a.edit.PlaceholderOrder), func(i int) {
				ui.Text(c, fmt.Sprintf("%d. %s", i+1, a.edit.PlaceholderOrder[i])).Padding(4, 6)
			}).Height(150)
			if list.Changed() {
				a.selectPlaceholder()
			}

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "子目录名占位符").FontSize(12).TextColor(c.Theme().TextMuted)
				options := append([]string{folderNone}, a.edit.PlaceholderOrder...)
				if ui.Select(c, &a.folderPick, options).Width(200).Changed() {
					if a.folderPick == folderNone {
						a.edit.FolderPlaceholder = ""
					} else {
						a.edit.FolderPlaceholder = a.folderPick
					}
				}
				ui.Text(c, "生成时按它的填写值建子目录").FontSize(11).TextColor(c.Theme().TextMuted)
			})

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "输入类型").FontSize(12).TextColor(c.Theme().TextMuted)
				ui.Select(c, &a.typeKind, []string{"entry", "combobox", "date"}).Width(120)
				ui.TextInput(c, &a.typeOpts).Grow(1).Placeholder("combobox 选项，用逗号分隔")
				if ui.Button(c, "应用").Clicked() {
					a.applyPlaceholderType()
				}
			})
		})
	})
}

// folderNone is the select entry for "no sub folder".
const folderNone = "（不建子目录）"

func (a *App) saveEditScheme() {
	name := strings.TrimSpace(a.editName)
	if name == "" {
		a.setStatus("方案名不能为空")
		return
	}
	a.edit.PlaceholderOrder = dedupe(a.edit.PlaceholderOrder)
	a.store.SetScheme(name, a.edit)
	if err := a.store.Save(); err != nil {
		a.errorf(err)
		return
	}
	a.refreshSchemes()
	a.editIdx = indexOf(a.schemeNames, name)
	a.schemeIdx = a.editIdx
	a.loadScheme(name)
	a.setStatus("已保存方案「%s」", name)
}

func (a *App) deleteEditScheme() {
	name := strings.TrimSpace(a.editName)
	if name == "" {
		return
	}
	a.confirm("删除方案「"+name+"」？", "模板文件本身不会被删除。", func(ok bool) {
		if !ok {
			return
		}
		a.store.DeleteScheme(name)
		if err := a.store.Save(); err != nil {
			a.errorf(err)
			return
		}
		a.refreshSchemes()
		a.editName = ""
		a.edit = config.Scheme{}
		a.setStatus("已删除方案「%s」", name)
	})
}

func (a *App) removeTemplate() {
	i := a.tplIdx
	if i < 0 || i >= len(a.edit.TemplateFiles) {
		a.setStatus("先选中要移除的模板")
		return
	}
	a.edit.TemplateFiles = append(a.edit.TemplateFiles[:i], a.edit.TemplateFiles[i+1:]...)
	a.tplIdx = max(0, i-1)
}

// detectPlaceholders scans the templates of the scheme being edited.
func (a *App) detectPlaceholders() {
	if len(a.edit.TemplateFiles) == 0 {
		a.setStatus("先添加模板文件")
		return
	}
	files := append([]string(nil), a.edit.TemplateFiles...)
	a.setStatus("正在检测占位符…")
	go func() {
		names, err := placeholdersOf(files)
		a.runOnMain(func() {
			if err != nil {
				a.errorf(err)
				return
			}
			a.edit.PlaceholderOrder = names
			a.setStatus("检测到 %d 个占位符", len(names))
		})
	}()
}

func (a *App) movePlaceholder() {
	i := a.orderIdx
	if i <= 0 || i >= len(a.edit.PlaceholderOrder) {
		return
	}
	order := a.edit.PlaceholderOrder
	order[i-1], order[i] = order[i], order[i-1]
	a.orderIdx = i - 1
}

// selectPlaceholder loads the input type of the placeholder just chosen.
func (a *App) selectPlaceholder() {
	if a.orderIdx < 0 || a.orderIdx >= len(a.edit.PlaceholderOrder) {
		return
	}
	name := a.edit.PlaceholderOrder[a.orderIdx]
	p := a.store.Placeholder(name)
	a.typeKind = p.Type
	a.typeOpts = strings.Join(p.Options, ",")
}

func (a *App) applyPlaceholderType() {
	if a.orderIdx < 0 || a.orderIdx >= len(a.edit.PlaceholderOrder) {
		a.setStatus("先选中一个占位符")
		return
	}
	name := a.edit.PlaceholderOrder[a.orderIdx]
	kind := a.typeKind
	if kind == "" {
		kind = "entry"
	}
	p := config.Placeholder{Type: kind}
	if kind == "combobox" {
		for _, opt := range strings.Split(a.typeOpts, ",") {
			if opt = strings.TrimSpace(opt); opt != "" {
				p.Options = append(p.Options, opt)
			}
		}
	}
	a.store.SetPlaceholder(name, p)
	if err := a.store.Save(); err != nil {
		a.errorf(err)
		return
	}
	a.rebuildField(name)
	a.setStatus("「%s」的输入类型： %s", name, kind)
}

// rebuildField keeps a typed value when a placeholder changes its input type.
func (a *App) rebuildField(name string) {
	p := a.store.Placeholder(name)
	for _, f := range a.fields {
		if f.name != name {
			continue
		}
		value := f.Value()
		f.kind = p.Type
		f.options = p.Options
		if f.kind == "date" {
			f.date = parseDate(value)
		} else {
			f.text = value
		}
	}
}

func dedupe(names []string) []string {
	seen := map[string]bool{}
	out := names[:0]
	for _, n := range names {
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

func indexOf(names []string, want string) int {
	for i, n := range names {
		if n == want {
			return i
		}
	}
	return 0
}
