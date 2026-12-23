package blueprint_svc

import (
	"math"
	"testing"

	bp "github.com/dsp2b/dsp2b-go/pkg/blueprint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 坐标是 NaN 的蓝图不能让堆叠统计崩溃
func TestComputeStackWithNaN(t *testing.T) {
	nan := float32(math.NaN())
	assert.NotPanics(t, func() {
		ComputeStack([]bp.Building{
			{ItemId: 2303, LocalOffsetX: nan, LocalOffsetY: nan},
			{ItemId: 2001, LocalOffsetX: nan, Yaw: nan},
		})
	})
}

// 同一格的坐标可能差几个末位（游戏计算产生的误差），仍要算同一位置；相邻的格子不能算在一起
func TestComputeStackToleratesFloatNoise(t *testing.T) {
	noisy := math.Nextafter32(math.Nextafter32(26.5, 100), 100)
	info := ComputeStack([]bp.Building{
		{ItemId: 2303, LocalOffsetX: 26.5, LocalOffsetY: 3},
		{ItemId: 2303, LocalOffsetX: noisy, LocalOffsetY: 3},
		{ItemId: 2304, LocalOffsetX: 26.5, LocalOffsetY: 3},
		{ItemId: 2304, LocalOffsetX: 26.6, LocalOffsetY: 3},
	})
	require.NotNil(t, info)
	assert.Equal(t, map[int16]int32{2303: 2}, info.PerItem)
}
