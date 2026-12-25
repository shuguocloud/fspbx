package extension

import (
	"context"
	"strings"
	"time"

	"fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

const (
	// internationalTollToken 国际长途权限档位，取值与 service.extTollAllowTokens 一致。
	internationalTollToken = "international"
	// auditWriteTimeout 专项审计落库超时，与审计中间件保持一致（失败不影响业务）。
	auditWriteTimeout = 3 * time.Second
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
	row, err := l.svcCtx.ExtensionService.Get(l.ctx, req.Account, scopeOfDomain(req.Domain))
	if err != nil {
		return nil, err
	}

	return &types.ExtensionResp{Extension: row}, nil
}

// scopeOfDomain 把可选的定位域参数归一化：nil → 空串（不限域，要求唯一）。
func scopeOfDomain(domain *string) string {
	if domain == nil {
		return ""
	}

	return strings.TrimSpace(*domain)
}

func (l *ExtensionLogic) Create(req types.CreateExtensionReq) (*types.ExtensionResp, error) {
	row, err := l.svcCtx.ExtensionService.Create(l.ctx, req.Account, req.Domain, req.Password, req.Status,
		service.ExtensionPolicyInput{
			TollAllow: req.TollAllow,
			LimitMax:  req.LimitMax,
			CallGroup: req.CallGroup,
		})
	if err != nil {
		return nil, err
	}

	// FSPBX-NEW-07 遗留：新建分机即带国际长途权限，属需要单独留痕的高危配置变更。
	if hasInternationalToll(row.TollAllow) {
		l.writeTollAllowAudit("extension.grant_international", "POST", "/api/v1/extensions", row, "", row.TollAllow)
	}

	return &types.ExtensionResp{Extension: row}, nil
}

func (l *ExtensionLogic) Update(req types.UpdateExtensionReq) (*types.ExtensionResp, error) {
	scope := scopeOfDomain(req.Domain)
	// 先取旧值，仅用于国际长途权限变更留痕（FSPBX-NEW-07 遗留）：
	// 审计中间件不记录请求体，事后无法从 pbx_audit_log 看出「这次更新有没有开出国际长途」，
	// 只能靠前后值比对。取不到旧值不阻断更新——审计是附加能力，更新仍按原逻辑执行。
	before, beforeErr := l.svcCtx.ExtensionService.Get(l.ctx, req.Account, scope)

	row, err := l.svcCtx.ExtensionService.Update(l.ctx, service.ExtensionUpdateInput{
		Account:  req.Account,
		Scope:    scope,
		Password: req.Password,
		Status:   req.Status,
		Policy: service.ExtensionPolicyInput{
			TollAllow: req.TollAllow,
			LimitMax:  req.LimitMax,
			CallGroup: req.CallGroup,
		},
		NewDomain: req.NewDomain,
	})
	if err != nil {
		return nil, err
	}
	if beforeErr == nil {
		l.auditTollAllowChange(before, row)
	}

	return &types.ExtensionResp{Extension: row}, nil
}

// hasInternationalToll 判断 toll_allow 串是否包含国际长途档位。
// 大小写与空白按 service.validateTollAllow 的归一化口径处理，避免 "International" 漏判。
func hasInternationalToll(tollAllow string) bool {
	for _, token := range strings.Split(tollAllow, ",") {
		if strings.EqualFold(strings.TrimSpace(token), internationalTollToken) {
			return true
		}
	}

	return false
}

// auditTollAllowChange 在国际长途权限「授予/回收」时写一条专项审计。
//
// 为什么需要专项记录：审计中间件只记方法、路径与查询串，**不记请求体**（可能含密码），
// 因此从 pbx_audit_log 里看不出「谁在什么时候给哪个分机开了国际长途」。
// 这里只在实际发生变化时记录，避免每次改密码都刷一条噪声。
func (l *ExtensionLogic) auditTollAllowChange(before, after *model.SipAccount) {
	if before == nil || after == nil {
		return
	}
	oldGrant, newGrant := hasInternationalToll(before.TollAllow), hasInternationalToll(after.TollAllow)
	if oldGrant == newGrant {
		return
	}

	action := "extension.grant_international"
	if !newGrant {
		action = "extension.revoke_international"
	}
	l.writeTollAllowAudit(action, "PUT", "/api/v1/extensions/"+after.Account, after, before.TollAllow, after.TollAllow)
}

// writeTollAllowAudit 落一条国际长途权限变更审计。
// 落库失败只写日志，不影响已经成功的分机变更（与审计中间件的容错口径一致）。
func (l *ExtensionLogic) writeTollAllowAudit(action, method, path string, row *model.SipAccount,
	oldToll, newToll string) {
	if l.svcCtx.AuditRepo == nil || row == nil {
		return
	}

	username, role := "", ""
	if claims, ok := auth.ClaimsFromContext(l.ctx); ok && claims != nil {
		username, role = claims.Sub, claims.Role
	}

	// 多域下同一账号可能有多行，目标里带上域才能唯一指向被改的那一条
	target := row.Account
	if row.Domain != "" {
		target = row.Account + "@" + row.Domain
	}
	if oldToll == "" {
		oldToll = "(none)"
	}

	entry := &model.PbxAuditLog{
		Username: username,
		Role:     role,
		Method:   method,
		Path:     path,
		Action:   action,
		Target:   target,
		Status:   200,
		Code:     200,
		Detail:   "toll_allow: " + oldToll + " -> " + newToll,
	}

	ctx, cancel := context.WithTimeout(context.Background(), auditWriteTimeout)
	defer cancel()
	if _, err := l.svcCtx.AuditRepo.Insert(ctx, entry); err != nil {
		l.Errorf("write %s audit failed target=%s err=%s", action, target, err.Error())
	}

	// 授予国际长途是可被滥用的高危动作：除落审计表外再打一条带固定前缀的日志，
	// 便于日志平台按 [security] 关键字配实时告警（审计表只能事后查）。
	if action == "extension.grant_international" {
		l.Infof("[security] 分机 %s 的国际长途权限已开启 operator=%s detail=%s", target, username, entry.Detail)
	}
}

func (l *ExtensionLogic) Delete(req types.DeleteExtensionReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.ExtensionService.Delete(l.ctx, req.Account, scopeOfDomain(req.Domain)); err != nil {
		return nil, err
	}

	return &types.DeleteResp{Affected: 1}, nil
}

// Registration 查询分机当前注册态（依赖 ESL）。
func (l *ExtensionLogic) Registration(req types.GetExtensionRegistrationReq) (*types.ExtensionRegistrationResp, error) {
	if _, err := l.svcCtx.ExtensionService.Get(l.ctx, req.Account, scopeOfDomain(req.Domain)); err != nil {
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
