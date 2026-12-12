package acd

import (
	"context"
	"encoding/json"
	"time"
)

// AgentHistoryEntry 一次坐席状态迁移记录（Redis LIST，按时间倒序）。
type AgentHistoryEntry struct {
	At      int64  `json:"at"`
	From    int64  `json:"from"`
	To      int64  `json:"to"`
	Reason  string `json:"reason,omitempty"`
	Source  string `json:"source,omitempty"`
	QueueNo string `json:"queueNo,omitempty"`
}

// agentHistoryKey 状态变更历史 key：acd:agent:{no}:history。
func (e *Engine) agentHistoryKey(agentNo string) string {
	return e.cfg.Prefix + ":agent:" + agentNo + ":history"
}

// pickSource 取调用方传入的来源，缺省使用 def。
func pickSource(sources []string, def string) string {
	if len(sources) > 0 && sources[0] != "" {
		return sources[0]
	}

	return def
}

// recordHistory 记录一次状态迁移；from == to 或坐席为空时忽略。
// 历史写入失败不影响状态迁移本身，由调用方忽略返回错误。
func (e *Engine) recordHistory(ctx context.Context, agentNo string, from, to int64, reason, source, queueNo string) error {
	if agentNo == "" || from == to {
		return nil
	}

	data, err := json.Marshal(AgentHistoryEntry{
		At:      time.Now().UnixMilli(),
		From:    from,
		To:      to,
		Reason:  reason,
		Source:  source,
		QueueNo: queueNo,
	})
	if err != nil {
		return err
	}

	key := e.agentHistoryKey(agentNo)
	if _, err := e.rds.LpushCtx(ctx, key, data); err != nil {
		return err
	}
	if err := e.rds.LtrimCtx(ctx, key, 0, e.cfg.HistoryMaxEntries-1); err != nil {
		return err
	}

	return e.rds.ExpireCtx(ctx, key, int(e.cfg.HistoryTTLSeconds))
}

// ListAgentHistory 查询坐席状态变更历史（最新在前），limit 默认 50、上限 500。
func (e *Engine) ListAgentHistory(ctx context.Context, agentNo string, limit int64) ([]AgentHistoryEntry, error) {
	if err := e.available(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}

	rows, err := e.rds.LrangeCtx(ctx, e.agentHistoryKey(agentNo), 0, int(limit-1))
	if err != nil {
		return nil, err
	}

	list := make([]AgentHistoryEntry, 0, len(rows))
	for _, raw := range rows {
		var entry AgentHistoryEntry
		if err := json.Unmarshal([]byte(raw), &entry); err != nil {
			continue // 兼容历史脏数据，跳过而非整体失败
		}
		list = append(list, entry)
	}

	return list, nil
}

// DeleteAgentHistory 删除坐席历史（坐席删除时清理）。
func (e *Engine) DeleteAgentHistory(ctx context.Context, agentNo string) error {
	if err := e.available(); err != nil || agentNo == "" {
		return err
	}

	_, err := e.rds.DelCtx(ctx, e.agentHistoryKey(agentNo))

	return err
}
