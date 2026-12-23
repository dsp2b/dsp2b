package api

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	"github.com/codfrm/cago/pkg/utils/httputils"
	"github.com/dsp2b/dsp2b-go/internal/pkg/limiter"
	"github.com/gin-gonic/gin"
)

const (
	// maxBodySize 请求体上限，与前端 web-api.blueprint.ts 的 MAX_PARSE_BODY_BYTES 一致：
	// 蓝图代码最长 16 MiB（MongoDB 单个文档也不能超过 16 MB），再留 1 MiB
	maxBodySize = 17 << 20
	// largeBodySize 超过它算大请求。线上 3064 张蓝图里只有 19 张的代码超过 1 MiB
	largeBodySize = 1 << 20
)

// largeBodySlots 大请求一次只处理一个，在读取内容之前排队，排队的请求不占内存；
// 普通请求不受影响。替换接口的请求体很小，但要解码库里存的蓝图，事先不知道多大，也按大请求排队
var largeBodySlots = make(limiter.Slots, 1)

// limitBody 拒绝过大的请求体，并让超过 queueAbove 字节的请求排队。
// 绑定参数时才发现超限会变成 500，所以在这之前检查
func limitBody(queueAbove int64) gin.HandlerFunc {
	return func(c *gin.Context) { handleBodyLimit(c, queueAbove) }
}

func handleBodyLimit(c *gin.Context, queueAbove int64) {
	tooLarge := httputils.NewError(http.StatusRequestEntityTooLarge, -1, "请求内容过大")
	size := c.Request.ContentLength // 没有声明长度时是 -1
	if size > maxBodySize {
		_ = httputils.HandleError(c, tooLarge)
		return
	}
	if size >= 0 && size <= queueAbove {
		return // net/http 保证读到的内容不超过声明的长度
	}
	release, err := largeBodySlots.Acquire(c.Request.Context())
	if err != nil {
		_ = httputils.HandleError(c, err)
		return
	}
	defer release()
	if size < 0 {
		body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize))
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				err = tooLarge
			} else {
				err = httputils.NewBadRequestError(-1, "请求内容不完整")
			}
			_ = httputils.HandleError(c, err)
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
	}
	// 在这里执行后面的处理，名额占到整个请求结束
	c.Next()
}
