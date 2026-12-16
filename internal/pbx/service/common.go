package service

import (
	"context"
	"strings"

	"fspbx/internal/esl"
	"fspbx/pkg/xerr"

	"github.com/shuguocloud/go-zero/core/logx"
)

// ReloadStorer 存储 reloadxml 脏标记，供 ESL 重连时补偿。
// ReloadXmlIfDirty 在 ESL 离线时把 CRUD 写入的 action:target 存到这里，
// 重连回调遍历并逐个补偿。未注入时走空实现（降级为原行为：只打日志）。
type ReloadStorer interface {
	// MarkDirty 记录一条需要 reloadxml 的动作。
	MarkDirty(ctx context.Context, marker string)
	// FlushAndReload 取出所有脏标记、调用一次 reloadxml，然后清空。
	// eslClient 已确保在线（由 SetOnConnect 回调触发）。
	FlushAndReload(ctx context.Context, eslClient *esl.Client)
}

// reloadStorer 包级注入点，svcCtx 初始化时 SetReloadStorer 注册。
var reloadStorer ReloadStorer

// SetReloadStorer 注入 ReloadStorer；传 nil 则清空（测试用）。
func SetReloadStorer(s ReloadStorer) {
	reloadStorer = s
}

const (
	// DefaultPageSize 默认每页条数。
	DefaultPageSize = 20
	// MaxPageSize 单页上限，避免一次性拉取过多数据。
	MaxPageSize = 500
	// MaxPage 页码上限：offset=(page-1)*pageSize，页码无上限时 offset 可达亿级，
	// 单请求即可让 DB 做深度扫描（审计 024）。
	MaxPage int64 = 1000
)

// ReloadXmlIfDirty 当 ESL 在线时执行 reloadxml，离线或禁用时把脏标记存入 ReloadStorer，
// 等 ESL 重连后 SetOnConnect 回调会补偿。
// 故意不返回错误：CRUD 语义只关心 DB 事务，FS 同步由 reloadxml 补偿链路保证。
func ReloadXmlIfDirty(ctx context.Context, eslClient *esl.Client, action, target string) {
	if eslClient == nil {
		return
	}
	out, err := eslClient.ReloadXmlIfConnected(ctx)
	if err != nil {
		if err == esl.ErrNotConnected || err == esl.ErrDisabled {
			// 存脏标记，等重连补偿。storer 未注入时只打日志（降级）。
			marker := action + ":" + target
			if reloadStorer != nil {
				reloadStorer.MarkDirty(ctx, marker)
				logx.WithContext(ctx).Infof("[xmlcurl] defer reloadxml to reconnect. action=%s target=%s (stored)", action, target)
			} else {
				logx.WithContext(ctx).Infof("[xmlcurl] skip reloadxml (esl offline, no storer). action=%s target=%s", action, target)
			}
			return
		}
		logx.WithContext(ctx).Errorf("[xmlcurl] reloadxml failed. action=%s target=%s err=%v", action, target, err)
		return
	}
	logx.WithContext(ctx).Infof("[xmlcurl] reloadxml ok: action=%s target=%s reply=%s", action, target, out)
}

// NormalizePage 归一化分页参数，返回 offset 与 limit。
func NormalizePage(page, pageSize int64) (int64, int64) {
	page, pageSize = EchoPage(page, pageSize)

	return (page - 1) * pageSize, pageSize
}

// EchoPage 返回归一化后的 page 与 pageSize，用于回显。
func EchoPage(page, pageSize int64) (int64, int64) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = DefaultPageSize
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}
	if page > MaxPage {
		page = MaxPage
	}

	return page, pageSize
}

// ErrParam 参数错误。
func ErrParam(where, detail string) error {
	return xerr.New(where, xerr.REUQES_PARAM_ERROR, xerr.MapErrMsg(xerr.REUQES_PARAM_ERROR), detail)
}

// ErrNotFound 记录不存在。
func ErrNotFound(where, detail string) error {
	return xerr.New(where, xerr.REUQES_PARAM_ERROR, "记录不存在", detail)
}

// ErrConflict 唯一约束冲突。
func ErrConflict(where, detail string) error {
	return xerr.New(where, xerr.REUQES_PARAM_ERROR, "记录已存在", detail)
}

// ErrConflictIfDuplicate 把并发新增时命中唯一键（1062）的错误映射为「记录已存在」。
// 「先 Find 再 Insert」在并发下仍可能撞唯一键，若不识别会透传原始 SQL 错误变成 500（审计 019）。
// 非唯一键错误原样返回，由上层按普通错误处理。
func ErrConflictIfDuplicate(err error, where, detail string) error {
	if err != nil && xerr.IsDuplicateKey(err) {
		return ErrConflict(where, detail)
	}

	return err
}

// Trimmed 去除首尾空白。
func Trimmed(s string) string {
	return strings.TrimSpace(s)
}
