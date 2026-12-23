package blueprint_svc

import (
	"context"
	"net/http"
	"testing"
	"time"

	api "github.com/dsp2b/dsp2b-go/internal/api/blueprint"
	"github.com/dsp2b/dsp2b-go/pkg/assets"
	bp "github.com/dsp2b/dsp2b-go/pkg/blueprint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// decodeCalls 请求路径上会解码蓝图的两个接口
func decodeCalls(t *testing.T, code string) map[string]func(context.Context) error {
	t.Helper()
	id := registerBlueprint(t, code)
	return map[string]func(context.Context) error{
		"Parse": func(ctx context.Context) error {
			_, err := Blueprint().Parse(ctx, &api.ParseRequest{Blueprint: code})
			return err
		},
		"ReplaceBlueprint": func(ctx context.Context) error {
			_, err := Blueprint().ReplaceBlueprint(ctx, &api.ReplaceBlueprintRequest{ID: id})
			return err
		},
	}
}

// fillSlots 占满全部名额，返回逐个释放的函数
func fillSlots(t *testing.T) (releaseOne func()) {
	t.Helper()
	require.Empty(t, decodeSlots)
	for range cap(decodeSlots) {
		decodeSlots <- struct{}{}
	}
	t.Cleanup(func() {
		for len(decodeSlots) > 0 {
			<-decodeSlots
		}
	})
	return func() { <-decodeSlots }
}

// 名额占满时等待；请求取消就立即返回，有名额就继续
func TestDecodeSlot_WaitAndCancel(t *testing.T) {
	for name, call := range decodeCalls(t, encodeBuildings(t, []bp.Building{{ItemId: 2303, RecipeId: 5}})) {
		t.Run(name, func(t *testing.T) {
			releaseOne := fillSlots(t)

			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- call(ctx) }()
			select {
			case err := <-done:
				t.Fatalf("名额占满时应当等待，却返回了 %v", err)
			case <-time.After(50 * time.Millisecond):
			}
			cancel()
			select {
			case err := <-done:
				requireStatus(t, err, http.StatusServiceUnavailable)
			case <-time.After(5 * time.Second):
				t.Fatal("取消后没有返回")
			}

			go func() { done <- call(context.Background()) }()
			releaseOne()
			select {
			case err := <-done:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("有名额后没有继续")
			}
			assert.Len(t, decodeSlots, cap(decodeSlots)-1, "用完的名额要还回来")
		})
	}
}

// 解码报错或中途 panic 都要归还名额
func TestDecodeSlot_ReleasedOnErrorAndPanic(t *testing.T) {
	for name, call := range decodeCalls(t, "BLUEPRINT:bad") {
		require.Error(t, call(context.Background()), name)
		assert.Empty(t, decodeSlots, name)
	}
	// 配方的原料比数量多，计算产量时会越界
	broken := &blueprintSvc{RecipeProtoMap: map[int32]assets.Proto[assets.RecipeProto]{
		5: {Proto: assets.RecipeProto{TimeSpend: 60, Items: []int32{1001}}},
	}}
	code := encodeBuildings(t, []bp.Building{{ItemId: 2303, RecipeId: 5}})
	require.Panics(t, func() { _, _ = broken.Parse(context.Background(), &api.ParseRequest{Blueprint: code}) })
	assert.Empty(t, decodeSlots)
}
