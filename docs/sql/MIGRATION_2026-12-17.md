# 迁移执行清单（2026-12-17 批次：20–23 号）

> 适用库：`freeswitch`（MySQL 8，utf8mb4）
> 关联台账：`docs/Bug_Ledger_2026-12-16.md` 中 BUG-BE-071 / 048 / 047 / 075
> 本批次只**新增表**，不改动 `cdr` / `tb_sip_account` / `fs_xml_config` 等既有表结构，回滚成本低。

## 1. 本批次迁移与依赖

| 顺序 | 文件 | 新增对象 | 关联问题 | 说明 |
|---|---|---|---|---|
| 1 | `20_pbx_role_permission.sql` | 表 `pbx_role_permission` + admin/operator/viewer 种子数据 | BUG-BE-071 | 角色权限点落库；服务端 60s 缓存，最多 1 分钟生效；缺表时回退代码静态表 |
| 2 | `21_pbx_acd_call.sql` | 表 `pbx_acd_call` | BUG-BE-048 | ACD 呼叫终态（队列/坐席维度），与 `cdr.uuid` 关联；报表 `byQueue`/`byAgent` 数据源 |
| 3 | `22_pbx_daily_stat.sql` | 表 `pbx_cdr_daily_stat`、`pbx_acd_daily_stat` | BUG-BE-047 | 话务日汇总；后端启动自动回填最近 30 天，之后每小时重算最近两天 |
| 4 | `23_pbx_export_task.sql` | 表 `pbx_export_task` | BUG-BE-075 | 异步导出任务；导出文件落盘目录由 `Export.Dir` 配置（默认 `data/exports`） |

依赖关系：`22` 的 ACD 汇总读取 `21` 的表运行期数据，两者无外键，建表顺序不影响执行，但建议按 1→4 顺序执行以便对账。

## 2. 执行前检查

```sql
-- 版本与字符集（要求 MySQL 8.x）
SELECT VERSION(), @@character_set_server, @@collation_server;
-- 目标库
SELECT DATABASE();
-- 确认对象尚不存在（应返回空）
SELECT table_name FROM information_schema.tables
 WHERE table_schema = DATABASE()
   AND table_name IN ('pbx_role_permission','pbx_acd_call','pbx_cdr_daily_stat','pbx_acd_daily_stat','pbx_export_task');
-- 数据规模（评估 22 号回填耗时：30 天 cdr 聚合）
SELECT COUNT(*) FROM cdr WHERE start_stamp >= DATE_SUB(NOW(), INTERVAL 30 DAY);
```

要求：磁盘剩余空间 ≥ 1 GB；执行账号具备 `CREATE / INSERT` 权限；低峰期执行（22 号首次回填会在后端启动时跑 30 天聚合）。

## 3. 执行方式

```bash
# 逐个文件执行（每个文件自带 SET NAMES utf8mb4）
mysql -h <host> -P <port> -u <user> -p --default-character-set=utf8mb4 freeswitch < docs/sql/20_pbx_role_permission.sql
mysql -h <host> -P <port> -u <user> -p --default-character-set=utf8mb4 freeswitch < docs/sql/21_pbx_acd_call.sql
mysql -h <host> -P <port> -u <user> -p --default-character-set=utf8mb4 freeswitch < docs/sql/22_pbx_daily_stat.sql
mysql -h <host> -P <port> -u <user> -p --default-character-set=utf8mb4 freeswitch < docs/sql/23_pbx_export_task.sql
```

说明：文件末尾的巡检 `SELECT` 只会输出结果，不影响建表；也可只取 `CREATE TABLE` / `INSERT` 部分执行。

## 4. 执行后校验

```sql
-- 1) 对象存在性（应 5 行）
SELECT table_name FROM information_schema.tables
 WHERE table_schema = DATABASE()
   AND table_name IN ('pbx_role_permission','pbx_acd_call','pbx_cdr_daily_stat','pbx_acd_daily_stat','pbx_export_task')
 ORDER BY table_name;

-- 2) 权限种子数据（期望 1 条 admin 通配 + 56 条 operator + 16 条 viewer）
SELECT role, COUNT(*) FROM pbx_role_permission GROUP BY role;

-- 3) 后端行为验证
--    a. 重启后日志出现 stat backfill done（22 号汇总回填）
--    b. 运营 1 分钟后重新登录，admin/operator/viewer 菜单与按钮一致（20 号生效）
--    c. 话务报表出现 byQueue / byAgent 段落（21 号有数据后）
--    d. POST /api/v1/exports 创建任务 → 状态 succeeded → 下载 CSV（23 号）
```

## 5. 回滚

本批次全部为新增对象，回滚即删表（会丢失任务记录/汇总数据，不影响业务主链路）：

```sql
DROP TABLE IF EXISTS pbx_export_task;
DROP TABLE IF EXISTS pbx_acd_daily_stat;
DROP TABLE IF EXISTS pbx_cdr_daily_stat;
DROP TABLE IF EXISTS pbx_acd_call;
DROP TABLE IF EXISTS pbx_role_permission;   -- 删除后权限点回退代码静态表
```

后端对以上对象缺失均有降级：权限点回退静态表、话务报表回退 cdr 实时聚合并给 warning、导出中心接口返回明确错误。

## 6. 本批次执行记录

| 日期 | 环境 | 结果 |
|---|---|---|
| 2026-12-17 | `freeswitch` @ `192.168.100.130:53306` | 20–23 号全部执行成功：5 张表存在，`pbx_role_permission` 共 73 行（admin 1 / operator 56 / viewer 16） |
| 2026-12-17 | `freeswitch` @ `192.168.100.130:53306` | 补充执行 **16 号**（`ALTER TABLE pbx_queue ADD COLUMN max_call_sec`）：重启后队列/ACD 同步不再报 `Unknown column 'max_call_sec'`，`GET /api/v1/queues` 返回 `maxCallSec` 字段 |
| 2026-12-17 | `freeswitch` @ `192.168.100.130:53306` | 补充执行 **14 号**（`ALTER TABLE pbx_agent ADD COLUMN bound_username` + `idx_bound_username`）：执行前 `GET /api/v1/agents` 报 `Unknown column 'bound_username'`，执行后返回 200；`pbx_agent` 3 条存量记录 `bound_username=''`（未绑定，按设计仅 admin 可连坐席 WS），列注释与索引已生成 |
| 2026-12-17 | `freeswitch` @ `192.168.100.130:53306` | 执行 **08 号**（cdr 分区滚动）：部署 `cdr_roll_partitions`，`CALL cdr_roll_partitions(31)` 后分区上界到 `2027-01-17`（共 39 个日分区）。执行前上界只到 `p20261114`，写入今日话单必报 `Table has no partition for value`；执行后插入今日测试话单成功并已删除 |
| 2026-12-17 | `freeswitch` @ `192.168.100.130:53306` | 执行 **17 号**（审计分区）：先备份 `pbx_audit_log_bak_20261217`（129 行），再改主键为 `(id, at)` + `RANGE COLUMNS(at)` 月分区，129 行全部落入 `p202612`（`TABLE_ROWS` 统计值 13 为估算，实测一致）；部署 `audit_roll_partitions` 与 `audit_drop_old_partitions`，`CALL audit_roll_partitions(12)` 后分区到 `p202712`（上界 2028-01-01）。`audit_drop_old_partitions` 仅部署未调用 |
| 2026-12-17 | `freeswitch` @ `192.168.100.130:53306` | 分区滚动自动化：`SET GLOBAL event_scheduler=ON`，创建 `ev_cdr_roll_partition`（每日 01:00 `cdr_roll_partitions(7)`）与 `ev_audit_roll_partition`（每日 01:10 `audit_roll_partitions(3)`），均为 ENABLED。**注意 `event_scheduler` 不持久**，MySQL 重启后需在 `my.cnf/my.ini` 写 `event_scheduler=ON` 或改由 OS 定时任务调用 |
| 2026-12-17 | `freeswitch` @ `192.168.100.130:53306` | 执行 **15 号**（溢出规则唯一键）：盘点 `GROUP BY queue_no, overflow_type, priority HAVING COUNT(*)>1` 返回空（表内仅 1 条规则），随后成功创建 `uk_queue_type_priority(queue_no, overflow_type, priority)`（Non_unique=0，三列均参与） |
| 2026-12-17 | `freeswitch` @ `192.168.100.130:53306` | 部署 **18 号**（cdr 归档清理）：建 `cdr_archive`（同结构、已 REMOVE PARTITIONING）、部署 `cdr_archive_old_partitions(retention_days, keep_archive)`；**未启用**定时事件、未调用清理过程（保留期与归档策略待业务确认）。巡检：`oldest_partition_date=2019-12-31`（最早分区为 `p_init`，`VALUES LESS THAN (2020-01-01)` 的兜底桶）、`archive_rows=0`、`partition_count=39` |
| 2026-12-17 | `freeswitch` @ `192.168.100.130:53306` | 启用 18 号自动清理（业务确认保留 **365 天**）：过程游标加 `PARTITION_NAME REGEXP '^p[0-9]{8}$'`，`p_init` 兜底桶永不归档/删除；重新部署后 `CALL cdr_archive_old_partitions(365,1)` 空跑返回 `archived_partitions=0`，分区数仍 39、`p_init` 仍在；创建事件 `ev_cdr_archive_old`（每日 02:30 `CALL cdr_archive_old_partitions(365,1)`，ENABLED） |
| 2026-12-17 | `192.168.100.130`（MySQL 5.7.38，`/usr/local/mysql`） | 核实 `event_scheduler` 持久化：`/usr/local/mysql/my.cnf` 的 `[mysqld]` 段已有 `event_scheduler=ON`，`mysqld --defaults-file=/usr/local/mysql/my.cnf --verbose --help` 解析结果为 `event-scheduler ON`，重启后可保持；运行期 `@@event_scheduler=ON` 一致 |
| 2026-12-17 | `freeswitch` @ `192.168.100.130:53306` | 审计备份表处理：全字段比对 `pbx_audit_log` 与 `pbx_audit_log_bak_20261217` 差异 0 行（129/129）；改造后应用写入正常（登录审计 `id=130 at=2026-12-17 01:16:34` 落入 `p202612`）；确认后 `DROP TABLE pbx_audit_log_bak_20261217`，现表 130 行 |

> 16 号迁移本不在原清单内，是重启后端时被运行期 SQL 暴露的缺失项（代码 Select 已包含该列）。执行后日志 `stat backfill done days=30 failed=0`、`acd dispatcher started` 正常，`/api/v1/exports` 与 `/api/v1/acd/overview` 均返回 200。

> 后续批次：**15 号（溢出规则唯一键）与 18 号（cdr 归档）已于 2026-12-17 执行/部署**；19 号（数据一致性巡检）已跑只读部分、零命中。仍待决策的是运营策略而非脚本：18 号的清理事件（保留天数、是否先归档）需业务确认后再启用；`p_init` 分区（`< 2020-01-01` 兜底桶）在有历史数据时会被清理过程视为过期分区处理。
