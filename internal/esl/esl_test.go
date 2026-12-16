package esl

import "testing"

// TestParseEventPlain 校验 text/event-plain 事件解析：
// 事件名、唯一 ID、通道变量（variable_pbx_queue_no）与主叫号码都必须进入 Headers。
func TestParseEventPlain(t *testing.T) {
	raw := "Event-Name: CHANNEL_PARK\r\n" +
		"Unique-ID: 8f3a-uuid-1\r\n" +
		"Caller-Caller-ID-Number: 13800000000\r\n" +
		"variable_pbx_queue_no: 600\r\n" +
		"variable_sip_from_user: 1001\r\n" +
		"Content-Length: 0\r\n" +
		"\r\n"

	ev := parseEvent(raw)
	if ev.Name != "CHANNEL_PARK" {
		t.Fatalf("event name = %q", ev.Name)
	}
	if got := ev.Headers["unique-id"]; got != "8f3a-uuid-1" {
		t.Fatalf("unique-id = %q", got)
	}
	if got := ev.Headers["variable_pbx_queue_no"]; got != "600" {
		t.Fatalf("variable_pbx_queue_no = %q", got)
	}
	if got := ev.Headers["caller-caller-id-number"]; got != "13800000000" {
		t.Fatalf("caller = %q", got)
	}
}

// TestParseEventCustom 自定义事件（CUSTOM + Event-Subclass）。
func TestParseEventCustom(t *testing.T) {
	raw := "Event-Name: CUSTOM\r\n" +
		"Event-Subclass: pbx::queue_enter\r\n" +
		"Unique-ID: uuid-2\r\n" +
		"pbx-Queue-No: 700\r\n" +
		"Content-Length: 0\r\n" +
		"\r\n"

	ev := parseEvent(raw)
	if ev.Name != "CUSTOM" {
		t.Fatalf("event name = %q", ev.Name)
	}
	if got := ev.Headers["event-subclass"]; got != "pbx::queue_enter" {
		t.Fatalf("event-subclass = %q", got)
	}
	if got := ev.Headers["pbx-queue-no"]; got != "700" {
		t.Fatalf("pbx-queue-no = %q", got)
	}
}

// TestCommandQueueFIFO 多命令在途时回复必须按发送顺序匹配（审计 031）。
func TestCommandQueueFIFO(t *testing.T) {
	c := NewClient(Config{Enabled: true})
	first := &commandRequest{resp: make(chan *frame, 1)}
	second := &commandRequest{resp: make(chan *frame, 1)}
	c.enqueueCommand(first)
	c.enqueueCommand(second)

	c.dispatchReply(&frame{body: "first"})
	c.dispatchReply(&frame{body: "second"})

	if got := (<-first.resp).body; got != "first" {
		t.Fatalf("first reply = %q", got)
	}
	if got := (<-second.resp).body; got != "second" {
		t.Fatalf("second reply = %q", got)
	}
}

// TestAbandonCommandRemovesPending 放弃的请求不能让后续回复错位。
func TestAbandonCommandRemovesPending(t *testing.T) {
	c := NewClient(Config{Enabled: true})
	abandoned := &commandRequest{resp: make(chan *frame, 1)}
	kept := &commandRequest{resp: make(chan *frame, 1)}
	c.enqueueCommand(abandoned)
	c.enqueueCommand(kept)

	c.abandonCommand(abandoned)
	c.dispatchReply(&frame{body: "kept"})

	if got := (<-kept.resp).body; got != "kept" {
		t.Fatalf("kept reply = %q", got)
	}
	select {
	case fr := <-abandoned.resp:
		t.Fatalf("abandoned request got reply %v", fr)
	default:
	}
}
