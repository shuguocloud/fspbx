package acd

import "fmt"

// 坐席状态机（P1）。
//
// 状态迁移（→ 表示允许）：
//
//	离线(0) → 空闲(1)                 登录
//	空闲(1) → 通话中(2) / 小休(3) / 离线(0)
//	通话中(2) → 话后处理(4) / 空闲(1) / 离线(0)
//	话后处理(4) → 空闲(1) / 小休(3) / 离线(0)
//	小休(3) → 空闲(1) / 离线(0)
//
// 约束：小休必须填写原因；话后处理超时由引擎自动释放为空闲。
const (
	// StatusOffline 离线（未登录或 WS 断线）
	StatusOffline int64 = 0
	// StatusIdle 空闲，可参与撮合
	StatusIdle int64 = 1
	// StatusBusy 通话中
	StatusBusy int64 = 2
	// StatusPaused 小休，需填写原因，不参与撮合
	StatusPaused int64 = 3
	// StatusWrapUp 话后处理（ACW），超时自动回到空闲
	StatusWrapUp int64 = 4
)

// StatusInfo 状态元数据，供前端渲染与文档生成。
type StatusInfo struct {
	Code int64  `json:"code"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}

// TransitionRule 一条合法迁移边。
type TransitionRule struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

// ErrInvalidTransition 非法的坐席状态迁移。
var ErrInvalidTransition = fmt.Errorf("坐席状态迁移非法")

// statusCatalog 状态目录（顺序即前端展示顺序）。
var statusCatalog = []StatusInfo{
	{Code: StatusOffline, Name: "离线", Desc: "未登录或 WS 连接断开"},
	{Code: StatusIdle, Name: "空闲", Desc: "已签入，可参与队列撮合"},
	{Code: StatusBusy, Name: "通话中", Desc: "正在通话，不参与撮合"},
	{Code: StatusPaused, Name: "小休", Desc: "需填写原因，不参与撮合"},
	{Code: StatusWrapUp, Name: "话后处理", Desc: "通话结束后的整理时间，超时自动置空闲"},
}

// transitions 状态迁移矩阵。
var transitions = map[int64][]int64{
	StatusOffline: {StatusIdle},
	StatusIdle:    {StatusBusy, StatusPaused, StatusOffline},
	StatusBusy:    {StatusWrapUp, StatusIdle, StatusOffline},
	StatusPaused:  {StatusIdle, StatusOffline},
	StatusWrapUp:  {StatusIdle, StatusPaused, StatusOffline},
}

// StatusCatalog 返回状态目录副本。
func StatusCatalog() []StatusInfo {
	out := make([]StatusInfo, len(statusCatalog))
	copy(out, statusCatalog)

	return out
}

// StatusName 返回状态中文名，未知状态返回「未知」。
func StatusName(code int64) string {
	for _, item := range statusCatalog {
		if item.Code == code {
			return item.Name
		}
	}

	return "未知"
}

// TransitionRules 返回全部合法迁移边（按 from 升序）。
func TransitionRules() []TransitionRule {
	out := make([]TransitionRule, 0, len(statusCatalog)*2)
	for _, item := range statusCatalog {
		for _, to := range transitions[item.Code] {
			out = append(out, TransitionRule{From: item.Code, To: to})
		}
	}

	return out
}

// CanTransition 判断迁移是否合法（同状态视为合法，幂等）。
func CanTransition(from, to int64) bool {
	if from == to {
		return true
	}
	for _, candidate := range transitions[from] {
		if candidate == to {
			return true
		}
	}

	return false
}

// ValidateTransition 校验状态迁移，小休要求填写原因。
func ValidateTransition(from, to int64, reason string) error {
	if _, ok := transitions[from]; !ok && from != to {
		return fmt.Errorf("%w: 未知源状态 %d", ErrInvalidTransition, from)
	}
	if !CanTransition(from, to) {
		return fmt.Errorf("%w：%s → %s 不允许", ErrInvalidTransition, StatusName(from), StatusName(to))
	}
	if to == StatusPaused && reason == "" {
		return fmt.Errorf("%w：小休必须填写原因", ErrInvalidTransition)
	}

	return nil
}
