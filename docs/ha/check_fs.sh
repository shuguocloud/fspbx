#!/bin/sh
# FreeSWITCH 健康检查（keepalived vrrp_script 调用，M3.3 / 验收 V29）。
#
# 为什么不用端口探测：sofia 假活（SIP 端口仍监听、但 sofia 不处理信令）时端口是开的，
# 只探端口会把故障机一直当健康，VIP 永不漂移。
# 判据：fs_cli 能在超时内执行 status 并返回含 "FreeSWITCH" 的输出。
#
# 环境变量：
#   FS_CLI         fs_cli 路径，默认 /usr/local/freeswitch/bin/fs_cli
#   FS_CLI_PASS    ESL 口令，必须与 event_socket.conf.xml 的 password 一致；
#                  默认值仅供样例，生产必须改成与 FS 一致的强口令
#   CHECK_TIMEOUT  单次探测超时（秒），默认 3
#
# 退出码：0=健康，1=不健康（keepalived 据此降权/漂移 VIP）。

set -u

FS_CLI="${FS_CLI:-/usr/local/freeswitch/bin/fs_cli}"
FS_CLI_PASS="${FS_CLI_PASS:-ClueCon}"
CHECK_TIMEOUT="${CHECK_TIMEOUT:-3}"

if [ ! -x "$FS_CLI" ]; then
    echo "UNHEALTHY fs_cli-not-found path=$FS_CLI"
    exit 1
fi

out=$(timeout "$CHECK_TIMEOUT" "$FS_CLI" -p "$FS_CLI_PASS" -x "status" 2>&1)
rc=$?

if [ "$rc" -ne 0 ]; then
    echo "UNHEALTHY fs_cli-exit=$rc detail=$out"
    exit 1
fi

case "$out" in
    *FreeSWITCH*)
        echo "HEALTHY"
        exit 0
        ;;
    *)
        echo "UNHEALTHY unexpected-status=$out"
        exit 1
        ;;
esac
