package ws

import "testing"

// TestActionRegistry 动作注册表必须包含 P1 全部动作，且未知动作不可命中。
func TestActionRegistry(t *testing.T) {
	h := NewHub(nil, nil)

	specs := h.ActionSpecs()
	if len(specs) < 21 {
		t.Fatalf("expect at least 21 actions, got %d", len(specs))
	}
	for _, name := range []string{
		"login", "logout", "pause", "resume", "ready", "wrapup", "stat", "status", "queues", "waiting", "overview", "ping",
		"callinfo", "answer", "hangup", "hold", "unhold", "mute", "unmute", "transfer", "makecall",
	} {
		if _, ok := h.actions.lookup(name); !ok {
			t.Errorf("action %s not registered", name)
		}
	}
	if _, ok := h.actions.lookup("unknown-action"); ok {
		t.Error("unknown action should not be registered")
	}
}

// TestAllowedActions 动作白名单为空时放行全部，配置后仅放行名单内动作。
func TestAllowedActions(t *testing.T) {
	h := NewHub(nil, nil)

	if !h.allowAction("login") {
		t.Fatal("empty allowlist should allow all")
	}

	h.SetAllowedActions([]string{"ping", "login"})
	if !h.allowAction("ping") || !h.allowAction("login") {
		t.Fatal("allowlisted actions should pass")
	}
	if h.allowAction("logout") {
		t.Fatal("action outside allowlist should be rejected")
	}

	h.SetAllowedActions(nil)
	if !h.allowAction("logout") {
		t.Fatal("reset allowlist should allow all")
	}
}

// TestSessionsEmpty 无连接时会话快照为空。
func TestSessionsEmpty(t *testing.T) {
	h := NewHub(nil, nil)
	if got := len(h.Sessions()); got != 0 {
		t.Fatalf("expect empty sessions, got %d", got)
	}
	if h.Count() != 0 {
		t.Fatalf("expect zero connections, got %d", h.Count())
	}
}
