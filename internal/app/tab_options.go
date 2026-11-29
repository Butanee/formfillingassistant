package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// optionsTab is the 选项设置 page.
func (a *App) optionsTab(c *ui.Context) {
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Gap(10).MaxWidth(620).Children(func() {
			ui.Text(c, "文档表格批量填写助手").FontSize(18).Bold()
			ui.Text(c, "版本 v"+a.version).FontSize(12).TextColor(c.Theme().TextMuted)
			ui.Text(c, "自动识别 Word（.docx）和 Excel（.xlsx）模板里的 {占位符}，填写一次，生成整套文档。").FontSize(13)
			ui.Divider(c)
			ui.Text(c, fmt.Sprintf("配置文件：%s", a.store.Path())).FontSize(12).TextColor(c.Theme().TextMuted)
			ui.Text(c, "转换 .wps/.doc/.et/.xls 需要本机装有 WPS 或 Office。").FontSize(12).TextColor(c.Theme().TextMuted)
			ui.Divider(c)
			ui.Text(c, "原项目：Python 版 咸鱼网友 TianDanAssistant").FontSize(12)
			ui.Row(c).Gap(12).Children(func() {
				ui.Link(c, "Gitee", "https://gitee.com/xianyuwangyou/TianDanAssistant")
				ui.Link(c, "GitHub", "https://github.com/XianYuWangYou/TianDanAssistant")
			})
		})
	})
}
