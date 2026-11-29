# 文档表格批量填写助手（Go 版）

自动识别 Word（.docx）和 Excel（.xlsx）模板里的 `{占位符}`，填一次数据，生成整套文档。
原项目是 Python + Tkinter 的 [TianDanAssistant](https://gitee.com/xianyuwangyou/TianDanAssistant)，这里是 Go 重写版：单文件 exe，原生界面，不依赖 Python。

## 环境

- Windows 10 / 11
- [mise](https://mise.jdx.dev/)：负责钉住 Go 版本（`mise.toml` 里 `go = "1.27.4"`）
- 转换 `.wps / .doc / .wpt / .xls / .et` 与「在 WPS/Word 里打开文档」需要本机装有 WPS 或 Office；纯填写不需要

## 用法

```sh
mise install          # 装 Go 1.27.4
mise run dev          # 开发态运行（mygo dev）
mise run build        # 构建 TianDanAssistant.exe（仓库根目录，GUI 子系统，启动不弹控制台窗口）
mise run test         # 跑测试
```

界面四个页签：

1. **数据录入**：选方案 → 填表 → 选输出目录 → 生成文档。可载入、删除历史记录。
2. **配置文档组合**：一个方案 = 方案名 + 模板文件列表 + 占位符顺序。可检测占位符、排序、给每个占位符指定输入类型（文本 / 下拉 / 日期）。
3. **配置文档模板**：选模板文件夹，扫描占位符、复制 `{占位符}` 到剪贴板、批量重命名/删除占位符、把旧格式转成 docx/xlsx、在 WPS/Word 里打开选中文档。
4. **选项设置**：版本、配置文件位置、原项目链接。

输出文件命名：`原文件名_已填充.docx`。

每个方案自带输出目录；若在「配置文档组合」里给方案选了「子目录名占位符」，生成时先在该目录下按这个占位符的填写值建子目录（非法字符换成 `_`，空值回退 `未命名_<时间戳>`），文档落进子目录。没选就不建子目录，行为与原版一致。已存在同名文件时先确认一次。

配置存在 exe 同目录的 `app_data.json`（不可写时退回 `%APPDATA%\TianDanAssistant`），结构与 Python 版一致，旧配置可直接拷过来用。

## 与原 Python 版的差异

- 去掉：Word/Excel 转 PDF、合并 PDF、自更新（原版这两块依赖本机 Office 且自更新是未完成的死代码）
- 修正：占位符跨 run 也能替换（Word 编辑后 `{姓名}` 常被拆成 `{姓`+`名}`，原版会漏填）；页眉页脚、文本框、嵌套表格里的占位符一并处理
- 保留：单破折号占位符语法 `{名字}`、方案/历史/输入类型三段式配置、日期字段自动填今天
- 许可：MIT（本重写版）

## 结构

```
main.go                窗口启动
internal/app           四个页签的界面与交互
internal/config        app_data.json 读写
internal/docx          OOXML 段内跨 run 替换（自建，无第三方依赖）
internal/xlsx          excelize 单元格替换
internal/fill          方案 → 批量生成
internal/office        PowerShell COM：格式转换、打开文档
testdata/templates     样本模板（测试只读拷贝）
```
