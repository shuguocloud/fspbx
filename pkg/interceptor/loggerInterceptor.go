package interceptor

import (
	"context"

	"github.com/shuguocloud/go-zero/core/logx"
	"google.golang.org/grpc"
)

// LoggerInterceptor rpc service 统一错误日志拦截器
func LoggerInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
	resp, err = handler(ctx, req)
	if err != nil {
		logx.WithContext(ctx).Errorf("【RPC-SRV-ERR】 %s %+v", info.FullMethod, err)
	}

	return resp, err
}
