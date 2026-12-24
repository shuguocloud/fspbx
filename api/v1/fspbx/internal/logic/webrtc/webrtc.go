package webrtc

import (
	"context"
	"time"

	authlogic "fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"

	"github.com/shuguocloud/go-zero/core/logx"
)

// WebRTCLogic 软电话接入参数（C9）。
type WebRTCLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewWebRTCLogic(ctx context.Context, svcCtx *svc.ServiceContext) *WebRTCLogic {
	return &WebRTCLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// Config 返回软电话注册参数。reqHost 用于推导 WSS 地址与注册域，identity 用于 TURN 临时凭据。
func (l *WebRTCLogic) Config(reqHost string) (*types.WebRTCConfigResp, error) {
	identity := ""
	if claims, ok := authlogic.ClaimsFromContext(l.ctx); ok {
		// TURN 用户名带登录身份，便于 coturn 侧审计「哪条中继属于谁」；
		// 不改变凭据强度（仍是密钥派生的临时凭据）。
		identity = claims.Sub
		if identity == "" {
			identity = claims.Name
		}
	}

	cfg, err := l.svcCtx.WebRTCService.Config(reqHost, identity, time.Now())
	if err != nil {
		l.Errorf("webrtc config err=%v host=%q", err, reqHost)
		return nil, err
	}

	return &types.WebRTCConfigResp{
		Enabled:                cfg.Enabled,
		WSSURL:                 cfg.WSSURL,
		SipDomain:              cfg.SipDomain,
		RegisterExpiresSeconds: cfg.RegisterExpiresSeconds,
		AudioCodecs:            cfg.AudioCodecs,
		ICEServers:             cfg.ICEServers,
		Hint:                   cfg.Hint,
	}, nil
}
