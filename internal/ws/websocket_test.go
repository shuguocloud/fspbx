package ws

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestUpgradeAndEcho 校验握手 + 文本帧收发（客户端掩码 / 服务端不掩码）。
func TestUpgradeAndEcho(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := Upgrade(w, r)
		if err != nil {
			t.Errorf("upgrade failed: %v", err)
			return
		}
		defer conn.Close()

		opcode, payload, err := conn.ReadMessage()
		if err != nil {
			t.Errorf("read message failed: %v", err)
			return
		}
		if opcode != OpText || string(payload) != "hello" {
			t.Errorf("unexpected message: opcode=%d payload=%q", opcode, payload)
			return
		}
		_ = conn.WriteMessage(OpText, []byte("world"))
	}))
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http://")
	netConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer netConn.Close()
	_ = netConn.SetDeadline(time.Now().Add(5 * time.Second))

	// 构造握手请求
	keyBytes := make([]byte, 16)
	_, _ = rand.Read(keyBytes)
	key := base64.StdEncoding.EncodeToString(keyBytes)
	req := fmt.Sprintf("GET / HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n", addr, key)
	if _, err := netConn.Write([]byte(req)); err != nil {
		t.Fatalf("write handshake failed: %v", err)
	}

	reader := bufio.NewReader(netConn)
	status, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read status failed: %v", err)
	}
	if !strings.Contains(status, "101") {
		t.Fatalf("expect 101, got %q", status)
	}

	// 读完响应头
	var accept string
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read header failed: %v", err)
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "sec-websocket-accept:") {
			accept = strings.TrimSpace(strings.SplitN(line, ":", 2)[1])
		}
	}
	if accept != computeAccept(key) {
		t.Fatalf("Sec-WebSocket-Accept mismatch: %q", accept)
	}

	// 发送一个带掩码的文本帧 "hello"
	if err := writeClientFrame(netConn, OpText, []byte("hello")); err != nil {
		t.Fatalf("write frame failed: %v", err)
	}

	// 读取服务端响应帧
	opcode, payload, err := readServerFrame(reader)
	if err != nil {
		t.Fatalf("read frame failed: %v", err)
	}
	if opcode != OpText || string(payload) != "world" {
		t.Fatalf("unexpected echo: opcode=%d payload=%q", opcode, payload)
	}
}

// TestUpgradeRejectsPlainHTTP 非 Upgrade 请求必须拒绝。
func TestUpgradeRejectsPlainHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := Upgrade(w, r); err == nil {
			t.Error("expect upgrade error for plain HTTP request")
		}
	}))
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}
}

// writeClientFrame 构造客户端帧（必须掩码）。
func writeClientFrame(w io.Writer, opcode int, payload []byte) error {
	header := []byte{0x80 | byte(opcode)}
	length := len(payload)
	if length < 126 {
		header = append(header, 0x80|byte(length))
	} else {
		header = append(header, 0x80|126, 0, 0)
		binary.BigEndian.PutUint16(header[len(header)-2:], uint16(length))
	}

	mask := []byte{0x11, 0x22, 0x33, 0x44}
	header = append(header, mask...)

	masked := make([]byte, length)
	for i := range payload {
		masked[i] = payload[i] ^ mask[i%4]
	}

	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := w.Write(masked)

	return err
}

// readServerFrame 读取服务端帧（不掩码）。
func readServerFrame(r *bufio.Reader) (int, []byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	opcode := int(head[0] & 0x0F)
	length := int(head[1] & 0x7F)
	if head[1]&0x80 != 0 {
		return 0, nil, fmt.Errorf("server frame must not be masked")
	}
	if length == 126 {
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = int(binary.BigEndian.Uint16(ext[:]))
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}

	return opcode, payload, nil
}
