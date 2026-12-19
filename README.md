# InkFlow Studio

[![CI](https://github.com/xiaomomini/inkflow-studio/actions/workflows/ci.yml/badge.svg)](https://github.com/xiaomomini/inkflow-studio/actions/workflows/ci.yml)

从选题到发布的本地生产线。**单个二进制，无运行时依赖**（不需要 Python / Node / Docker）。

> **需要你帮忙：Windows 实机测试。** 我没有 Windows 机器，跨平台构建能过 CI，但真实启动、SmartScreen、杀软拦截只能靠有机器的人。跑一次，在 [Issue #1](https://github.com/xiaomomini/inkflow-studio/issues/1) 回三行结果就够。

## 下载

[Releases](https://github.com/xiaomomini/inkflow-studio/releases) 提供 Windows / macOS(arm64) / Linux 版本。

**不知写什么？** 每日番茄榜单快照（10 榜 × TOP50，含在读/加架/趋势）在 http://47.254.78.206/rank/ ，选题前先看一眼。

## 它做什么

选题 → 设定 → 大纲 → 写章 → 发布。本地 Web 界面，数据存 SQLite，模型 Key 只存在本机（BYOK）。

## 构建

```bash
export PATH="$HOME/.local/go/bin:$PATH"
CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/inkflow ./cmd/inkflow

# Windows（交叉编译，一条命令）
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o bin/inkflow.exe ./cmd/inkflow
```

产物约 **7 MB**，静态链接，`ldd` 显示 not a dynamic executable。

## 使用

```bash
./bin/inkflow init                  # 建库（~/.inkflow/inkflow.db）
./bin/inkflow sync                  # 导入榜单快照
./bin/inkflow topic --top 10        # 看选题候选
./bin/inkflow status                # 列出书与当前步骤
```

数据源默认 `~/projects/fanqie-rank-scout/docs/data/api`，可用 `--source` 覆盖。

## 状态

- **P0 完成**：CLI 骨架 + SQLite + 快照导入 + 选题（Go）
- P1：设定 / 大纲 / 写章（调模型）
- P2：本地 Web 五步向导
- P3：打包分发（Windows zip + 许可校验）

详见 [SPEC.md](SPEC.md)。`prototype/` 是最初的 Python 版，仅作参考。

## 技术选择

| 层 | 选择 | 理由 |
|---|---|---|
| 语言 | Go | 单二进制、交叉编译、反编译成本高 |
| 存储 | SQLite（modernc.org/sqlite，纯 Go） | 无需 cgo，交叉编译无痛 |
| 浏览器 | chromedp（CDP） | 驱动用户已装的 Chrome，不打包浏览器 |
| 模型 | OpenAI 兼容 HTTP | 用户自带 key |
| 界面 | embed.FS + net/http | 前端打进二进制 |
