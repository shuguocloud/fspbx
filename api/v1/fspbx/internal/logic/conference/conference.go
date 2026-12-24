package conference

import (
	"context"
	"strings"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// ConferenceLogic 会议管理逻辑（C4）。
type ConferenceLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewConferenceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ConferenceLogic {
	return &ConferenceLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *ConferenceLogic) List(req types.ListConferencesReq) (*types.ConferenceListResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("ConferenceLogic.List", "enabled 必须为 0 或 1")
	}
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.ConferenceService.List(l.ctx, repo.ConferenceQuery{
		Name:    strings.TrimSpace(req.Name),
		Number:  strings.TrimSpace(req.Number),
		Enabled: enabled,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		l.Errorf("list conferences err=%s", err.Error())
		return nil, err
	}

	list := make([]types.ConferenceVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToConferenceVo(&rows[i]))
	}
	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	return &types.ConferenceListResp{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *ConferenceLogic) Get(req types.GetConferenceReq) (*types.ConferenceResp, error) {
	row, err := l.svcCtx.ConferenceService.Get(l.ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &types.ConferenceResp{Conference: types.ToConferenceVo(row)}, nil
}

func (l *ConferenceLogic) Create(req types.CreateConferenceReq) (*types.ConferenceResp, error) {
	c := &model.PbxConference{
		Name:          req.Name,
		Number:        req.Number,
		Domain:        req.Domain,
		Pin:           req.Pin,
		ModeratorPin:  req.ModeratorPin,
		MaxMembers:    req.MaxMembers,
		RecordEnabled: req.RecordEnabled,
		Enabled:       req.Enabled,
		Remark:        req.Remark,
	}
	created, err := l.svcCtx.ConferenceService.Create(l.ctx, c)
	if err != nil {
		return nil, err
	}
	return &types.ConferenceResp{Conference: types.ToConferenceVo(created)}, nil
}

func (l *ConferenceLogic) Update(req types.UpdateConferenceReq) (*types.ConferenceResp, error) {
	c := &model.PbxConference{
		Id:            req.Id,
		Name:          req.Name,
		Number:        req.Number,
		Domain:        req.Domain,
		Pin:           req.Pin,
		ModeratorPin:  req.ModeratorPin,
		MaxMembers:    req.MaxMembers,
		RecordEnabled: req.RecordEnabled,
		Enabled:       req.Enabled,
		Remark:        req.Remark,
	}
	updated, err := l.svcCtx.ConferenceService.Update(l.ctx, c)
	if err != nil {
		return nil, err
	}
	return &types.ConferenceResp{Conference: types.ToConferenceVo(updated)}, nil
}

// Recordings 会议录音列表（C11）。
// 录音文件由 FreeSWITCH 按会议开关写入 recordings 目录，控制面不落库、只按前缀扫描，
// 所以「会议已删除」的历史录音仍可用同名文件检索到，这是有意的（录音是审计资料）。
func (l *ConferenceLogic) Recordings(req types.ConferenceRecordingsReq) (*types.ConferenceRecordingsResp, error) {
	conf, err := l.svcCtx.ConferenceService.Get(l.ctx, req.Id)
	if err != nil {
		return nil, err
	}

	prefix := model.ConferenceRecordingNamePrefix(conf.Number)
	limit := req.Limit
	if limit <= 0 {
		limit = 200
	}

	resp := &types.ConferenceRecordingsResp{
		ConferenceId:  conf.Id,
		Number:        conf.Number,
		Name:          conf.Name,
		RecordEnabled: conf.RecordEnabled == 1,
		Prefix:        prefix,
	}
	if l.svcCtx.RecordingService == nil || !l.svcCtx.RecordingService.Enabled() {
		// 录音目录未配置时返回空列表而不是报错：会议管理本身仍然可用
		resp.List = []service.RecordingFile{}
		return resp, nil
	}
	resp.Dir = l.svcCtx.RecordingService.Dir()

	files, err := l.svcCtx.RecordingService.ListByPrefix(l.ctx, prefix, limit)
	if err != nil {
		l.Errorf("list conference recordings err=%v conferenceId=%d", err, req.Id)
		return nil, err
	}
	if files == nil {
		files = []service.RecordingFile{}
	}
	resp.List = files

	return resp, nil
}

func (l *ConferenceLogic) Delete(req types.DeleteConferenceReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.ConferenceService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}
	return &types.DeleteResp{Affected: 1}, nil
}
