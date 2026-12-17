package integration

import (
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// SyncErrorMessage turns service errors into operator-facing text.
func SyncErrorMessage(err error) string {
	switch {
	case err == nil:
		return "同步失败"
	case errors.Is(err, ErrInvalidSyncRequest):
		return "同步参数错误：" + err.Error()
	case errors.Is(err, ErrRuntimeNotConfigured):
		return "请先为金蝶和领星设置启用的默认连接（" + err.Error() + "）"
	case errors.Is(err, ErrSyncAlreadyRunning):
		return "同类同步正在运行，请稍后再试"
	case errors.Is(err, transport.ErrNotImplemented):
		return "连接器未就绪：" + err.Error() + "；本次运行已记录为失败"
	case errors.Is(err, ErrNothingToRetry):
		return "没有可重试的失败记录"
	case errors.Is(err, ErrStateNotFound):
		return "同步记录不存在"
	default:
		return "同步失败，详情请查看运行日志"
	}
}
