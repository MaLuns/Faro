<div align="center">
  <img src="resources/icon.png" width="88" alt="Faro">
  <h1>Faro</h1>
  <p><b>专为长篇小说创作设计的桌面写作工具，文稿、设定和历史版本保存在本机</b></p>
  <a href="mygo.json"><img src="https://img.shields.io/badge/version-0.1.0-e54646?style=flat-square" alt="版本 0.1.0"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-blue?style=flat-square" alt="GPL-3.0"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.27.3%2B-00ADD8?style=flat-square" alt="Go 1.27.3+"></a>
  <a href="https://github.com/egoist/mygo"><img src="https://img.shields.io/badge/MyGo-Native%20UI-5865F2?style=flat-square" alt="MyGo Native UI"></a>
</div>

## 功能

- **分卷写作** · 拖动章节排序，一键排版，全书搜索
- **专注写作** · 禅模式精简界面，小黑屋支持字数和时长目标
- **故事设定** · 用笔记、人物关系图和多条时间线梳理情节
- **版本历史** · 自动保存文稿，对比并恢复旧稿
- **写作统计** · 查看每日新增字数、写作时长和连续写作天数
- **导入导出** · 导入 TXT、Markdown，导出 TXT、Markdown 或 EPUB

## 快速开始

安装 Go 1.27.3+（Linux 另需 GTK 4.14+），在项目根目录运行

```sh
go run .
```

## 数据备份

- **单部作品** · 在书架选择「备份作品」，将正文、笔记和封面等导出为 JSON。
- **整个书库** · 在「设置 → 本机数据」中打开数据目录，退出 Faro 后复制整个目录。

## 许可证

[GNU General Public License v3.0](LICENSE)
