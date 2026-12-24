package extension

import (
	"context"
	"strings"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// ExtensionLogic 分机管理逻辑。
type ExtensionLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewExtensionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ExtensionLogic {
	return &ExtensionLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ExtensionLogic) List(req types.ListExtensionsReq) (*types.ListExtensionsResp, error) {
	status, err := common.ParseOptionalInt64(req.Status)
	if err != nil {
		return nil, service.ErrParam("ExtensionLogic.List", "status 必须为整数")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.ExtensionService.List(l.ctx, repo.ExtensionQuery{
		Account: strings.TrimSpace(req.Account),
		Status:  status,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		l.Errorf("list extensions err=%s", err.Error())
		return nil, err
	}

	return &types.ListExtensionsResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *ExtensionLogic) Get(req types.GetExtensionReq) (*types.ExtensionResp, error) {
	row, err := l.svcCtx.ExtensionService.Get(l.ctx, req.Account)
	if err != nil {
		return nil, err
	}

	return &types.ExtensionResp{Extension: row}, nil
}

func (l *ExtensionLogic) Create(req types.CreateExtensionReq) (*types.ExtensionResp, error) {
	row, err := l.svcCtx.ExtensionService.Create(l.ctx, req.Account, req.Password, req.Status,
		service.ExtensionPolicyInput{
			TollAllow: req.TollAllow,
			LimitMax:  req.LimitMax,
			CallGroup: req.CallGroup,
		})
	if err != nil {
		return nil, err
	}

	return &types.ExtensionResp{Extension: row}, nil
}

func (l *ExtensionLogic) Update(req types.UpdateExtensionReq) (*types.ExtensionResp, error) {
	row, err := l.svcCtx.ExtensionService.Update(l.ctx, req.Account, req.Password, req.Status,
		service.ExtensionPolicyInput{
			TollAllow: req.TollAllow,
			LimitMax:  req.LimitMax,
			CallGroup: req.CallGroup,
		})
	if err != nil {
		return nil, err
	}
	// M3.2：域单独落库（domain 列可能尚未创建，由服务层按开关拦截）
	if req.Domain != nil {
		if err := l.svcCtx.ExtensionService.SetDomain(l.ctx, req.Account, *req.Domain); err != nil {
			return nil, err
		}
	}

	return &types.ExtensionResp{Extension: row}, nil
}

func (l *ExtensionLogic) Delete(req types.DeleteExtensionReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.ExtensionService.Delete(l.ctx, req.Account); err != nil {
		return nil, err
	}

	return &types.DeleteResp{Affected: 1}, nil
}

// Registration 查询分机当前注册态（依赖 ESL）。
func (l *ExtensionLogic) Registration(req types.GetExtensionRegistrationReq) (*types.ExtensionRegistrationResp, error) {
	if _, err := l.svcCtx.ExtensionService.Get(l.ctx, req.Account); err != nil {
		return nil, err
	}

	item, err := l.svcCtx.GatewayService.Contact(l.ctx, req.Account)
	if err != nil {
		return nil, err
	}

	return &types.ExtensionRegistrationResp{
		Account:    item.Account,
		Status:     item.Status,
		Registered: item.Registered,
		Contact:    item.Contact,
		Hostpart:   item.Hostpart,
		Error:      item.Error,
	}, nil
}
