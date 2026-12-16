package fs

import (
	"context"
	"errors"
	"regexp"
	"strings"

	authlogic "fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/esl"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// sofiaProfilePattern sofia profile 名允许的字符，避免拼接命令时注入。
var sofiaProfilePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// readOnlyCommandPrefixes 允许非 admin 直接下发的只读 ESL 命令前缀（审计 017）。
// 其余命令（如 fsctl shutdown、uuid_kill、reloadacl）一律要求 admin，避免 operator 误操作打挂服务。
var readOnlyCommandPrefixes = []string{
	"show ",
	"status",
	"sofia status",
	"sofia_contact ",
	"uuid_dump ",
	"reloadxml",
}

// isReadOnlyCommand 判断命令是否命中只读白名单。
func isReadOnlyCommand(command string) bool {
	lower := strings.ToLower(strings.TrimSpace(command))
	for _, prefix := range readOnlyCommandPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}

	return false
}

// FsLogic FreeSWITCH 运维逻辑，封装 ESL 命令。
type FsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewFsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FsLogic {
	return &FsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *FsLogic) Status(_ types.FsStatusReq) (*types.FsStatusResp, error) {
	return &types.FsStatusResp{Status: l.svcCtx.Esl.Status()}, nil
}

func (l *FsLogic) Api(req types.FsApiReq) (*types.FsApiResp, error) {
	command := strings.TrimSpace(req.Command)
	if command == "" {
		return nil, service.ErrParam("FsLogic.Api", "command 不能为空")
	}
	if err := l.checkCommand(command, "FsLogic.Api"); err != nil {
		return nil, err
	}

	l.audit(command)

	output, err := l.svcCtx.Esl.Api(l.ctx, command)
	if err != nil {
		l.Errorf("fs api err=%s", err.Error())
		return nil, mapEslErr(err)
	}

	return &types.FsApiResp{Output: output}, nil
}

func (l *FsLogic) Bgapi(req types.FsApiReq) (*types.FsBgapiResp, error) {
	command := strings.TrimSpace(req.Command)
	if command == "" {
		return nil, service.ErrParam("FsLogic.Bgapi", "command 不能为空")
	}
	if err := l.checkCommand(command, "FsLogic.Bgapi"); err != nil {
		return nil, err
	}

	l.audit(command)

	reply, err := l.svcCtx.Esl.Bgapi(l.ctx, command)
	if err != nil {
		l.Errorf("fs bgapi err=%s", err.Error())
		return nil, mapEslErr(err)
	}

	return &types.FsBgapiResp{Reply: reply}, nil
}

// checkCommand 命令白名单校验：只读命令放行，其余仅 admin 可执行。
func (l *FsLogic) checkCommand(command, where string) error {
	if isReadOnlyCommand(command) {
		return nil
	}
	if claims, ok := authlogic.ClaimsFromContext(l.ctx); ok && claims != nil &&
		strings.EqualFold(strings.TrimSpace(claims.Role), "admin") {
		return nil
	}

	return service.ErrParam(where, "该命令需要管理员权限：非只读命令（show/status/sofia status/reloadxml 等为只读）")
}

// audit 记录下发命令原文与操作人，便于事后追溯破坏性操作。
func (l *FsLogic) audit(command string) {
	user, role := "", ""
	if claims, ok := authlogic.ClaimsFromContext(l.ctx); ok && claims != nil {
		user, role = claims.Sub, claims.Role
	}
	l.Infof("[fs-api] user=%s role=%s command=%q", user, role, command)
}

func (l *FsLogic) Events(req types.FsEventsReq) (*types.FsEventsResp, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}

	return &types.FsEventsResp{Events: l.svcCtx.Esl.RecentEvents(int(limit))}, nil
}

func (l *FsLogic) ReloadXml(_ types.FsReloadXmlReq) (*types.FsReloadXmlResp, error) {
	output, err := l.svcCtx.Esl.Api(l.ctx, "reloadxml")
	if err != nil {
		l.Errorf("fs reloadxml err=%s", err.Error())
		return nil, mapEslErr(err)
	}

	return &types.FsReloadXmlResp{Output: output}, nil
}

// Registrations 返回当前分机注册列表（show registrations 原始文本）。
func (l *FsLogic) Registrations(_ types.FsRegistrationsReq) (*types.FsOutputResp, error) {
	return l.apiText("show registrations")
}

// Channels 返回当前通话列表（show channels 原始文本）。
func (l *FsLogic) Channels(_ types.FsChannelsReq) (*types.FsOutputResp, error) {
	return l.apiText("show channels")
}

// SofiaProfiles 返回 sofia profile 与网关状态（sofia status 原始文本）。
func (l *FsLogic) SofiaProfiles(_ types.FsSofiaProfilesReq) (*types.FsOutputResp, error) {
	return l.apiText("sofia status")
}

// Gateways 返回 sofia 网关状态；指定 profile 时只查询该 profile。
func (l *FsLogic) Gateways(req types.FsGatewaysReq) (*types.FsOutputResp, error) {
	profile := strings.TrimSpace(req.Profile)
	if profile == "" {
		return l.apiText("sofia status")
	}
	if !sofiaProfilePattern.MatchString(profile) {
		return nil, service.ErrParam("FsLogic.Gateways", "profile 仅允许字母、数字、下划线和中划线，长度 1~64")
	}

	return l.apiText("sofia status profile " + profile)
}

// apiText 执行只读 ESL api 命令并返回原始文本。
func (l *FsLogic) apiText(command string) (*types.FsOutputResp, error) {
	output, err := l.svcCtx.Esl.Api(l.ctx, command)
	if err != nil {
		l.Errorf("fs api %q err=%s", command, err.Error())
		return nil, mapEslErr(err)
	}

	return &types.FsOutputResp{Output: output}, nil
}

// mapEslErr 把 ESL 连接类错误转换为业务可读错误。
func mapEslErr(err error) error {
	switch {
	case errors.Is(err, esl.ErrDisabled):
		return service.ErrParam("FsLogic", "ESL 未启用，请检查配置 ESL.Enabled")
	case errors.Is(err, esl.ErrNotConnected):
		return service.ErrParam("FsLogic", "ESL 未连接，请检查 FreeSWITCH 与 ESL 配置")
	case errors.Is(err, esl.ErrTimeout):
		return service.ErrParam("FsLogic", "ESL 命令超时")
	default:
		return err
	}
}
