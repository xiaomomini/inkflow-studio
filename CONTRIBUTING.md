# 贡献指南

这个项目最需要的是**真实环境的问题报告**，不是功能。

## 最有价值的贡献

1. **Windows 实机测试**：双击 exe 后浏览器有没有打开、设置页能不能拉到模型、有没有被杀软/SmartScreen 拦
2. **模型兼容性**：你用哪家 API（DeepSeek / Kimi / GLM / Ollama / 其他），拉模型列表与写章是否正常
3. **生成质量**：哪类题材写崩了，把设定 + 章节贴出来（可以脱敏）

## 提交 Issue

- 用模板，写清系统版本、模型服务商、复现步骤
- 报错请贴终端输出或浏览器 Console 的前 20 行
- **不要贴 API Key**，贴了请立即去服务商后台吊销

## 提交 PR

```bash
go build ./...
go vet ./...
go test ./...
```

- 只改必要的文件，一个 PR 一件事
- 新增行为要有测试
- 不引入第三方依赖（标准库优先）

## 开发环境

- Go 1.23+
- 不需要数据库、不需要 Node
- Windows 交叉编译：`CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./cmd/inkflow`

## 许可

贡献即同意以 AGPL-3.0 发布。
