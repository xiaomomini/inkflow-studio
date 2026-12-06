# InkFlow Studio

从选题到发布的本地生产线。单文件程序，不需要 Python / Node / 数据库。

## 下载

见 [Releases](https://github.com/xiaomomini/inkflow-studio/releases)。

- Windows：`inkflow-studio-0.1.0-windows-amd64.zip`
- macOS (Apple Silicon)：`inkflow-studio-0.1.0-darwin-arm64.zip`
- Linux：`inkflow-studio-0.1.0-linux-amd64.zip`

## 它做什么

1. **选题**：基于每日番茄榜单快照，给出题材的在读、加架率与变化
2. **设定**：生成世界观 / 主角 / 金手指 / 开篇冲突
3. **大纲**：按卷与章生成要点
4. **写章**：按大纲顺序生成 2000-2600 字正文，带上一章衔接
5. **发布**：复制到平台（自动发布开发中）

## 使用

解压后双击 `inkflow.exe`，浏览器打开 `127.0.0.1:8420`。
在「设置」里填自己的 API（任何 OpenAI 兼容服务），Key 只存本机。

## 说明

- 自带模型 Key（BYOK），不代收 token 费用
- 数据与配置都在 `~/.inkflow/`，可备份、可迁移
- 当前为 0.1.0，发布功能未完成，欢迎反馈

反馈：xiaomo_mini@foxmail.com
