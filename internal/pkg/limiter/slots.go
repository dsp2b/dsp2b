package limiter

import (
	"context"
	"net/http"

	"github.com/codfrm/cago/pkg/utils/httputils"
)

// Slots 进程内的并发名额，容量就是能同时占用的数量
type Slots chan struct{}

// Acquire 等一个名额，ctx 取消时不再等待。成功后调用方必须 defer 返回的函数，报错或 panic 时也能归还
func (s Slots) Acquire(ctx context.Context) (release func(), err error) {
	// 名额和取消同时就绪时 select 随机选，先检查一次，已取消的请求不再占名额
	if ctx.Err() == nil {
		select {
		case s <- struct{}{}:
			return func() { <-s }, nil
		case <-ctx.Done():
		}
	}
	return nil, httputils.NewError(http.StatusServiceUnavailable, -1, "请求已取消")
}
