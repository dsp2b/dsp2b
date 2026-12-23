package blueprint_svc

import (
	"context"
	"testing"
	"time"

	"github.com/codfrm/cago/pkg/logger"
	api "github.com/dsp2b/dsp2b-go/internal/api/blueprint"
	bp "github.com/dsp2b/dsp2b-go/pkg/blueprint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func encodeBuildings(t *testing.T, buildings []bp.Building) string {
	t.Helper()
	for i := range buildings {
		buildings[i].Version = -101
		buildings[i].Index = int32(i)
	}
	b := bp.Blueprint{
		Header:    bp.Header{GameVersion: "0.10.30.22292", ShortDesc: "t"},
		Areas:     []bp.Area{{Width: 10, Height: 10}},
		Buildings: buildings,
	}
	code, err := b.Encode()
	require.NoError(t, err)
	return code
}

func parseCode(t *testing.T, code string) *api.ParseResponse {
	t.Helper()
	resp, err := Blueprint().Parse(context.Background(), &api.ParseRequest{Blueprint: code})
	require.NoError(t, err)
	return resp
}

// observeLogs 收集测试期间的日志，结束后恢复
func observeLogs(t *testing.T) *observer.ObservedLogs {
	t.Helper()
	core, logs := observer.New(zap.InfoLevel)
	old := logger.Default()
	logger.SetLogger(zap.New(core))
	t.Cleanup(func() { logger.SetLogger(old) })
	return logs
}

// 同一种建筑上配方很多时不能逐个比对。与只有一种配方的同样多建筑比耗时，避免受机器快慢影响
func TestCountBuildings_ManyRecipesIsNotQuadratic(t *testing.T) {
	svc := Blueprint().(*blueprintSvc)
	const n, kinds = 200000, 31000
	measure := func(kinds int) (time.Duration, []*api.Building) {
		buildings := make([]bp.Building, n)
		for i := range buildings {
			buildings[i] = bp.Building{ItemId: 2303, RecipeId: int16(1000 + i%kinds)}
		}
		start := time.Now()
		result := svc.countBuildings(buildings)
		return time.Since(start), result
	}
	one, _ := measure(1)
	many, result := measure(kinds)
	require.Len(t, result, 1)
	assert.Equal(t, n, result[0].Count)
	// 按第一次出现的顺序输出
	ids := result[0].RecipeIds
	require.Len(t, ids, kinds)
	for i, id := range ids {
		require.EqualValues(t, 1000+i, id)
	}
	assert.Less(t, many, 10*one+200*time.Millisecond)
}

// 未知配方每次请求只按编号记一次
func TestParseLogsUnknownRecipeOnce(t *testing.T) {
	buildings := make([]bp.Building, 0, 300)
	for range 100 {
		buildings = append(buildings,
			bp.Building{ItemId: 2303, RecipeId: 30001},
			bp.Building{ItemId: 2303, RecipeId: 5},
			bp.Building{ItemId: 2304, RecipeId: 30002})
	}
	code := encodeBuildings(t, buildings)
	logs := observeLogs(t)
	for request := 1; request <= 2; request++ {
		parseCode(t, code)
		entries := logs.TakeAll()
		require.Len(t, entries, 2, "第 %d 次请求", request)
		assert.EqualValues(t, 30001, entries[0].ContextMap()["recipe_id"])
		assert.EqualValues(t, 30002, entries[1].ContextMap()["recipe_id"])
	}
}
