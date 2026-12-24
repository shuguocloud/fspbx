package repo

import (
	"context"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// voicemailMsgColumns 只取本接口需要的列：表由 mod_voicemail 维护，列可能增删，
// 避免 SELECT * 在 FS 升级后因结构变化直接失败。
const voicemailMsgColumns = "uuid, username, domain, cid_name, cid_number, in_folder, file_path, " +
	"message_len, created_epoch, read_epoch"

// VoicemailMsgRepo 只读访问 FreeSWITCH 核心库的 voicemail_msgs 表（FSPBX-NEW-15）。
// 该表不是本项目建的，**不做任何写入与结构变更**；调用方需容忍表不存在的情况。
type VoicemailMsgRepo struct {
	conn sqlx.SqlConn
}

func NewVoicemailMsgRepo(conn sqlx.SqlConn) *VoicemailMsgRepo {
	return &VoicemailMsgRepo{conn: conn}
}

// ListByMailbox 取某个信箱的留言元数据，按留言时间倒序。
// domain 非空时按域过滤（多域同名信箱必须传），留空则只按信箱号过滤。
func (r *VoicemailMsgRepo) ListByMailbox(ctx context.Context, mailbox, domain string, limit int) ([]model.FsVoicemailMsg, error) {
	sql := "SELECT " + voicemailMsgColumns + " FROM voicemail_msgs WHERE username = ?"
	args := []any{mailbox}
	if domain != "" {
		sql += " AND domain = ?"
		args = append(args, domain)
	}
	sql += " ORDER BY created_epoch DESC LIMIT ?"
	args = append(args, limit)

	var rows []model.FsVoicemailMsg
	if err := r.conn.QueryRowsCtx(ctx, &rows, sql, args...); err != nil {
		return nil, err
	}

	return rows, nil
}
