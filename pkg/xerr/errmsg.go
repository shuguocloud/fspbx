package xerr

var message map[int]string

func init() {
	message = make(map[int]string)
	message[OK] = "SUCCESS"
	message[BAD_REUQEST_ERROR] = "服务器繁忙,请稍后再试"
	message[REUQES_PARAM_ERROR] = "参数错误"
	message[REUQES_AUTH_ERROR] = "授权错误"
	message[REUQES_FORBIDDEN_ERROR] = "当前角色无权执行该操作"
	message[SERVICE_UNAVAILABLE_ERROR] = "服务暂时不可用,请稍后再试"
}

func MapErrMsg(errcode int) string {
	if msg, ok := message[errcode]; ok {
		return msg
	} else {
		return "服务器繁忙,请稍后再试"
	}
}
