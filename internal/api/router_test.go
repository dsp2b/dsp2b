package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/codfrm/cago/pkg/utils/validator"
	"github.com/codfrm/cago/server/mux"
	"github.com/dsp2b/dsp2b-go/internal/service/blueprint_svc"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	require.NoError(t, blueprint_svc.InitBlueprint("../../data/itemProtoSet.json", "../../data/recipeProtoSet.json",
		"../../data/techProtoSet.json", "../../data/signalProtoSet.json"))
	v, err := validator.NewValidator()
	require.NoError(t, err)
	binding.Validator = v
	gin.SetMode(gin.TestMode)
	r := gin.New()
	require.NoError(t, Router(context.Background(), &mux.Router{Routes: &mux.Routes{IRoutes: r}, IRouter: r}))
	return r
}

// 请求体上限：前端允许的最长代码（16 MiB）能通过，再大的直接 413，有没有声明长度都一样
func TestRPCBodyLimit(t *testing.T) {
	h := newTestHandler(t)
	const maxCode = 16 << 20
	body := func(size int) string { return `{"blueprint":"` + strings.Repeat("A", size) + `"}` }
	for _, c := range []struct {
		name   string
		body   string
		status int
	}{
		{"前端允许的最长代码", body(maxCode), http.StatusBadRequest}, // 读到了内容，因不是蓝图而报 400
		{"超过上限", body(maxCode + 1<<20), http.StatusRequestEntityTooLarge},
	} {
		for _, chunked := range []bool{false, true} {
			var r io.Reader = strings.NewReader(c.body)
			if chunked {
				r = io.MultiReader(r) // 隐藏长度，请求不带 Content-Length
			}
			req := httptest.NewRequest(http.MethodPost, "/rpc/blueprint/parse", r)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			assert.Equal(t, c.status, w.Code, "%s chunked=%v %.200s", c.name, chunked, w.Body.String())
		}
	}
}

// 大请求的名额占满时，大请求排队、取消后返回 503，普通请求照常处理；处理完要归还名额
func TestRPCLargeBodyQueue(t *testing.T) {
	h := newTestHandler(t)
	post := func(ctx context.Context, path, body string) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	send := func(ctx context.Context, size int) int {
		return post(ctx, "/rpc/blueprint/parse", `{"blueprint":"`+strings.Repeat("A", size)+`"}`)
	}
	const large = largeBodySize + 1
	for range cap(largeBodySlots) + 1 {
		require.Equal(t, http.StatusBadRequest, send(context.Background(), large))
	}
	require.Empty(t, largeBodySlots)

	for range cap(largeBodySlots) {
		largeBodySlots <- struct{}{}
	}
	t.Cleanup(func() {
		for len(largeBodySlots) > 0 {
			<-largeBodySlots
		}
	})
	assert.Equal(t, http.StatusBadRequest, send(context.Background(), 1000))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	assert.Equal(t, http.StatusServiceUnavailable, send(ctx, large))
	// 替换要解码库里的蓝图，请求体再小也排队
	assert.Equal(t, http.StatusServiceUnavailable,
		post(ctx, "/rpc/blueprint/65b32f6b5d686fb6f57a3202/replace", `{}`))
}
