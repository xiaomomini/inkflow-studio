# InkFlow Studio · MVP 规格（P0）

> 一句话：**从选题到发布的一条本地生产线**。用户只决定写什么，其余交给它。

## 1. 目标用户

| 用户 | 现状 | 我们要解决的 |
|---|---|---|
| 兼职写手 | 手动翻榜单、凭感觉选题、日更压力大 | 选题有依据，初稿有产出 |
| 小工作室 | 多本书、多账号，靠人盯 | 批量生产、状态可视 |

**不服务**：完全不懂电脑的人（需要 Docker 或一条命令）。

## 2. 核心闭环

```
读市场（每日榜单快照）
   ↓
定选题（题材体检：在读 / 加架率 / 24h 增量）
   ↓
设定 → 大纲 → 写章
   ↓
发布（复用本机浏览器登录态）
   ↓
回收数据（作品在读、涨跌）→ 回到市场
```

## 3. MVP 功能边界

**做：**
- 单用户、单机、一本书
- 五步向导：选题 / 设定 / 大纲 / 写章 / 发布
- 内置榜单快照（每日更新，可离线）
- 章节生成：多段式（大纲 → 细纲 → 正文），失败可重试
- 发布：Playwright 驱动本机 Chrome，用户自己登录一次
- 状态机：每本书当前步骤、卡点、下一步

**不做：**
- 多用户 / 云端同步 / 手机端
- 团队协作 / 权限
- 模型市场 / 自建模型
- 自动注册账号、绕过平台验证

## 4. 技术选型

| 层 | 选择 | 理由 |
|---|---|---|
| 运行时 | Python 3.11 单进程 | 现有代码是 Python，迁移成本最低 |
| 存储 | SQLite（单文件） | 零安装、可备份、可随包分发 |
| 编排 | 进程内任务队列（无 n8n） | 去掉最大依赖 |
| Web | FastAPI + 单页前端（原生 JS 或轻框架） | 一份代码跨平台 |
| 浏览器 | Playwright + 用户本机 Chrome profile | 复用登录态 |
| 模型 | OpenAI 兼容接口，用户自带 key | 不绑定供应商 |
| 打包 | Docker Compose + Windows 便携 zip（P3） | 先 Docker，后桌面壳 |

## 5. 数据模型（最小）

```sql
books(id, title, genre, status, current_step, created_at)
outlines(id, book_id, volume, seq, summary)
chapters(id, book_id, seq, title, content, status, word_count, published_at)
runs(id, book_id, step, status, error, started_at, finished_at)   -- 任务与重试
snapshots(day, board, book_ext_id, read, shelf, rank)            -- 榜单快照
profiles(id, name, genres, per_week, model_config)                -- 可选：写作偏好
```

## 6. 五步状态机

```
draft → topic_selected → setting_done → outline_done → writing → ready → publishing → published
                                   ↘ failed（任一步可重试）
```

每步的验收：
- 选题：有题材 + 3 个数据依据（在读中位、加架率、24h 增量）
- 设定：世界观/角色/金手指各一段，非空
- 大纲：至少 1 卷、每卷 ≥ 5 章要点
- 写章：单章 ≥ 2000 字，连续 3 章无重复段落
- 发布：平台后台出现该章节，状态可查

## 7. 验收标准（P1 结束）

- [ ] 一台干净机器，`pip install -e .` 后 `inkflow init` 建库
- [ ] `inkflow topic` 输出 3 个候选题材与数据依据
- [ ] `inkflow write` 从大纲生成 3 章，落库
- [ ] `inkflow publish` 在本机 Chrome 登录态下发布 1 章
- [ ] 全程不依赖 n8n、Postgres、任何云服务

## 8. 风险

| 风险 | 应对 |
|---|---|
| 平台风控 | 发布节奏可配，默认保守；不自动过验证码 |
| 质量不稳定 | 每步可人工确认；保留草稿与版本 |
| 范围蔓延 | 严格按上面“不做”清单 |
| 与现有 InkFlow 冲突 | 新仓独立，旧线只读数据，不改 |

## 9. 里程碑

```
P0  本规格 + 数据模型 + 仓库骨架        1 周
P1  CLI 引擎跑通一本书                  2-3 周
P2  本地 Web 五步向导                   2 周
P3  Docker 一键 + Windows 便携版        1 周
```

## 10. 与竞品的差异

| | 灵枢 | oh-story | 我们 |
|---|---|---|---|
| 形态 | Windows 桌面（闭源付费） | Agent 技能包 | 本地 Web + CLI |
| 强项 | 写作交互 | 提示词工程 | 数据 → 生产 → 发布闭环 |
| 数据 | 无 | 扫榜（弱） | 每日快照 + 增量 |
| 发布 | 无 | 无 | 有（浏览器登录态） |
