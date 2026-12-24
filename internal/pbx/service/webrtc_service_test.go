package service

import (
	"testing"
	"time"
)

func TestWebRTCConfigDisabled(t *testing.T) {
	s := NewWebRTCService(WebRTCOptions{Enabled: false})
	cfg, err := s.Config("pbx.local:48890", "u1", time.Now())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if cfg.Enabled {
		t.Fatalf("Enabled 应为 false")
	}
	if cfg.Hint == "" {
		t.Fatalf("未启用时应有 Hint 文案")
	}
}

func TestWebRTCConfigDeriveFromHost(t *testing.T) {
	s := NewWebRTCService(WebRTCOptions{
		Enabled:  true,
		STUNURLs: []string{"stun:stun.example.com:3478"},
	})

	cfg, err := s.Config("pbx.example.com:48890", "u1", time.Unix(1700000000, 0))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if cfg.WSSURL != "wss://pbx.example.com:7443" {
		t.Fatalf("wssUrl = %q", cfg.WSSURL)
	}
	if cfg.SipDomain != "pbx.example.com" {
		t.Fatalf("sipDomain = %q", cfg.SipDomain)
	}
	if cfg.RegisterExpiresSeconds != 300 || cfg.AudioCodecs != "opus,pcmu,pcma" {
		t.Fatalf("缺省值不符: %+v", cfg)
	}
	if len(cfg.ICEServers) != 1 || len(cfg.ICEServers[0].URLs) != 1 {
		t.Fatalf("iceServers = %+v", cfg.ICEServers)
	}
	if cfg.Hint != "" {
		t.Fatalf("有 STUN 时不应有 Hint，got %q", cfg.Hint)
	}
}

func TestWebRTCConfigExplicitWSSURL(t *testing.T) {
	s := NewWebRTCService(WebRTCOptions{
		Enabled:    true,
		WSSURL:     "wss://sip.example.com:7443",
		SipDomain:  "pbx.example.com",
		TURNURLs:   []string{"turn:turn.example.com:3478"},
		TURNSecret: "k",
	})

	cfg, err := s.Config("", "agent01", time.Unix(1700000000, 0))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if cfg.WSSURL != "wss://sip.example.com:7443" || cfg.SipDomain != "pbx.example.com" {
		t.Fatalf("显式配置未被采用: %+v", cfg)
	}
	if len(cfg.ICEServers) != 1 || cfg.ICEServers[0].Username == "" {
		t.Fatalf("TURN 应带临时凭据: %+v", cfg.ICEServers)
	}
	if cfg.Hint != "" {
		t.Fatalf("有 TURN 时不应提示缺配置，got %q", cfg.Hint)
	}
}

func TestWebRTCConfigInvalidScheme(t *testing.T) {
	s := NewWebRTCService(WebRTCOptions{Enabled: true, WSSURL: "http://pbx.example.com"})
	if _, err := s.Config("pbx.example.com", "u1", time.Now()); err == nil {
		t.Fatalf("非 ws/wss 地址应报错")
	}
}

func TestWebRTCConfigNoHost(t *testing.T) {
	s := NewWebRTCService(WebRTCOptions{Enabled: true})
	if _, err := s.Config("", "u1", time.Now()); err == nil {
		t.Fatalf("既无 Host 也无显式 WSSURL 时应报错")
	}
}

func TestWebRTCConfigExpiresAndCodecsFallback(t *testing.T) {
	s := NewWebRTCService(WebRTCOptions{
		Enabled:                true,
		WSSURL:                 "wss://a:7443",
		SipDomain:              "a",
		RegisterExpiresSeconds: 99999,
		AudioCodecs:            "  ",
	})
	cfg, err := s.Config("a", "u1", time.Now())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if cfg.RegisterExpiresSeconds != 300 || cfg.AudioCodecs != "opus,pcmu,pcma" {
		t.Fatalf("越界值应回落缺省值: %+v", cfg)
	}
}

func TestHostOnly(t *testing.T) {
	cases := map[string]string{
		"pbx.local:48890": "pbx.local",
		"pbx.local":       "pbx.local",
		"[::1]:8080":      "[::1]",
		"[::1]":           "[::1]",
		"":                "",
	}
	for in, want := range cases {
		if got := hostOnly(in); got != want {
			t.Errorf("hostOnly(%q) = %q, want %q", in, got, want)
		}
	}
}
