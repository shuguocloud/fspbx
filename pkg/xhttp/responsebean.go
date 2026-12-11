package xhttp

type ResponseSuccessBean struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Data interface{} `json:"data"`
}

type NullJson struct{}

func Success(data interface{}) *ResponseSuccessBean {
	return &ResponseSuccessBean{200, "OK", data}
}

type ResponseErrorBean struct {
	Where  string `json:"-"`
	Code   int    `json:"code"`
	Msg    string `json:"msg"`
	Detail string `json:"detail,omitempty"`
}

func Error(errWhere string, errCode int, errMsg string, errDetail string) *ResponseErrorBean {
	return &ResponseErrorBean{errWhere, errCode, errMsg, errDetail}
}

type ResponseCustomBean struct {
	Message string      `json:"message"`
	Status  string      `json:"status"`
	Data    interface{} `json:"data"`
}

func CustomSuccess(data interface{}) *ResponseCustomBean {
	return &ResponseCustomBean{"auth success", "ok", data}
}

func CustomError(message string, status string, data string) *ResponseCustomBean {
	return &ResponseCustomBean{message, status, data}
}
