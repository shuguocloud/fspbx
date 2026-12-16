package ivr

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

// IvrLogic IVR 语音菜单逻辑。
type IvrLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewIvrLogic(ctx context.Context, svcCtx *svc.ServiceContext) *IvrLogic {
	return &IvrLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// List 分页查询菜单。
func (l *IvrLogic) List(req types.ListIvrMenusReq) (*types.ListIvrMenusResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("IvrLogic.List", "enabled 必须为 0 或 1")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.IvrService.List(l.ctx, repo.IvrMenuQuery{
		Keyword: strings.TrimSpace(req.Keyword),
		Enabled: enabled,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		l.Errorf("list ivr menus err=%s", err.Error())
		return nil, err
	}

	return &types.ListIvrMenusResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

// Get 查询菜单详情。
func (l *IvrLogic) Get(req types.GetIvrMenuReq) (*types.IvrMenuResp, error) {
	detail, err := l.svcCtx.IvrService.Get(l.ctx, req.MenuNo)
	if err != nil {
		return nil, err
	}

	return &types.IvrMenuResp{Menu: detail.Menu, Items: detail.Items}, nil
}

// Create 新增菜单。
func (l *IvrLogic) Create(req types.CreateIvrMenuReq) (*types.IvrMenuResp, error) {
	detail, err := l.svcCtx.IvrService.Create(l.ctx, &model.PbxIvrMenu{
		MenuNo:        req.MenuNo,
		Name:          req.Name,
		WelcomePrompt: req.WelcomePrompt,
		InvalidPrompt: req.InvalidPrompt,
		TimeoutMs:     req.TimeoutMs,
		MaxRetries:    req.MaxRetries,
		Enabled:       req.Enabled,
		Remark:        req.Remark,
	}, toIvrItems(req.Items))
	if err != nil {
		return nil, err
	}

	return &types.IvrMenuResp{Menu: detail.Menu, Items: detail.Items}, nil
}

// Update 更新菜单与按键。
func (l *IvrLogic) Update(req types.UpdateIvrMenuReq) (*types.IvrMenuResp, error) {
	detail, err := l.svcCtx.IvrService.Update(l.ctx, &model.PbxIvrMenu{
		MenuNo:        req.MenuNo,
		Name:          req.Name,
		WelcomePrompt: req.WelcomePrompt,
		InvalidPrompt: req.InvalidPrompt,
		TimeoutMs:     req.TimeoutMs,
		MaxRetries:    req.MaxRetries,
		Enabled:       req.Enabled,
		Remark:        req.Remark,
	}, toIvrItems(req.Items))
	if err != nil {
		return nil, err
	}

	return &types.IvrMenuResp{Menu: detail.Menu, Items: detail.Items}, nil
}

// Delete 删除菜单。
func (l *IvrLogic) Delete(req types.DeleteIvrMenuReq) error {
	return l.svcCtx.IvrService.Delete(l.ctx, req.MenuNo)
}

// SetEnabled 切换启停。
func (l *IvrLogic) SetEnabled(req types.SetIvrMenuEnabledReq) (*types.SetIvrMenuEnabledResp, error) {
	menu, err := l.svcCtx.IvrService.SetEnabled(l.ctx, req.MenuNo, req.Enabled)
	if err != nil {
		return nil, err
	}

	return &types.SetIvrMenuEnabledResp{Menu: menu}, nil
}

// Preview 生成 dialplan XML 片段。
func (l *IvrLogic) Preview(req types.PreviewIvrMenuReq) (*types.PreviewIvrMenuResp, error) {
	preview, err := l.svcCtx.IvrService.Preview(l.ctx, req.MenuNo)
	if err != nil {
		return nil, err
	}

	return &types.PreviewIvrMenuResp{Preview: preview}, nil
}

// ApplyToDialplan 把菜单写入 fs_xml_config（section=dialplan）并触发 reloadxml。
func (l *IvrLogic) ApplyToDialplan(req types.ApplyIvrMenuReq) (*types.ApplyIvrMenuResp, error) {
	cfg, err := l.svcCtx.IvrService.ApplyToDialplan(l.ctx, req.MenuNo, req.Context, req.CfgKey)
	if err != nil {
		l.Errorf("apply ivr dialplan menuNo=%s err=%s", req.MenuNo, err.Error())
		return nil, err
	}

	return &types.ApplyIvrMenuResp{Config: cfg}, nil
}

// toIvrItems 入参转模型。
func toIvrItems(items []types.IvrMenuItemInput) []model.PbxIvrMenuItem {
	out := make([]model.PbxIvrMenuItem, 0, len(items))
	for _, item := range items {
		out = append(out, model.PbxIvrMenuItem{
			Digit:      item.Digit,
			ActionType: item.ActionType,
			Target:     item.Target,
			Sort:       item.Sort,
		})
	}

	return out
}
