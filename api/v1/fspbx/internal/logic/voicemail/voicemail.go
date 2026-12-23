package voicemail

import (
	"context"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/logx"
)

// VoicemailLogic 语音信箱逻辑。
type VoicemailLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewVoicemailLogic(ctx context.Context, svcCtx *svc.ServiceContext) *VoicemailLogic {
	return &VoicemailLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *VoicemailLogic) List() (*types.VoicemailMailboxListResp, error) {
	rows, err := l.svcCtx.VoicemailMailboxService.List(l.ctx)
	if err != nil {
		l.Errorf("list voicemail mailboxes err=%s", err.Error())
		return nil, err
	}
	list := make([]types.VoicemailMailboxVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToVoicemailMailboxVo(&rows[i]))
	}
	return &types.VoicemailMailboxListResp{List: list}, nil
}

func (l *VoicemailLogic) Create(req types.CreateVoicemailMailboxReq) (*types.VoicemailMailboxResp, error) {
	m := &model.PbxVoicemailMailbox{
		Account:      req.Account,
		MailboxId:    req.MailboxId,
		Password:     req.Password,
		GreetingPath: req.GreetingPath,
		MaxMessages:  req.MaxMessages,
		Enabled:      req.Enabled,
	}
	created, err := l.svcCtx.VoicemailMailboxService.Create(l.ctx, m)
	if err != nil {
		return nil, err
	}
	return &types.VoicemailMailboxResp{Mailbox: types.ToVoicemailMailboxVo(created)}, nil
}

func (l *VoicemailLogic) Update(req types.UpdateVoicemailMailboxReq) (*types.VoicemailMailboxResp, error) {
	m := &model.PbxVoicemailMailbox{
		Id:           req.Id,
		MailboxId:    req.MailboxId,
		Password:     req.Password,
		GreetingPath: req.GreetingPath,
		MaxMessages:  req.MaxMessages,
		Enabled:      req.Enabled,
	}
	updated, err := l.svcCtx.VoicemailMailboxService.Update(l.ctx, m)
	if err != nil {
		return nil, err
	}
	return &types.VoicemailMailboxResp{Mailbox: types.ToVoicemailMailboxVo(updated)}, nil
}

func (l *VoicemailLogic) Delete(req types.DeleteVoicemailMailboxReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.VoicemailMailboxService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}
	return &types.DeleteResp{Affected: 1}, nil
}
