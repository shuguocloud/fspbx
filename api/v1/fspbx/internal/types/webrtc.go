package types

import rtc "fspbx/internal/webrtc"

// WebRTCConfigResp 软电话接入参数（C9）。
// 只含「怎么连」的公开信息：不含任何 SIP 口令，浏览器需用户自行输入分机口令注册。
type WebRTCConfigResp struct {
	Enabled                bool            `json:"enabled"`
	WSSURL                 string          `json:"wssUrl"`
	SipDomain              string          `json:"sipDomain"`
	RegisterExpiresSeconds int64           `json:"registerExpiresSeconds"`
	AudioCodecs            string          `json:"audioCodecs"`
	ICEServers             []rtc.ICEServer `json:"iceServers"`
	Hint                   string          `json:"hint,omitempty"`
}
