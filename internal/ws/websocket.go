// Package ws 提供最小可用的 RFC 6455 WebSocket 服务端实现（零第三方依赖）。
//
// 只实现坐席工具条所需能力：握手、文本帧、ping/pong、close。
// 不支持分片（浏览器侧单条消息不会分片）、不支持扩展协商。
package ws

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// WebSocket 帧操作码。
const (
	OpContinuation = 0x0
	OpText         = 0x1
	OpBinary       = 0x2
	OpClose        = 0x8
	OpPing         = 0x9
	OpPong         = 0xA
)

const (
	websocketGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	// maxFrameSize 单帧上限 1 MiB，坐席信令远小于该值。
	maxFrameSize = 1 << 20
	// writeTimeout 单帧写超时：对端不读（TCP 窗口满）时不能让写协程永久阻塞（审计 035）。
	writeTimeout = 10 * time.Second
)

// ErrClosed 连接已关闭。
var ErrClosed = errors.New("websocket: connection closed")

// Conn 一条已升级的 WebSocket 连接。
type Conn struct {
	conn   net.Conn
	reader *bufio.Reader

	writeMu   sync.Mutex
	closeOnce sync.Once
	// readIdle 读空闲超时：>0 时每收到 ping/pong 顺延，避免只发心跳的客户端被误判断线（审计 061）
	readIdle time.Duration
}

// SetReadIdle 设置读空闲超时，ping/pong 帧到达后自动顺延。
func (c *Conn) SetReadIdle(d time.Duration) {
	c.readIdle = d
}

// touchReadDeadline 收到心跳帧后顺延读超时。
func (c *Conn) touchReadDeadline() {
	if c.readIdle <= 0 {
		return
	}
	_ = c.conn.SetReadDeadline(time.Now().Add(c.readIdle))
}

// Upgrade 完成 HTTP → WebSocket 握手并接管连接。
func Upgrade(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return nil, errors.New("websocket: not an upgrade request")
	}
	if !headerContains(r.Header.Get("Connection"), "upgrade") {
		return nil, errors.New("websocket: missing Connection: Upgrade")
	}
	// 只支持 RFC 6455（版本 13），其余版本握手语义不同（审计 061）
	if version := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Version")); version != "13" {
		return nil, fmt.Errorf("websocket: unsupported Sec-WebSocket-Version %q (want 13)", version)
	}

	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		return nil, errors.New("websocket: missing Sec-WebSocket-Key")
	}
	// Key 必须是 16 字节随机数的 base64（RFC 6455 §4.1）
	if decoded, err := base64.StdEncoding.DecodeString(key); err != nil || len(decoded) != 16 {
		return nil, errors.New("websocket: invalid Sec-WebSocket-Key")
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		return nil, errors.New("websocket: response writer does not support hijacking")
	}

	netConn, brw, err := hijacker.Hijack()
	if err != nil {
		return nil, fmt.Errorf("websocket: hijack failed: %w", err)
	}

	accept := computeAccept(key)
	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := brw.WriteString(resp); err != nil {
		_ = netConn.Close()
		return nil, err
	}
	if err := brw.Flush(); err != nil {
		_ = netConn.Close()
		return nil, err
	}

	return &Conn{conn: netConn, reader: brw.Reader}, nil
}

// computeAccept 计算 Sec-WebSocket-Accept。
func computeAccept(key string) string {
	sum := sha1.Sum([]byte(key + websocketGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// headerContains 判断 header 是否包含某个 token（大小写不敏感）。
func headerContains(header, token string) bool {
	for _, part := range strings.Split(header, ",") {
		if strings.EqualFold(strings.TrimSpace(part), token) {
			return true
		}
	}

	return false
}

// RemoteAddr 返回对端地址。
func (c *Conn) RemoteAddr() string {
	if c.conn == nil {
		return ""
	}

	return c.conn.RemoteAddr().String()
}

// SetReadDeadline 设置读超时。
func (c *Conn) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}

// Close 关闭底层连接。
func (c *Conn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		err = c.conn.Close()
	})

	return err
}

// WriteJSON 以文本帧发送 JSON。
func (c *Conn) WriteJSON(v interface{}) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}

	return c.WriteMessage(OpText, data)
}

// WriteMessage 发送一帧（服务端帧不掩码）。
func (c *Conn) WriteMessage(opcode int, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	// 写超时兜底：客户端长时间不读会导致内核发送缓冲区写满，无超时则写泵永久阻塞（审计 035）
	_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))

	var header []byte
	first := byte(0x80 | opcode) // FIN=1
	header = append(header, first)

	length := len(payload)
	switch {
	case length < 126:
		header = append(header, byte(length))
	case length <= 0xFFFF:
		header = append(header, 126, 0, 0)
		binary.BigEndian.PutUint16(header[len(header)-2:], uint16(length))
	default:
		header = append(header, 127, 0, 0, 0, 0, 0, 0, 0, 0)
		binary.BigEndian.PutUint64(header[len(header)-8:], uint64(length))
	}

	if _, err := c.conn.Write(header); err != nil {
		return err
	}
	if length == 0 {
		return nil
	}
	_, err := c.conn.Write(payload)

	return err
}

// ReadMessage 读取一帧业务数据，自动应答 ping/pong/close。
func (c *Conn) ReadMessage() (int, []byte, error) {
	for {
		opcode, payload, fin, err := c.readFrame()
		if err != nil {
			return 0, nil, err
		}

		switch opcode {
		case OpPing:
			_ = c.WriteMessage(OpPong, payload)
			c.touchReadDeadline()
			continue
		case OpPong:
			c.touchReadDeadline()
			continue
		case OpClose:
			_ = c.WriteMessage(OpClose, nil)
			return 0, nil, ErrClosed
		case OpText, OpBinary:
			if !fin {
				// 不支持跨帧分片，直接丢弃并报错，避免半包处理引入歧义。
				return 0, nil, errors.New("websocket: fragmented frames not supported")
			}
			return opcode, payload, nil
		default:
			return 0, nil, fmt.Errorf("websocket: unsupported opcode %d", opcode)
		}
	}
}

// readFrame 读取单个帧并解掩码。
func (c *Conn) readFrame() (opcode int, payload []byte, fin bool, err error) {
	var head [2]byte
	if _, err = io.ReadFull(c.reader, head[:]); err != nil {
		return 0, nil, false, err
	}

	fin = head[0]&0x80 != 0
	opcode = int(head[0] & 0x0F)
	masked := head[1]&0x80 != 0
	length := int64(head[1] & 0x7F)

	switch length {
	case 126:
		var ext [2]byte
		if _, err = io.ReadFull(c.reader, ext[:]); err != nil {
			return 0, nil, false, err
		}
		length = int64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err = io.ReadFull(c.reader, ext[:]); err != nil {
			return 0, nil, false, err
		}
		length = int64(binary.BigEndian.Uint64(ext[:]))
	}

	if length < 0 || length > maxFrameSize {
		return 0, nil, false, fmt.Errorf("websocket: frame too large (%d bytes)", length)
	}

	var maskKey [4]byte
	if masked {
		if _, err = io.ReadFull(c.reader, maskKey[:]); err != nil {
			return 0, nil, false, err
		}
	}

	payload = make([]byte, length)
	if length > 0 {
		if _, err = io.ReadFull(c.reader, payload); err != nil {
			return 0, nil, false, err
		}
	}
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}

	if opcode >= 0x8 {
		// 控制帧长度约束（RFC 6455 §5.5）
		if length > 125 || !fin {
			return 0, nil, false, errors.New("websocket: invalid control frame")
		}
	}

	return opcode, payload, fin, nil
}
