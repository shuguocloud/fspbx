package constants

import "time"

const (
	// 默认语言
	DEFAULT_LOCALE = "en"
	LOCALE_EN      = "en"
	LOCALE_ZH_CN   = "zh-CN"

	DEFAULT_CONTENT_TYPE = "application/json"
	DEFAULT_MAX_MEMORY   = 32 << 20 // 32MB

	HEADER_AUTH   = "Authorization"
	HEADER_BEARER = "Bearer"
	HEADER_TOKEN  = "token"

	// grpc 报文上限，默认 4194304(4M) 不够用时按需放开
	DefaultServerMaxRecvSize = 209715200 // 200M
	DefaultServerMaxSendSize = 209715200 // 200M
	DefaultClientMaxRecvSize = 209715200 // 200M
	DefaultClientMaxSendSize = 209715200 // 200M

	DefaultExpiry         = time.Hour * 24 * 7
	DefaultNotFoundExpiry = time.Second * 5
)
