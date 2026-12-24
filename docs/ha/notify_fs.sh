#!/bin/sh
# keepalived 状态变更通知（M3.3 演练计时用）。
#
# 用法：notify_fs.sh master|backup|fault
# 每次状态变化记一行带毫秒的时间戳；切换演练时与
# GET /api/v1/ha/status、终端重新 REGISTER 的时间对齐，即可算出实际 RTO。
#
# 注意：date 的 %3N（毫秒）是 GNU coreutils 扩展，CentOS/Debian 默认都支持。

set -u

state="${1:-unknown}"
ts=$(date '+%Y-%m-%d %H:%M:%S.%3N')

echo "$ts $state $(hostname)" >> /var/log/keepalived-fs.log
logger -t keepalived-fs "state=$state"
