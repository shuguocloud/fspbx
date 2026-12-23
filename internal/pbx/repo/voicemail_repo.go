package repo

import (
	"context"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// VoicemailMailboxRepo 语音信箱仓储。
type VoicemailMailboxRepo struct {
	conn sqlx.SqlConn
}

func NewVoicemailMailboxRepo(conn sqlx.SqlConn) *VoicemailMailboxRepo {
	return &VoicemailMailboxRepo{conn: conn}
}

const voicemailColumns = "id, account, mailbox_id, password, greeting_path, max_messages, enabled, created_at, updated_at"

func (r *VoicemailMailboxRepo) Insert(ctx context.Context, m *model.PbxVoicemailMailbox) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_voicemail_mailbox (account, mailbox_id, password, greeting_path, max_messages, enabled)"+
			" VALUES (?, ?, ?, ?, ?, ?)",
		m.Account, m.MailboxId, m.Password, m.GreetingPath, m.MaxMessages, m.Enabled)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *VoicemailMailboxRepo) Update(ctx context.Context, m *model.PbxVoicemailMailbox) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_voicemail_mailbox SET account=?, mailbox_id=?, password=?, greeting_path=?, max_messages=?, enabled=? WHERE id=?",
		m.Account, m.MailboxId, m.Password, m.GreetingPath, m.MaxMessages, m.Enabled, m.Id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *VoicemailMailboxRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_voicemail_mailbox WHERE id=?", id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *VoicemailMailboxRepo) FindById(ctx context.Context, id uint64) (*model.PbxVoicemailMailbox, error) {
	var row model.PbxVoicemailMailbox
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+voicemailColumns+" FROM pbx_voicemail_mailbox WHERE id=? LIMIT 1", id)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *VoicemailMailboxRepo) FindByAccount(ctx context.Context, account string) (*model.PbxVoicemailMailbox, error) {
	var row model.PbxVoicemailMailbox
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+voicemailColumns+" FROM pbx_voicemail_mailbox WHERE account=? LIMIT 1", account)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ListAll 列出全部 mailbox（管理面用，不分页）。
func (r *VoicemailMailboxRepo) ListAll(ctx context.Context) ([]model.PbxVoicemailMailbox, error) {
	var rows []model.PbxVoicemailMailbox
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+voicemailColumns+" FROM pbx_voicemail_mailbox ORDER BY id ASC")
	if err != nil {
		return nil, err
	}
	return rows, nil
}
