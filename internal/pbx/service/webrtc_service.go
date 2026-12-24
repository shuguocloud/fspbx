package service

import (
	"strconv"
	"strings"
	"time"

	"fspbx/internal/webrtc"
)

// defaultWSSPort 推导 WSS 地址的默认端口，与 FreeSWITCH internal.xml 的 wss-binding 保持一致。
const defaultWSSPort int64 = 7443

// WebRTC 接入参数的缺省值。
const (
	defaultWebRTCRegisterExpires int64 = 300
	defaultWebRTCAudioCodecs           = "opus,pcmu,pcma"
	webRTCExpiresLower           int64 = 60
	webRTCExpiresUpper           int64 = 3600
)

// WebRTCOptions WebRTC 接入配置。
// 单独定义而不直接引用 api 层 config 结构，避免 internal 反向依赖 API 包。
type WebRTCOptions struct {
	Enabled                bool
	WSSURL                 string
	WSSPort                int64
	SipDomain              string
	RegisterExpiresSeconds int64
	AudioCodecs            string
	STUNURLs               []string
	TURNURLs               []string
	TURNSecret             string
	TURNTTLSeconds         int64
}

// WebRTCConfig 下发给浏览器的接入参数（软电话注册所需的最小集合）。
type WebRTCConfig struct {
	Enabled                bool               `json:"enabled"`
	WSSURL                 string             `json:"wssUrl"`
	SipDomain              string             `json:"sipDomain"`
	RegisterExpiresSeconds int64              `json:"registerExpiresSeconds"`
	AudioCodecs            string             `json:"audioCodecs"`
	ICEServers             []webrtc.ICEServer `json:"iceServers"`
	// Hint 未启用或缺配置时的提示文案，前端直接展示，避免用户只看到「连不上」。
	Hint string `json:"hint,omitempty"`
}

// WebRTCService 软电话接入参数下发（C9）。
// 只负责「告诉浏览器怎么连」，不介入 SIP 信令与媒体：信令走浏览器 ↔ FreeSWITCH 的 WSS，
// 媒体走浏览器 ↔ FreeSWITCH 的 DTLS-SRTP，均不经过控制面。
type WebRTCService struct {
	opts WebRTCOptions
}

// NewWebRTCService 创建 WebRTCService。
func NewWebRTCService(opts WebRTCOptions) *WebRTCService {
	return &WebRTCService{opts: opts}
}

// Config 生成接入参数。
// reqHost 为 HTTP 请求的 Host（用于推导 WSS 地址与注册域），identity 为登录身份（TURN 临时凭据用）。
func (s *WebRTCService) Config(reqHost, identity string, now time.Time) (*WebRTCConfig, error) {
	cfg := &WebRTCConfig{Enabled: s.opts.Enabled}
	if !s.opts.Enabled {
		cfg.Hint = "WebRTC 未启用：请在 fspbx-api.yaml 配置 WebRTC.Enabled"
		return cfg, nil
	}

	host := hostOnly(reqHost)

	wssURL := strings.TrimSpace(s.opts.WSSURL)
	if wssURL == "" {
		if host == "" {
			return nil, ErrParam("WebRTCService.Config",
				"无法推导 WSS 地址：请求未带 Host，请显式配置 WebRTC.WSSURL（如 wss://pbx.example.com:7443）")
		}
		port := s.opts.WSSPort
		if port <= 0 || port > 65535 {
			port = defaultWSSPort
		}
		wssURL = "wss://" + host + ":" + strconv.FormatInt(port, 10)
	} else if !strings.HasPrefix(wssURL, "wss://") && !strings.HasPrefix(wssURL, "ws://") {
		return nil, ErrParam("WebRTCService.Config", "WebRTC.WSSURL 必须以 wss:// 或 ws:// 开头")
	}

	domain := strings.TrimSpace(s.opts.SipDomain)
	if domain == "" {
		domain = host
	}
	if domain == "" {
		return nil, ErrParam("WebRTCService.Config", "无法确定注册域：请求未带 Host，请配置 WebRTC.SipDomain")
	}

	expires := s.opts.RegisterExpiresSeconds
	if expires < webRTCExpiresLower || expires > webRTCExpiresUpper {
		expires = defaultWebRTCRegisterExpires
	}

	codecs := strings.TrimSpace(s.opts.AudioCodecs)
	if codecs == "" {
		codecs = defaultWebRTCAudioCodecs
	}

	cfg.WSSURL = wssURL
	cfg.SipDomain = domain
	cfg.RegisterExpiresSeconds = expires
	cfg.AudioCodecs = codecs
	cfg.ICEServers = webrtc.BuildICEServers(
		s.opts.STUNURLs, s.opts.TURNURLs, s.opts.TURNSecret, identity, s.opts.TURNTTLSeconds, now)
	if len(cfg.ICEServers) == 0 {
		cfg.Hint = "未配置 STUN/TURN：仅同网段可通话，跨 NAT 会单通或无声"
	}

	return cfg, nil
}

// hostOnly 去掉 Host 中的端口，兼容 IPv6 字面量（[::1]:8080）。
func hostOnly(hostport string) string {
	h := strings.TrimSpace(hostport)
	if h == "" {
		return ""
	}
	if strings.HasPrefix(h, "[") {
		if idx := strings.Index(h, "]"); idx > 0 {
			return h[:idx+1]
		}
		return h
	}
	if idx := strings.LastIndex(h, ":"); idx > 0 {
		return h[:idx]
	}

	return h
}
