package callctl

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeESL 记录下发的 ESL 命令，并可模拟通道列表与命令失败。
type fakeESL struct {
	channels string
	apiFail  map[string]string
	apiCmds  []string
	bgCmds   []string
}

func (f *fakeESL) Api(_ context.Context, command string) (string, error) {
	f.apiCmds = append(f.apiCmds, command)
	if command == "show channels as json" {
		return f.channels, nil
	}
	if out, ok := f.apiFail[command]; ok {
		return out, nil
	}
	if strings.HasPrefix(command, "sofia_contact ") {
		return "sofia/internal/sip:8001@10.0.0.10:5060;rinstance=abc123", nil
	}

	return "+OK", nil
}

func (f *fakeESL) Bgapi(_ context.Context, command string) (string, error) {
	f.bgCmds = append(f.bgCmds, command)

	return "Job-UUID: 2fbb1f0a-1f5a-4d3f-9c8b-111111111111", nil
}

// channelsJSON 两条通道：坐席 1001（a-leg）+ 桥接对端 1002（b-leg），另有一条无关通道。
const channelsJSON = `{"row_count":3,"rows":[
 {"uuid":"uuid-agent-1001","name":"user/1001","cid_num":"1001","dest":"1002","state":"CS_EXECUTE","direction":"inbound","presence_id":"1001@pbx.local","call_uuid":"uuid-agent-1001"},
 {"uuid":"uuid-peer-1002","name":"sofia/internal/1002@pbx.local","cid_num":"13900000002","dest":"1001","state":"CS_EXECUTE","direction":"outbound","presence_id":"","call_uuid":"uuid-agent-1001"},
 {"uuid":"uuid-other-2001","name":"user/2001","cid_num":"2001","dest":"3000","state":"CS_EXECUTE","direction":"inbound","presence_id":"2001@pbx.local","call_uuid":"uuid-other-2001"}
]}`

func newFake() (*Controller, *fakeESL) {
	f := &fakeESL{channels: channelsJSON, apiFail: map[string]string{}}

	return New(f), f
}

// TestChannelsFiltersByExtension 只返回坐席分机关联的通道（含桥接对端）。
func TestChannelsFiltersByExtension(t *testing.T) {
	c, _ := newFake()

	list, err := c.Channels(context.Background(), "1001", "1001")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expect 2 channels, got %d: %+v", len(list), list)
	}
	for _, ch := range list {
		if ch.UUID == "uuid-other-2001" {
			t.Fatal("unrelated channel should be filtered out")
		}
	}
	if list[0].Peer == "" {
		t.Fatal("bridged peer number should be resolved")
	}
}

// TestChannelsRequireExtension 未绑定分机时直接报参数错误，不查 ESL。
func TestChannelsRequireExtension(t *testing.T) {
	c, f := newFake()

	if _, err := c.Channels(context.Background(), "1001", ""); !errors.Is(err, ErrParam) {
		t.Fatalf("expect ErrParam, got %v", err)
	}
	if len(f.apiCmds) != 0 {
		t.Fatalf("esl should not be called, got %v", f.apiCmds)
	}
}

// TestControlCommands 各控制动作拼接的命令与白名单一致。
func TestControlCommands(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		call func(*Controller) (string, error)
		want string
	}{
		{"answer", func(c *Controller) (string, error) {
			return c.Answer(ctx, "1001", "1001", "uuid-agent-1001")
		}, "uuid_answer uuid-agent-1001"},
		{"hangup-default-cause", func(c *Controller) (string, error) {
			return c.Hangup(ctx, "1001", "1001", "uuid-agent-1001", "")
		}, "uuid_kill uuid-agent-1001 NORMAL_CLEARING"},
		{"hangup-cause", func(c *Controller) (string, error) {
			return c.Hangup(ctx, "1001", "1001", "uuid-agent-1001", "user_busy")
		}, "uuid_kill uuid-agent-1001 USER_BUSY"},
		{"hold", func(c *Controller) (string, error) {
			return c.Hold(ctx, "1001", "1001", "uuid-agent-1001", true)
		}, "uuid_broadcast uuid-agent-1001 hold::"},
		{"unhold", func(c *Controller) (string, error) {
			return c.Hold(ctx, "1001", "1001", "uuid-agent-1001", false)
		}, "uuid_broadcast uuid-agent-1001 unhold::"},
		{"mute", func(c *Controller) (string, error) {
			return c.Mute(ctx, "1001", "1001", "uuid-agent-1001", true)
		}, "uuid_audio uuid-agent-1001 start read mute 0"},
		{"unmute", func(c *Controller) (string, error) {
			return c.Mute(ctx, "1001", "1001", "uuid-agent-1001", false)
		}, "uuid_audio uuid-agent-1001 stop"},
		{"transfer", func(c *Controller) (string, error) {
			return c.Transfer(ctx, "1001", "1001", "uuid-agent-1001", "1002")
		}, "uuid_transfer uuid-agent-1001 1002"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, f := newFake()
			out, err := tc.call(c)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if out != "+OK" {
				t.Fatalf("expect +OK, got %q", out)
			}
			if len(f.apiCmds) != 2 || f.apiCmds[0] != "show channels as json" || f.apiCmds[1] != tc.want {
				t.Fatalf("expect commands [show channels, %q], got %v", tc.want, f.apiCmds)
			}
		})
	}
}

// TestRejectNonOwnedChannel 不允许操作不属于本坐席的通道（防止越权挂断其它通道）。
func TestRejectNonOwnedChannel(t *testing.T) {
	c, f := newFake()

	_, err := c.Hangup(context.Background(), "1001", "1001", "uuid-other-2001", "")
	if !errors.Is(err, ErrNotOwned) {
		t.Fatalf("expect ErrNotOwned, got %v", err)
	}
	if len(f.apiCmds) != 1 {
		t.Fatalf("only show channels should be executed, got %v", f.apiCmds)
	}
}

// TestRejectInvalidParams 参数白名单拒绝命令注入与非法值。
func TestRejectInvalidParams(t *testing.T) {
	c, f := newFake()
	ctx := context.Background()

	if _, err := c.Transfer(ctx, "1001", "1001", "uuid-agent-1001", "1002;uuid_kill all"); !errors.Is(err, ErrParam) {
		t.Fatalf("expect ErrParam for transfer dest injection, got %v", err)
	}
	if _, err := c.Hangup(ctx, "1001", "1001", "uuid-agent-1001", "ALL_GOOD"); !errors.Is(err, ErrParam) {
		t.Fatalf("expect ErrParam for unknown cause, got %v", err)
	}
	if _, err := c.Answer(ctx, "1001", "1001", "bad uuid"); !errors.Is(err, ErrParam) {
		t.Fatalf("expect ErrParam for invalid uuid, got %v", err)
	}
	if _, err := c.MakeCall(ctx, "1001", "1001", "1002&uuid_kill all", ""); !errors.Is(err, ErrParam) {
		t.Fatalf("expect ErrParam for makecall dest injection, got %v", err)
	}
	if len(f.apiCmds) != 0 || len(f.bgCmds) != 0 {
		t.Fatalf("no esl command should be sent, got api=%v bg=%v", f.apiCmds, f.bgCmds)
	}
}

// TestNoCall 坐席无通话时返回 ErrNoCall，而不是把命令下发到 FS。
func TestNoCall(t *testing.T) {
	f := &fakeESL{channels: `{"row_count":0,"rows":[]}`, apiFail: map[string]string{}}

	if _, err := New(f).Answer(context.Background(), "1001", "1001", "uuid-agent-1001"); !errors.Is(err, ErrNoCall) {
		t.Fatalf("expect ErrNoCall, got %v", err)
	}
}

// TestMakeCall 外呼命令格式与通道变量固定：坐席腿与被叫腿都用 sofia_contact 解析出的注册地址。
func TestMakeCall(t *testing.T) {
	c, f := newFake()

	reply, err := c.MakeCall(context.Background(), "1001", "1001", "13900000002", "01012345678")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !strings.HasPrefix(reply, "Job-UUID:") {
		t.Fatalf("expect job uuid reply, got %q", reply)
	}
	contact := "sofia/internal/sip:8001@10.0.0.10:5060;rinstance=abc123"
	want := "originate {pbx_agent_no=1001,origination_caller_id_number=01012345678,presence_id=1001}" + contact + " &bridge(" + contact + ")"
	if len(f.bgCmds) != 1 || f.bgCmds[0] != want {
		t.Fatalf("expect %q, got %v", want, f.bgCmds)
	}
}

// TestMakeCallAgentNotRegistered 坐席分机未注册时直接报错，不下发 originate。
func TestMakeCallAgentNotRegistered(t *testing.T) {
	f := &fakeESL{
		channels: channelsJSON,
		apiFail:  map[string]string{"sofia_contact */1001": "error/user_not_registered"},
	}
	c := New(f)

	if _, err := c.MakeCall(context.Background(), "1001", "1001", "13900000002", ""); !errors.Is(err, ErrNotRegistered) {
		t.Fatalf("expect ErrNotRegistered, got %v", err)
	}
	if len(f.bgCmds) != 0 {
		t.Fatalf("no originate should be sent, got %v", f.bgCmds)
	}
}

// TestFSErrorPropagated FreeSWITCH 返回 -ERR 时转为错误，避免前端误判成功。
func TestFSErrorPropagated(t *testing.T) {
	f := &fakeESL{
		channels: channelsJSON,
		apiFail:  map[string]string{"uuid_broadcast uuid-agent-1001 hold::": "-ERR no reply"},
	}
	c := New(f)

	_, err := c.Hold(context.Background(), "1001", "1001", "uuid-agent-1001", true)
	if err == nil || !strings.Contains(err.Error(), "FreeSWITCH 拒绝执行") {
		t.Fatalf("expect freeswitch error, got %v", err)
	}
}

// TestFSUsagePropagated FreeSWITCH 返回 -USAGE 同样代表命令未生效（如老版本 uuid_audio
// 不接受 mute），必须转成错误，否则前端会显示静音成功但实际没静音。
func TestFSUsagePropagated(t *testing.T) {
	f := &fakeESL{
		channels: channelsJSON,
		apiFail: map[string]string{
			"uuid_audio uuid-agent-1001 start read mute 0": "-USAGE: <uuid> [start [read|write] [mute|level <level>]|stop]",
		},
	}

	_, err := New(f).Mute(context.Background(), "1001", "1001", "uuid-agent-1001", true)
	if err == nil || !strings.Contains(err.Error(), "FreeSWITCH 拒绝执行") {
		t.Fatalf("expect freeswitch error for -USAGE, got %v", err)
	}
}

// TestDisabledWithoutESL 未注入 ESL 时按未启用处理。
func TestDisabledWithoutESL(t *testing.T) {
	c := New(nil)
	if _, err := c.MakeCall(context.Background(), "1001", "1001", "1002", ""); !errors.Is(err, ErrDisabled) {
		t.Fatalf("expect ErrDisabled, got %v", err)
	}
}

// TestActiveChannelsReturnsAll 实时通话监控不做归属过滤，全部通道都要返回。
func TestActiveChannelsReturnsAll(t *testing.T) {
	c, _ := newFake()

	list, err := c.ActiveChannels(context.Background())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expect 3 channels, got %d: %+v", len(list), list)
	}
	if list[0].UUID != "uuid-agent-1001" || list[0].Peer == "" {
		t.Fatalf("expect agent channel with peer, got %+v", list[0])
	}
}

// TestChannelsFallbackByChannelName dialplan 未设置 presence_id 时，
// 仍要能通过通道名（sip: 前缀 + 端口/参数）兜底命中坐席归属（审计 041）。
func TestChannelsFallbackByChannelName(t *testing.T) {
	const rows = `{"row_count":2,"rows":[
	 {"uuid":"uuid-agent-1001","name":"sofia/internal/sip:1001@10.0.0.10:5060;rinstance=abc","cid_num":"","dest":"","state":"CS_EXECUTE","direction":"inbound","presence_id":"","call_uuid":"uuid-agent-1001"},
	 {"uuid":"uuid-peer-1002","name":"sofia/internal/sip:1002@10.0.0.11:5060","cid_num":"13900000002","dest":"1001","state":"CS_EXECUTE","direction":"outbound","presence_id":"","call_uuid":"uuid-agent-1001"}
	]}`
	c := New(&fakeESL{channels: rows, apiFail: map[string]string{}})

	list, err := c.Channels(context.Background(), "1001", "1001")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expect 2 channels by fallback match, got %d: %+v", len(list), list)
	}
}

// TestNameUser 通道名 → 用户部分解析。
func TestNameUser(t *testing.T) {
	cases := map[string]string{
		"user/1001":                                  "1001",
		"sofia/internal/1001@pbx.local":              "1001",
		"sofia/internal/sip:1001@10.0.0.10:5060":     "1001",
		"sofia/internal/sip:1001@10.0.0.10:5060;abc": "1001",
		"":                                           "",
		"garbage":                                    "garbage",
	}
	for in, want := range cases {
		if got := nameUser(in); got != want {
			t.Fatalf("nameUser(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestMonitorCommands 监听/耳语/强插的通道变量固定，前端无法传任意变量。
func TestMonitorCommands(t *testing.T) {
	cases := []struct {
		mode string
		want string
	}{
		{"listen", "originate {presence_id=8001}sofia/internal/sip:8001@10.0.0.10:5060;rinstance=abc123 &eavesdrop(uuid-agent-1001)"},
		{"whisper", "originate {eavesdrop_whisper_bleg=true,presence_id=8001}sofia/internal/sip:8001@10.0.0.10:5060;rinstance=abc123 &eavesdrop(uuid-agent-1001)"},
		{"barge", "originate {eavesdrop_bridge_aleg=true,eavesdrop_bridge_bleg=true,presence_id=8001}sofia/internal/sip:8001@10.0.0.10:5060;rinstance=abc123 &eavesdrop(uuid-agent-1001)"},
	}

	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			c, f := newFake()
			reply, err := c.Monitor(context.Background(), "uuid-agent-1001", "8001", tc.mode)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if !strings.HasPrefix(reply, "Job-UUID:") {
				t.Fatalf("expect job uuid reply, got %q", reply)
			}
			if len(f.bgCmds) != 1 || f.bgCmds[0] != tc.want {
				t.Fatalf("expect %q, got %v", tc.want, f.bgCmds)
			}
		})
	}
}

// TestMonitorRejects 非法模式 / 目标通道不存在 / 分机注入都被拦截，不下发命令。
func TestMonitorRejects(t *testing.T) {
	c, f := newFake()
	ctx := context.Background()

	if _, err := c.Monitor(ctx, "uuid-agent-1001", "8001", "spy"); !errors.Is(err, ErrParam) {
		t.Fatalf("expect ErrParam for unknown mode, got %v", err)
	}
	if _, err := c.Monitor(ctx, "uuid-missing-9999", "8001", "listen"); !errors.Is(err, ErrNoCall) {
		t.Fatalf("expect ErrNoCall for missing target, got %v", err)
	}
	if _, err := c.Monitor(ctx, "uuid-agent-1001", "8001;uuid_kill all", "listen"); !errors.Is(err, ErrParam) {
		t.Fatalf("expect ErrParam for extension injection, got %v", err)
	}
	if len(f.bgCmds) != 0 {
		t.Fatalf("no originate should be sent, got %v", f.bgCmds)
	}
}

// TestMonitorRequiresRegisteredSupervisor 督导分机未注册时直接报错，不下发 originate。
func TestMonitorRequiresRegisteredSupervisor(t *testing.T) {
	c, f := newFake()
	f.apiFail["sofia_contact */8001"] = "error/user_not_registered"

	_, err := c.Monitor(context.Background(), "uuid-agent-1001", "8001", "listen")
	if !errors.Is(err, ErrNotRegistered) {
		t.Fatalf("expect ErrNotRegistered, got %v", err)
	}
	if len(f.bgCmds) != 0 {
		t.Fatalf("no originate should be sent, got %v", f.bgCmds)
	}
}

// TestForceHangup 强拆不校验通道归属，但仍校验 uuid 与 cause 白名单。
func TestForceHangup(t *testing.T) {
	c, f := newFake()

	out, err := c.ForceHangup(context.Background(), "uuid-other-2001", "CALL_REJECTED")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out != "+OK" {
		t.Fatalf("expect +OK, got %q", out)
	}
	if len(f.apiCmds) != 1 || f.apiCmds[0] != "uuid_kill uuid-other-2001 CALL_REJECTED" {
		t.Fatalf("unexpected commands: %v", f.apiCmds)
	}

	if _, err := c.ForceHangup(context.Background(), "bad uuid", ""); !errors.Is(err, ErrParam) {
		t.Fatalf("expect ErrParam for invalid uuid, got %v", err)
	}
	if _, err := c.ForceHangup(context.Background(), "uuid-other-2001", "ALL_GOOD"); !errors.Is(err, ErrParam) {
		t.Fatalf("expect ErrParam for unknown cause, got %v", err)
	}
}
