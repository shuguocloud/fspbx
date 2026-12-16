# P2-2 录音管理（录音列表 / 在线播放 / 下载）实现说明（2026-12-13）

> 版本：v1.25.0。P2 四项中的第二项；P2-3 IVR 语音菜单、P2-4 号码策略与系统设置按轮次继续。
> 前置：FreeSWITCH `record_session` 已把录音写入本机目录；本模块只读扫描，不建表、不改录音。

## 1. 目标与范围

- 录音列表：按文件修改时间范围、文件名关键字查询，分页展示文件名、大小、修改时间与关联话单 UUID；
- 在线播放：浏览器拉取音频二进制后播放，支持拖动进度条（HTTP Range）；
- 下载：以附件形式保存录音；
- 安全：路径穿越防护、扩展名白名单、目录配置校验、按角色收口下载权限。

不在本轮范围：录音删除/回收、录音转写与质检、多节点录音目录聚合、录音与话单的服务端外键关联（当前按文件名词 UUID 关联）。

## 2. 配置

`api/v1/fspbx/etc/fspbx-api.yaml`：

```yaml
Recording:
  Enabled: true        # 关闭时列表/下载返回明确错误
  Dir: ""              # 录音根目录（FreeSWITCH 输出目录），留空时提示未配置
  MaxList: 2000        # 单页最大返回条数（limit 上限），不影响 total 统计
```

`config.go` 对应 `Recording{Enabled, Dir, MaxList}`，默认 `Enabled=false`、`MaxList=2000`。
目录支持按日期分子目录（如 `2026/12/13/uuid.wav`），扫描为递归。

## 3. 数据与关联

录音不落库，元信息全部来自文件系统：

| 字段 | 来源 |
|---|---|
| `name` | 文件名 |
| `path` | 相对录音根目录的路径（统一斜杠），下载时原样回传 |
| `size` | 文件大小（字节） |
| `modTime` | 文件修改时间（Unix 秒） |
| `relatedUuid` | 文件名去扩展名，即 FreeSWITCH `record_session` 默认命名中的话单 UUID |
| `ext` | 小写扩展名（仅 `.wav` / `.mp3` / `.ogg`） |

## 4. 扫描、过滤与分页

`service.RecordingService.List`：

1. `rootDir` 校验：`Enabled=false` / `Dir` 为空 / 目录不存在均返回 10002 并带明确文案；
2. `filepath.WalkDir` 递归扫描，无权限子目录/文件直接跳过，不阻断整体扫描；
3. 仅保留扩展名白名单文件；
4. 过滤：`keyword` 对文件名与相对路径做忽略大小写包含匹配；`startTime`/`endTime` 按文件修改时间过滤（含边界，支持 RFC3339 / `YYYY-MM-DD HH:mm:ss` / `YYYY-MM-DD`）；
5. 排序：修改时间倒序，同一时间按路径升序，保证分页稳定；
6. 分页：`total` 为过滤后的真实条数（未被 `MaxList` 截断），`MaxList` 仅夹紧单页条数上限；
   扫描结果在进程内缓存 3 秒，翻页/连续筛选不重复全目录 `WalkDir`（审计 022）。

## 5. 下载与路径安全

- `GET /api/v1/recordings/download?path=<相对路径>`：`http.ServeContent` 输出，自动支持 `Range`（206 + `Content-Range`），前端可拖动进度条；
- `Content-Type`：`.mp3 → audio/mpeg`、`.ogg → audio/ogg`、其余 `audio/wav`；
- `Content-Disposition`：ASCII 兜底 + RFC 5987（`filename*=UTF-8''...`），兼容中文文件名；
- 路径校验 `resolveRecordingPath`：拒绝空路径、绝对路径、盘符与 `..` 穿越，最终必须落在 `Recording.Dir` 内；
- 仅允许白名单扩展名，目录与不存在的文件分别返回参数错误 / 记录不存在。

## 6. 接口与权限

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | `/api/v1/recordings` | 录音分页列表（`page` `pageSize` `startTime` `endTime` `keyword`），返回 `list/total/page/pageSize/dir` | viewer+ |
| GET | `/api/v1/recordings/download` | 录音二进制（支持 Range） | operator+ |

RBAC：`/api/v1/recordings/download` 虽为 GET，但按 operator+ 收口（录音含客户语音）。
权限点：operator/admin 下发 `recording.view` + `recording.download`；viewer 仅 `recording.view`（只能看列表，播放/下载按钮隐藏）。

## 7. 验证记录

```
gofmt -w ...                                     → 无输出
go build ./...                                   → 退出码 0
go vet ./internal/pbx/... ./api/v1/fspbx/...     → 无输出
go test ./internal/pbx/service/... ./internal/callctl ./internal/ws  → ok
```

单测覆盖：扩展名白名单、路径穿越（`../`、反斜杠、绝对路径、盘符）与合法路径解析、关键字/时间过滤、分页越界、排序稳定性、临时目录扫描（子目录 + 排除非白名单）、未启用/目录为空/目录不存在。

运行时冒烟（临时录音目录 `%TEMP%\fspbx-recordings-test`，2 个 wav + 1 个 txt，使用临时 yaml 指向该目录）：

| 请求 | 结果 |
|---|---|
| admin `GET /api/v1/recordings` | 200，`total=2`，只返回 wav，`path=2026/12/13/...`，`relatedUuid` 正确，`dir` 回显 |
| `keyword=000000000002` | 200，`total=1` |
| `startTime=2026-12-13 00:00:00&endTime=2026-12-13 23:59:59` | 200，`total=2` |
| 未来时间范围 | 200，`total=0` |
| `startTime > endTime` | 10002 |
| `path=../secret.wav` | 10002（拒绝穿越） |
| operator 下载 | 200，`audio/wav`，16044 字节 |
| `Range: bytes=0-99` | 206，`Content-Range: bytes 0-99/16044`，100 字节 |
| viewer 列表 / 下载 | 200 / 403 |

浏览器（admin 会话）：`/recording/list` 显示「录音管理」菜单、扫描目录提示与 2 条 wav（含关联话单 UUID、大小、修改时间）；点击「播放」弹出「录音播放」对话框，`<audio controls>` 的 `src` 为 blob URL；控制台无 error。

## 8. 未验证项与风险

- 未在真实 FreeSWITCH 录音目录上验证文件命名与目录结构；`relatedUuid` 依赖「文件名=话单 UUID」的默认命名，若启用自定义录音模板需同步调整；
- 未验证超大目录（十万级文件）扫描耗时；`MaxList` 截断可限制返回量，但 WalkDir 仍会遍历全部目录，必要时后续改为按日期目录增量扫描或建立索引；
- 浏览器播放依赖音频编码与 MIME，`.wav` 需为 PCM/常见编码；未验证 Safari 等浏览器对 `audio/wav` 的内联播放兼容性；
- 路径校验未跟随符号链接（`EvalSymlinks`），若录音目录内存在指向外部的软链，理论上可读出链接目标文件，部署时应保证目录内容可信；
- 下载接口为明文 HTTP，录音含客户语音，生产建议 HTTPS 并配合操作审计（当前审计中间件记录请求行，不记录响应体）。
