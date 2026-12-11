# Go项目AI Agent 文档体系说明（README）

> 本目录是一套面向 Go 后端项目的 AI 辅助开发 + 质量追溯文档体系，版本 v1.0.1。

## 文档清单

| 文件 | 位置 | 用途 |
|---|---|---|
| `Go_Agent_System_Prompt_v1.0.1.md` | 根目录 | AI 系统提示词本体，直接复制到 Agent 的 System Prompt 框 |
| `AI_Agent_Rule_v1.0.1.md` | 根目录 | 规则规范，字段定义、枚举口径、约束要点的权威说明 |
| `CHANGELOG.md` | 根目录 | 版本变更、功能迭代记录（轻量，每次提交更新） |
| `CHANGELOG.txt` | 根目录 | CHANGELOG.md 的纯文本镜像，双份同步维护（字段与内容必须一致） |
| `docs/Project_Audit_And_Fix_Record.md` | docs/ | 源码审计、缺陷根因、修复方案、验证结果（全链路可追溯） |
| `AI_Agent_Prompt_Commands.md` | 根目录 | 常用 User Prompt 触发指令，复制即用 |

## 两本台账的分工
- **CHANGELOG.md**：对外/对版本——"这次发布改了什么"
- **缺陷台账**：对质量/对追溯——"发现了什么问题、根因是什么、怎么修的、验证过没有"

## 维护顺序
1. 扫描代码 → 缺陷台账新增条目（status=待修复）
2. 修复代码 → 更新台账（status=已修复，changelog_synced=false）
3. 同步 → 自动生成 CHANGELOG 记录，changelog_synced=true
4. 每次更新刷新两份文档顶部汇总区；CHANGELOG.md 与 CHANGELOG.txt 同步更新，二者内容必须一致

## 枚举映射速查
- 缺陷类型 → CHANGELOG 类型：Bug→修复，性能隐患→优化，编码规范问题→修改，安全风险→修复，架构隐患→重构
- 缺陷状态 → CHANGELOG 状态：待修复/修复中→进行中，已修复→已完成，暂缓→待验证
