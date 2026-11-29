package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"formfilling/internal/docx"
	"formfilling/internal/office"
	"formfilling/internal/xlsx"
)

// templateTab is the 配置文档模板 page: the files of a template folder and the
// placeholders they hold, to copy, rename, delete and convert.
func (a *App) templateTab(c *ui.Context) {
	ui.Column(c).Grow(1).Gap(8).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, "模板文件夹").FontSize(12).TextColor(c.Theme().TextMuted)
			dir := a.tplDir
			if dir == "" {
				dir = "（未选择）"
			}
			ui.Text(c, dir).FontSize(12).Grow(1).Ellipsis("…")
			if ui.Button(c, "选择…").Clicked() {
				a.pickFolder(func(d string) {
					a.tplDir = d
					s := a.store.Settings()
					s.LastTemplateDir = d
					a.store.SetSettings(s)
					_ = a.store.Save()
					a.rescanTemplates()
				})
			}
			if ui.Button(c, "刷新").Clicked() {
				a.rescanTemplates()
			}
			if ui.Button(c, "打开").Clicked() {
				if err := openFolder(a.tplDir); err != nil {
					a.setStatus("%v", err)
				}
			}
		})

		if a.tplDir != "" {
			ui.Text(c, templateStats(a.tplDir)).FontSize(12).TextColor(c.Theme().TextMuted)
		}
		if a.convertLog != "" {
			ui.Text(c, a.convertLog).FontSize(12).TextColor(c.Theme().TextMuted)
		}

		ui.Row(c).Grow(1).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Row(c).Gap(6).Children(func() {
					ui.Text(c, fmt.Sprintf("文件（%d）", len(a.tplFiles))).FontSize(12).Grow(1)
					if ui.Button(c, "打开文档").Clicked() {
						a.openSelectedTemplate()
					}
					if ui.Button(c, "转换为 docx/xlsx").Clicked() {
						a.convertLegacy()
					}
				})
				list := ui.List(c, &a.tplList, len(a.tplFiles), func(i int) {
					ui.Text(c, filepath.Base(a.tplFiles[i])).Padding(4, 6)
				}).Grow(1)
				if list.DoubleClicked() {
					a.openSelectedTemplate()
				}
			})

			ui.Column(c).Width(280).Gap(6).Children(func() {
				ui.Text(c, fmt.Sprintf("占位符（%d）", len(a.placeholders))).FontSize(12)
				list := ui.List(c, &a.phList, len(a.placeholders), func(i int) {
					ui.Text(c, "{"+a.placeholders[i]+"}").Padding(4, 6)
				}).Height(240)
				if list.Changed() {
					a.newName = a.selectedPlaceholder()
				}
				ui.Row(c).Gap(6).Children(func() {
					ui.TextInput(c, &a.newName).Grow(1).Placeholder("新占位符名")
					if ui.Button(c, "复制").Clicked() {
						name := strings.TrimSpace(a.newName)
						if name == "" {
							a.setStatus("先输入或选中一个占位符")
							return
						}
						mygo.Clipboard.WriteText("{" + name + "}")
						a.setStatus("已复制 {%s} 到剪贴板，粘到文档里即可", name)
					}
				})
				ui.Row(c).Gap(6).Children(func() {
					if ui.Button(c, "重命名").Clicked() {
						a.renamePlaceholder()
					}
					if ui.Button(c, "删除").Clicked() {
						a.deletePlaceholder()
					}
				})
			})
		})
	})
}

func (a *App) selectedPlaceholder() string {
	if a.phIdx < 0 || a.phIdx >= len(a.placeholders) {
		return a.newName
	}
	return a.placeholders[a.phIdx]
}

// rescanTemplates reloads the folder listing and its placeholders.
func (a *App) rescanTemplates() {
	if a.tplDir == "" {
		return
	}
	files, err := listTemplates(a.tplDir)
	if err != nil {
		a.errorf(err)
		return
	}
	a.tplFiles = files
	a.fileIdx = 0
	names, err := placeholdersOf(files)
	if err != nil {
		a.errorf(err)
		return
	}
	a.placeholders = names
	a.setStatus("扫描到 %d 个文件， %d 个占位符", len(files), len(names))
}

func (a *App) openSelectedTemplate() {
	if a.fileIdx < 0 || a.fileIdx >= len(a.tplFiles) {
		a.setStatus("先选中一个文件")
		return
	}
	path := a.tplFiles[a.fileIdx]
	go func() {
		if err := office.OpenDocument(path); err != nil {
			a.runOnMain(func() { a.errorf(err) })
		}
	}()
}

// convertLegacy turns .wps, .doc, .wpt, .xls and .et files into .docx and .xlsx.
func (a *App) convertLegacy() {
	if a.tplDir == "" {
		a.setStatus("先选择模板文件夹")
		return
	}
	files := append([]string(nil), a.tplFiles...)
	if len(files) == 0 {
		a.setStatus("文件夹里没有文件")
		return
	}
	a.busy = true
	a.setStatus("正在转换 %d 个文件…", len(files))
	go func() {
		converted, err := office.ConvertToOOXML(files)
		a.runOnMain(func() {
			a.busy = false
			if err != nil {
				a.setStatus("转换有失败的文件：%v", err)
			} else {
				a.setStatus("已转换 %d 个文件", len(converted))
			}
			a.rescanTemplates()
		})
	}()
}

// renamePlaceholder renames the selected placeholder in every template of the
// folder, and in the stored schemes.
func (a *App) renamePlaceholder() {
	oldName := a.selectedPlaceholder()
	newName := strings.TrimSpace(a.newName)
	if oldName == "" || newName == "" || newName == oldName {
		a.setStatus("选中占位符，并在输入框里填新名字")
		return
	}
	files := append([]string(nil), a.tplFiles...)
	a.busy = true
	go func() {
		var failures []string
		for _, f := range files {
			var err error
			switch strings.ToLower(filepath.Ext(f)) {
			case ".docx":
				err = docx.Rename(f, oldName, newName)
			case ".xlsx":
				err = xlsx.Rename(f, oldName, newName)
			default:
				continue
			}
			if err != nil {
				failures = append(failures, filepath.Base(f))
			}
		}
		a.runOnMain(func() {
			a.busy = false
			if len(failures) > 0 {
				a.setStatus("这些文件改不动：%s", strings.Join(failures, "，"))
			} else {
				a.setStatus("已把 {%s} 改名为 {%s}，记得在方案里重新检测占位符", oldName, newName)
			}
			a.rescanTemplates()
		})
	}()
}

// deletePlaceholder removes the selected placeholder from every template of the
// folder.
func (a *App) deletePlaceholder() {
	name := a.selectedPlaceholder()
	if name == "" {
		a.setStatus("先选中一个占位符")
		return
	}
	files := append([]string(nil), a.tplFiles...)
	a.confirm("从文件夹里所有模板删除 {"+name+"}？", "只会删掉占位符本身，其他文字不动。", func(ok bool) {
		if !ok {
			return
		}
		a.busy = true
		go func() {
			var failures []string
			for _, f := range files {
				var err error
				switch strings.ToLower(filepath.Ext(f)) {
				case ".docx":
					err = docx.Delete(f, name)
				case ".xlsx":
					err = xlsx.Delete(f, name)
				default:
					continue
				}
				if err != nil {
					failures = append(failures, filepath.Base(f))
				}
			}
			a.runOnMain(func() {
				a.busy = false
				if len(failures) > 0 {
					a.setStatus("这些文件改不动：%s", strings.Join(failures, "，"))
				} else {
					a.setStatus("已删除 {%s}", name)
				}
				a.rescanTemplates()
			})
		}()
	})
}
