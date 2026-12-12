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
