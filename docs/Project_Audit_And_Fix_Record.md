# 项目源码审计 & Bug缺陷修复全链路记录文档

> 文档目的：项目整体代码扫描审计，登记所有缺陷、隐患、修复方案；实现【原始问题 → 根因 → 修复 → 验证】全流程可追溯
> 维护规则：
> 1. 每次全量/增量源码扫描后新增缺陷条目；修复完成后更新对应条目，**历史记录只追加/更新，不物理删除**；归档时可折叠到文档末尾附录。
> 2. 字段固定，AI自动填充；可按模块、缺陷类型、状态、优先级筛选汇总。
> 3. 缺陷类型枚举：Bug / 性能隐患 / 编码规范问题 / 安全风险 / 架构隐患
> 4. 状态枚举：待修复 / 修复中 / 已修复 / 暂缓（暂缓需标注原因）
> 5. 优先级枚举：P0(阻塞/线上事故) / P1(影响核心功能) / P2(一般隐患) / P3(优化建议)
> 6. 扫描范围排除：vendor/、自动生成代码（*_gen.go、pb.go）、测试文件（*_test.go）、第三方依赖目录

---

## 📊 总览统计（AI每次扫描/更新后自动刷新）
- 最近扫描日期：2026-10-30
- 待修复总数：2
- 修复中总数：0
- 已修复总数：0
- 暂缓总数：0
- 缺陷分类统计：
  - Bug：1
  - 性能隐患：1
  - 编码规范问题：0
  - 安全风险：0
  - 架构隐患：0
- 优先级分布：P0=1 / P1=1 / P2=0 / P3=0

---

## 🔄 枚举映射表（双文档同步用）

### problem_type → CHANGELOG.type 映射
| 台账 problem_type | 映射 CHANGELOG type |
|---|---|
| Bug | 修复 |
| 性能隐患 | 优化 |
| 编码规范问题 | 修改 |
| 安全风险 | 修复 |
| 架构隐患 | 重构 |

### 台账 status → CHANGELOG.status 映射
| 台账 status | 映射 CHANGELOG status |
|---|---|
| 待修复 | 进行中 |
| 修复中 | 进行中 |
| 已修复 | 已完成 |
| 暂缓 | 待验证（备注栏标注暂缓原因） |

### 同步规则
- 当某条缺陷 status 变为【已修复】时，将 changelog_synced 置为 false；
- 执行同步指令后，为该条生成 CHANGELOG 记录，并把 changelog_synced 置为 true，同时在 ref 字段回填 CHANGELOG 条目链接；
- 已同步条目重复扫描时，只更新已有记录，不重复生成 CHANGELOG。

---

## 缺陷明细列表

### 序号：001
- scan_date：2026-10-30
- module：service/xxx.go
- priority：P1
- introduced_version：v1.1.0
- original_problem：高并发场景下TCP连接未关闭，句柄持续上涨
- problem_type：性能隐患
- root_cause：代码中 net.Conn 未执行 Close，异常分支缺少资源释放逻辑
- fix_solution：在 defer 中执行 conn.Close，异常路径确保资源释放；增加单元测试验证资源泄漏
- related_files：service/xxx.go
- change_date：
- verify_method：pprof + 压测观测句柄指标；单元测试
- verify_result：
- status：待修复
- changelog_synced：false
- ref：

---

### 序号：002
- scan_date：2026-10-30
- module：dao/sql.go
- priority：P0
- introduced_version：v1.0.0
- original_problem：连接池未设置 ConnMaxLifetime，长时间空闲连接被数据库端断开，请求偶发 io timeout
- problem_type：Bug
- root_cause：空闲 TCP 连接被 mysql 服务端关闭，go 侧仍复用失效连接
- fix_solution：设置 SetConnMaxLifetime、SetMaxIdleConns，增加连接健康检查
- related_files：dao/sql.go
- change_date：
- verify_method：压测 + 长时间稳定性测试
- verify_result：
- status：待修复
- changelog_synced：false
- ref：

---

> 新增条目继续往下追加

---

## 📎 附录：已归档缺陷明细
> 历史已修复且已归档的缺陷保留在此，不删除；仅折叠展示，供追溯。
