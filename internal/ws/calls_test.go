package ws

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"fspbx/internal/callctl"
	"fspbx/internal/pbx/model"
)

// fakeCalls 假通话控制器：记录调用参数，按需返回错误。
type fakeCalls struct {
	channels  []callctl.Channel
	err       error
	calls     []string
	lastAgent string
	lastExt   string
}

func (f *fakeCalls) Channels(_ context.Context, agentNo, extension string) ([]callctl.Channel, error) {
	f.lastAgent, f.lastExt = agentNo, extension
	if f.err != nil {
		return nil, f.err
	}

	return f.channels, nil
}

func (f *fakeCalls) Answer(_ context.Context, agentNo, extension, uuid string) (string, error) {
	f.lastAgent, f.lastExt = agentNo, extension
	f.calls = append(f.calls, "answer:"+uuid)

	return "+OK", f.err
}

func (f *fakeCalls) Hangup(_ context.Context, agentNo, extension, uuid, cause string) (string, error) {
	f.lastAgent, f.lastExt = agentNo, extension
	f.calls = append(f.calls, "hangup:"+uuid+":"+cause)

	return "+OK", f.err
}

func (f *fakeCalls) Hold(_ context.Context, agentNo, extension, uuid string, on bool) (string, error) {
	f.lastAgent, f.lastExt = agentNo, extension
	if on {
		f.calls = append(f.calls, "hold:"+uuid)
	} else {
		f.calls = append(f.calls, "unhold:"+uuid)
	}

	return "+OK", f.err
}

func (f *fakeCalls) Mute(_ context.Context, agentNo, extension, uuid string, on bool) (string, error) {
	f.lastAgent, f.lastExt = agentNo, extension
	if on {
		f.calls = append(f.calls, "mute:"+uuid)
	} else {
		f.calls = append(f.calls, "unmute:"+uuid)
	}

	return "+OK", f.err
}

func (f *fakeCalls) Transfer(_ context.Context, agentNo, extension, uuid, dest string) (string, error) {
	f.lastAgent, f.lastExt = agentNo, extension
	f.calls = append(f.calls, "transfer:"+uuid+":"+dest)

	return "+OK", f.err
}

func (f *fakeCalls) MakeCall(_ context.Context, agentNo, extension, dest, callerId string) (string, error) {
	f.lastAgent, f.lastExt = agentNo, extension
	f.calls = append(f.calls, "makecall:"+extension+":"+dest+":"+callerId)

	return "Job-UUID: fake", f.err
}

// fakeResolver 假坐席静态配置查询。
type fakeResolver struct{}

func (fakeResolver) Get(_ context.Context, agentNo string) (*model.PbxAgent, error) {
	return &model.PbxAgent{AgentNo: agentNo, Name: agentNo, Extension: "8001"}, nil
}

func (fakeResolver) ListQueueNos(_ context.Context, _ string) ([]string, error) {
	return []string{"600"}, nil
}

// newCallClient 构造一条已登录的测试连接。
func newCallClient(cc CallControl) (*Hub, *Client) {
	h := NewHub(nil, fakeResolver{})
	h.SetCallControl(cc)

	return h, &Client{agentNo: "A1001", send: make(chan []byte, 16), hub: h}
}

// drained 读取连接下行队列里的全部事件。
func drained(c *Client) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, 4)
	for {
		select {
		case data := <-c.send:
			var msg map[string]interface{}
			if err := json.Unmarshal(data, &msg); err != nil {
				continue
			}
			out = append(out, msg)
		default:
			return out
		}
	}
}

// TestCallActionsRegistered P1 软电话动作必须全部注册。
func TestCallActionsRegistered(t *testing.T) {
	h := NewHub(nil, nil)

	for _, name := range []string{"callinfo", "answer", "hangup", "hold", "unhold", "mute", "unmute", "transfer", "makecall"} {
		if _, ok := h.actions.lookup(name); !ok {
			t.Errorf("action %s not registered", name)
		}
	}
}

// TestCallActionRequiresLogin 未登录坐席不能下发通话动作。
func TestCallActionRequiresLogin(t *testing.T) {
	cc := &fakeCalls{}
	h, c := newCallClient(cc)

	// 未调用 setLoggedIn(true)
	h.handleHangup(context.Background(), c, inbound{CallUuid: "uuid-1"})

	if len(cc.calls) != 0 {
		t.Fatalf("no call command should be sent, got %v", cc.calls)
	}
	events := drained(c)
	if len(events) == 0 || events[0]["type"] != "error" {
		t.Fatalf("expect error event, got %v", events)
	}
	if msg, _ := events[0]["msg"].(string); !strings.Contains(msg, "请先登录") {
		t.Fatalf("expect login hint, got %q", msg)
	}
}

// TestCallActionWithoutController 未注入控制器时给出明确提示。
func TestCallActionWithoutController(t *testing.T) {
	h, c := newCallClient(nil)
	c.setLoggedIn(true)

	h.handleCallInfo(context.Background(), c, inbound{})

	events := drained(c)
	if len(events) != 1 || !strings.Contains(events[0]["msg"].(string), "通话控制未启用") {
		t.Fatalf("expect disabled hint, got %v", events)
	}
}

// TestCallActionPassesExtension 动作透传坐席分机并回推结果 + 通道列表。
func TestCallActionPassesExtension(t *testing.T) {
	cc := &fakeCalls{channels: []callctl.Channel{{UUID: "uuid-1", Peer: "13900000002"}}}
	h, c := newCallClient(cc)
	c.setLoggedIn(true)

	h.handleTransfer(context.Background(), c, inbound{CallUuid: "uuid-1", Dest: "1002"})

	if len(cc.calls) != 1 || cc.calls[0] != "transfer:uuid-1:1002" {
		t.Fatalf("unexpected calls: %v", cc.calls)
	}
	if cc.lastAgent != "A1001" || cc.lastExt != "8001" {
		t.Fatalf("expect agent/ext passed down, got %s/%s", cc.lastAgent, cc.lastExt)
	}

	events := drained(c)
	if len(events) != 2 {
		t.Fatalf("expect call_result + call_info, got %v", events)
	}
	if events[0]["type"] != "call_result" || events[0]["event"] != "transfer" {
		t.Fatalf("expect call_result transfer, got %v", events[0])
	}
	if events[1]["type"] != "call_info" {
		t.Fatalf("expect call_info, got %v", events[1])
	}
}

// TestCallActionErrorReported 控制失败时只回错误，不推 call_result。
func TestCallActionErrorReported(t *testing.T) {
	cc := &fakeCalls{err: callctl.ErrNotOwned}
	h, c := newCallClient(cc)
	c.setLoggedIn(true)

	h.handleMute(context.Background(), c, inbound{CallUuid: "uuid-9"})

	events := drained(c)
	if len(events) != 1 || events[0]["type"] != "error" {
		t.Fatalf("expect single error event, got %v", events)
	}
	if msg, _ := events[0]["msg"].(string); !strings.Contains(msg, "静音失败") {
		t.Fatalf("expect action label in message, got %q", msg)
	}
}

// TestMakeCallWithoutUuid 外呼不需要 callUuid，按 dest 下发。
func TestMakeCallWithoutUuid(t *testing.T) {
	cc := &fakeCalls{}
	h, c := newCallClient(cc)
	c.setLoggedIn(true)

	h.handleMakeCall(context.Background(), c, inbound{Dest: "13900000002", CallerId: "01012345678"})

	if len(cc.calls) != 1 || cc.calls[0] != "makecall:8001:13900000002:01012345678" {
		t.Fatalf("unexpected calls: %v", cc.calls)
	}
}
