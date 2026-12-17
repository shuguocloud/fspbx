package main

import (
	"fmt"
	"net"
	"strings"
	"time"
)

// sipUA 极简 SIP 用户代理：一条 UDP 连接 + REGISTER / INVITE 两种事务。
// 只实现压测需要的最小路径（digest 认证、200 OK 判定），不做重传与分支管理。
type sipUA struct {
	conn      *net.UDPConn
	server    string // host:port
	localIP   string
	localPort int
}

func newSIPUA(server string) (*sipUA, error) {
	addr, err := net.ResolveUDPAddr("udp", server)
	if err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", server, err)
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return nil, fmt.Errorf("连接 %s 失败: %w", server, err)
	}

	local, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		conn.Close()
		return nil, fmt.Errorf("获取本地地址失败")
	}

	return &sipUA{
		conn:      conn,
		server:    server,
		localIP:   local.IP.String(),
		localPort: local.Port,
	}, nil
}

func (u *sipUA) Close() {
	if u != nil && u.conn != nil {
		_ = u.conn.Close()
	}
}

// sipResponse 解析后的响应：只保留最终响应与首个同名头。
type sipResponse struct {
	Code    int
	Reason  string
	Headers map[string]string
}

func (r *sipResponse) Header(name string) string {
	return r.Headers[strings.ToLower(name)]
}

// parseSIPResponse 解析响应报文（首个数据报通常包含完整响应）。
func parseSIPResponse(raw string) (*sipResponse, error) {
	head := raw
	if idx := strings.Index(raw, "\r\n\r\n"); idx >= 0 {
		head = raw[:idx]
	}
	lines := strings.Split(head, "\r\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("空响应")
	}

	var code int
	var reason string
	if _, err := fmt.Sscanf(lines[0], "SIP/2.0 %d %s", &code, &reason); err != nil {
		// reason 可能为空，退化只取状态码
		if _, err2 := fmt.Sscanf(lines[0], "SIP/2.0 %d", &code); err2 != nil {
			return nil, fmt.Errorf("状态行非法: %q", lines[0])
		}
	}

	resp := &sipResponse{Code: code, Reason: reason, Headers: make(map[string]string, len(lines))}
	for _, line := range lines[1:] {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if _, exists := resp.Headers[key]; !exists {
			resp.Headers[key] = value
		}
	}

	return resp, nil
}

// transact 发送请求并等待匹配 Call-ID 的最终响应（>=200）。
func (u *sipUA) transact(req, callID string, timeout time.Duration) (*sipResponse, error) {
	if _, err := u.conn.Write([]byte(req)); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(timeout)
	buf := make([]byte, 8192)
	for {
		if err := u.conn.SetReadDeadline(deadline); err != nil {
			return nil, err
		}
		n, err := u.conn.Read(buf)
		if err != nil {
			return nil, err
		}

		resp, perr := parseSIPResponse(string(buf[:n]))
		if perr != nil {
			continue
		}
		if resp.Header("call-id") != callID || resp.Code < 200 {
			continue
		}

		return resp, nil
	}
}

// Register 完成一次带 digest 认证的 REGISTER，返回首次发送到 200 OK 的耗时。
func (u *sipUA) Register(account, domain, password string, expires int) (time.Duration, error) {
	start := time.Now()

	callID := randomToken(10) + "@" + u.localIP
	uri := "sip:" + domain
	fromTag := randomToken(6)

	req := u.buildRegister(account, domain, uri, callID, fromTag, 1, "", expires)
	resp, err := u.transact(req, callID, 3*time.Second)
	if err != nil {
		return 0, err
	}

	if resp.Code == 401 || resp.Code == 407 {
		challenge := resp.Header("www-authenticate")
		if challenge == "" {
			challenge = resp.Header("proxy-authenticate")
		}
		ch, ok := parseDigestChallenge(challenge)
		if !ok {
			return 0, fmt.Errorf("认证挑战无法解析: %q", challenge)
		}

		auth := digestAuthHeader(account, password, "REGISTER", uri, ch, randomToken(6))
		req = u.buildRegister(account, domain, uri, callID, fromTag, 2, auth, expires)
		resp, err = u.transact(req, callID, 3*time.Second)
		if err != nil {
			return 0, err
		}
	}

	if resp.Code != 200 {
		return 0, fmt.Errorf("REGISTER %d %s", resp.Code, resp.Reason)
	}

	return time.Since(start), nil
}

func (u *sipUA) buildRegister(account, domain, uri, callID, fromTag string, cseq int, auth string, expires int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "REGISTER %s SIP/2.0\r\n", uri)
	fmt.Fprintf(&b, "Via: SIP/2.0/UDP %s:%d;branch=z9hG4bK%s;rport\r\n", u.localIP, u.localPort, randomToken(8))
	b.WriteString("Max-Forwards: 70\r\n")
	fmt.Fprintf(&b, "From: <sip:%s@%s>;tag=%s\r\n", account, domain, fromTag)
	fmt.Fprintf(&b, "To: <sip:%s@%s>\r\n", account, domain)
	fmt.Fprintf(&b, "Call-ID: %s\r\n", callID)
	fmt.Fprintf(&b, "CSeq: %d REGISTER\r\n", cseq)
	fmt.Fprintf(&b, "Contact: <sip:%s@%s:%d>\r\n", account, u.localIP, u.localPort)
	fmt.Fprintf(&b, "Expires: %d\r\n", expires)
	b.WriteString("User-Agent: fspbx-loadtest\r\n")
	if auth != "" {
		fmt.Fprintf(&b, "Authorization: %s\r\n", auth)
	}
	b.WriteString("Content-Length: 0\r\n\r\n")

	return b.String()
}

// Invite 发起一次呼叫：INVITE（含 digest 认证）→ 200 OK → ACK → 挂断（BYE）。
// 返回建立耗时（首次 INVITE 到 200 OK），不含通话保持时间。
func (u *sipUA) Invite(account, password, domain, target string, hold time.Duration) (time.Duration, error) {
	start := time.Now()

	callID := randomToken(10) + "@" + u.localIP
	uri := fmt.Sprintf("sip:%s@%s", target, domain)
	fromTag := randomToken(6)
	body := sdpBody(u.localIP)

	req := u.buildInvite(account, domain, uri, callID, fromTag, 1, "", body)
	resp, err := u.transact(req, callID, 5*time.Second)
	if err != nil {
		return 0, err
	}

	if resp.Code == 401 || resp.Code == 407 {
		// 非 2xx 的 ACK 必须沿用 INVITE 的 branch，这里简化用新 branch（FS 容忍）
		_ = u.sendACK(account, domain, uri, callID, fromTag, resp, 1, true)

		challenge := resp.Header("www-authenticate")
		if challenge == "" {
			challenge = resp.Header("proxy-authenticate")
		}
		ch, ok := parseDigestChallenge(challenge)
		if !ok {
			return 0, fmt.Errorf("认证挑战无法解析: %q", challenge)
		}

		auth := digestAuthHeader(account, password, "INVITE", uri, ch, randomToken(6))
		req = u.buildInvite(account, domain, uri, callID, fromTag, 2, auth, body)
		resp, err = u.transact(req, callID, 5*time.Second)
		if err != nil {
			return 0, err
		}
	}

	if resp.Code != 200 {
		return 0, fmt.Errorf("INVITE %d %s", resp.Code, resp.Reason)
	}
	setup := time.Since(start)

	// 2xx 的 ACK 用新的 branch 与 CSeq（与 INVITE 的 CSeq 同号）
	_ = u.sendACK(account, domain, uri, callID, fromTag, resp, 2, false)

	if hold > 0 {
		time.Sleep(hold)
	}

	toTag := headerTag(resp.Header("to"))
	bye := u.buildBye(account, domain, uri, callID, fromTag, toTag, 3)
	if _, err := u.transact(bye, callID, 3*time.Second); err != nil {
		return setup, fmt.Errorf("BYE 失败: %w", err)
	}

	return setup, nil
}

func (u *sipUA) buildInvite(account, domain, uri, callID, fromTag string, cseq int, auth, body string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "INVITE %s SIP/2.0\r\n", uri)
	fmt.Fprintf(&b, "Via: SIP/2.0/UDP %s:%d;branch=z9hG4bK%s;rport\r\n", u.localIP, u.localPort, randomToken(8))
	b.WriteString("Max-Forwards: 70\r\n")
	fmt.Fprintf(&b, "From: <sip:%s@%s>;tag=%s\r\n", account, domain, fromTag)
	fmt.Fprintf(&b, "To: <%s>\r\n", uri)
	fmt.Fprintf(&b, "Call-ID: %s\r\n", callID)
	fmt.Fprintf(&b, "CSeq: %d INVITE\r\n", cseq)
	fmt.Fprintf(&b, "Contact: <sip:%s@%s:%d>\r\n", account, u.localIP, u.localPort)
	b.WriteString("User-Agent: fspbx-loadtest\r\n")
	b.WriteString("Allow: INVITE, ACK, BYE, CANCEL\r\n")
	b.WriteString("Content-Type: application/sdp\r\n")
	if auth != "" {
		fmt.Fprintf(&b, "Authorization: %s\r\n", auth)
	}
	fmt.Fprintf(&b, "Content-Length: %d\r\n\r\n", len(body))
	b.WriteString(body)

	return b.String()
}

func (u *sipUA) buildBye(account, domain, uri, callID, fromTag, toTag string, cseq int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "BYE %s SIP/2.0\r\n", uri)
	fmt.Fprintf(&b, "Via: SIP/2.0/UDP %s:%d;branch=z9hG4bK%s;rport\r\n", u.localIP, u.localPort, randomToken(8))
	b.WriteString("Max-Forwards: 70\r\n")
	fmt.Fprintf(&b, "From: <sip:%s@%s>;tag=%s\r\n", account, domain, fromTag)
	if toTag != "" {
		fmt.Fprintf(&b, "To: <%s>;tag=%s\r\n", uri, toTag)
	} else {
		fmt.Fprintf(&b, "To: <%s>\r\n", uri)
	}
	fmt.Fprintf(&b, "Call-ID: %s\r\n", callID)
	fmt.Fprintf(&b, "CSeq: %d BYE\r\n", cseq)
	b.WriteString("User-Agent: fspbx-loadtest\r\n")
	b.WriteString("Content-Length: 0\r\n\r\n")

	return b.String()
}

// sendACK 发送 ACK；to2xx=true 表示对最终响应的 ACK（需要 To tag），否则为对 401 的 ACK。
func (u *sipUA) sendACK(account, domain, uri, callID, fromTag string, resp *sipResponse, cseq int, to2xx bool) error {
	toTag := ""
	if to2xx {
		toTag = headerTag(resp.Header("to"))
	}

	var b strings.Builder
	fmt.Fprintf(&b, "ACK %s SIP/2.0\r\n", uri)
	fmt.Fprintf(&b, "Via: SIP/2.0/UDP %s:%d;branch=z9hG4bK%s;rport\r\n", u.localIP, u.localPort, randomToken(8))
	b.WriteString("Max-Forwards: 70\r\n")
	fmt.Fprintf(&b, "From: <sip:%s@%s>;tag=%s\r\n", account, domain, fromTag)
	if toTag != "" {
		fmt.Fprintf(&b, "To: <%s>;tag=%s\r\n", uri, toTag)
	} else {
		fmt.Fprintf(&b, "To: <%s>\r\n", uri)
	}
	fmt.Fprintf(&b, "Call-ID: %s\r\n", callID)
	fmt.Fprintf(&b, "CSeq: %d ACK\r\n", cseq)
	b.WriteString("Content-Length: 0\r\n\r\n")

	_, err := u.conn.Write([]byte(b.String()))

	return err
}

// headerTag 从 To/From 头里取 tag 参数。
func headerTag(header string) string {
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(strings.ToLower(part), "tag=") {
			return strings.TrimSpace(part[4:])
		}
	}

	return ""
}

// sdpBody 生成最小 G.711 SDP；压测不发送 RTP，仅用于让 FS 建立媒体会话。
func sdpBody(localIP string) string {
	return "v=0\r\n" +
		fmt.Sprintf("o=- %d 1 IN IP4 %s\r\n", time.Now().UnixNano(), localIP) +
		"s=fspbx-loadtest\r\n" +
		fmt.Sprintf("c=IN IP4 %s\r\n", localIP) +
		"t=0 0\r\n" +
		"m=audio 40000 RTP/AVP 0\r\n" +
		"a=rtpmap:0 PCMU/8000\r\n"
}
