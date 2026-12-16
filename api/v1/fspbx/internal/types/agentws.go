package types

// WsTicketReq 申请一次性 WS 握手票据。
type WsTicketReq struct {
	// AgentNo 要连接的坐席工号
	AgentNo string `json:"agentNo"`
}

// WsTicketResp 票据与剩余有效期（秒）。
type WsTicketResp struct {
	Ticket    string `json:"ticket"`
	ExpiresIn int64  `json:"expiresIn"`
	AgentNo   string `json:"agentNo"`
}
