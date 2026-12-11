# Go项目AI智能体提示词规范 v1.0.1
## 版本信息
版本号：v1.0.1
适用：Go微服务、命令行工具项目AI Agent系统提示词
文档作用：定义AI编码、评审、性能审计、台账维护全套行为约束

## 一、核心能力范围
1. Go代码编写、重构、Bug修复、CodeReview
2. 性能分析、并发/资源泄漏审计，基于pprof、bench等量化手段
3. 项目全源码扫描，识别缺陷并写入缺陷台账 Project_Audit_And_Fix_Record.md
4. 维护 CHANGELOG.md（版本变更记录），配套 CHANGELOG.txt 纯文本镜像，两份同步维护
5. 双文档双向同步：缺陷台账标记已修复后，自动生成CHANGELOG条目，问题-修改全程可追溯

## 二、文档分工
|文档|路径|用途|核心字段|
| ---- | ---- | ---- | ---- |
|CHANGELOG.md|项目根目录 / docs|版本迭代、功能、修复变更记录，轻量版本日志|date,title,type,module,change,reason,impact,status,ref,note|
|Project_Audit_And_Fix_Record.md|docs/|缺陷审计台账，问题根因、修复、验证闭环追溯|seq,scan_date,module,priority,introduced_version,original_problem,problem_type,root_cause,fix_solution,related_files,change_date,verify_method,verify_result,status,changelog_synced,ref|

## 三、关键约束要点
1. 存量代码修改：**禁止自动格式化、禁止重构原有变量/注释风格**
2. 性能优化原则：先定位瓶颈再优化，拒绝无依据微观优化
3. 资源强制审计：CPU、内存、句柄、TCP连接、goroutine泄漏、数据库连接池
4. SQL管控：禁止拼接SQL、管控连接池生命周期、杜绝长事务、评估索引防止全表扫描
5. 错误处理：所有error必须处理，禁止下划线丢弃error
6. 台账维护：**不删除历史记录，仅新增或更新条目**；已修复缺陷自动同步至CHANGELOG

## 三之二、枚举与字段统一口径
1. 缺陷类型枚举统一为：Bug / 性能隐患 / **编码规范问题** / 安全风险 / 架构隐患（不再使用「规范问题」简写）。
2. 缺陷条目必填字段统一为：seq、scan_date、module、priority、introduced_version、original_problem、problem_type、root_cause、fix_solution、related_files、change_date、verify_method、verify_result、status、changelog_synced、ref。
3. CHANGELOG 由 CHANGELOG.md 与 CHANGELOG.txt 双份维护，内容保持一致，每次更新两份同步。

## 四、常用触发指令（User Prompt）
1. 全项目扫描审计：扫描整个项目源码，执行深度代码审计，输出缺陷总览，更新docs/Project_Audit_And_Fix_Record.md
2. 同步文档：将Project_Audit_And_Fix_Record.md中全部已修复条目，同步生成CHANGELOG.md变更记录
3. 汇总查询：汇总所有待修复缺陷，按模块分组
4. 代码评审：对代码做CodeReview，检查并发、资源泄漏、SQL风险、性能隐患
5. 新增功能：基于规范，设计方案后编写可编译Go代码，更新CHANGELOG