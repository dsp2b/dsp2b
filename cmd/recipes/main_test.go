package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	api "github.com/dsp2b/dsp2b-go/internal/api/blueprint"
	"github.com/dsp2b/dsp2b-go/internal/service/blueprint_svc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunBatch(t *testing.T) {
	err := blueprint_svc.InitBlueprint(
		"../../data/itemProtoSet.json",
		"../../data/recipeProtoSet.json",
		"../../data/techProtoSet.json",
		"../../data/signalProtoSet.json",
	)
	require.NoError(t, err)

	bp1 := "BLUEPRINT:0,10,1106,0,0,0,0,0,638423980300910000,0.9.26.13026,%E9%92%9B%E5%9D%97-60.000%2Fmin,%E9%92%9B%E5%9D%97-60.000%20%2Fmin\"H4sIAAAAAAAAA4WRMQ7CMAxFnaY0pRyDibmMCBJxA07DyEE4EAMMzCw9ABs7Ia7T2CVFWHL7E+X95MsKxqVik/YAlygVLPjUaRc+NtdU73oLPhbtuOSqGOpB4D/Weo/9MCuYxx1viDmUqhcFLtr2lSDS0gQADbAqbE8GT00GOt5qRQSh/0coGUoRBDyOoCcizHBxu54TRDqPoH9EqOhIJyCp6QV3s5QRhqGCYWDILDXDeAvCSsA1A9bmmmGTwUV4PsAxqGG0TmR23/nRpJl4QcNAGpnUCc6zF2ECAJugPqLB+pD2AgAA\"25AB8B80EEF56D21AFDF13D2C7E89756"
	bp2 := "BLUEPRINT:1,10,0,0,0,0,0,0,639305347823681518,0.10.35.29151,%E6%96%B0%E8%93%9D%E5%9B%BE,,,,\"H4sIAAAAAAAACmNiYGDgAGI2BggQBGJeKJuR4T8DwwKoMC+DCJCe9f//fxCfj/MEIwMXQ4Pj1I9uFoxzJHeABP9DAQMcMMJZII2MMI2iDAyOq9TnmzNOkDR/tFrShJBGJphGYQYHkmxkhmlUZ2hwgNlIjEYWmEaQpvrd78wZLS5vt+mq30pIIyty4KwC2gpyao5DH0E/ssE0igEDJxqk8cQa8/sqiQQ1ssM0igADB2bjzxyFLYQ0csA0qgI1gW0EBs7+Ig5TQho5kQMHrBEYOHOqWggGDhdy4BgD/UlsPHIzIKUcEAYFjtGtnZsJaeRhQEo5EBs9d9hH6REMVV6YRmWg/+RBGoGBM2GrDUE/8sE0+tj2m4M1AgNnklIGQY38yIFjCXQuKHBm7zIgGI8CDPAEwOAoDdJIZCIXRA4cmI3EaBRiQMpWMBubtdsJ+lEYpvHu0jpzfZBGYOCoB3fj1QhmAQAPT1MpqAQAAA==\"183B251DCC0C750B44572E375B36121F"

	line1, err := json.Marshal(in{ID: "ok-1", Blueprint: bp1})
	require.NoError(t, err)
	line3, err := json.Marshal(in{ID: "bad-bp", Blueprint: "not-a-blueprint"})
	require.NoError(t, err)
	line4, err := json.Marshal(in{ID: "ok-2", Blueprint: bp2})
	require.NoError(t, err)

	input := strings.Join([]string{
		string(line1),
		"{invalid json",
		string(line3),
		string(line4),
	}, "\n") + "\n"

	var stdout bytes.Buffer
	err = runBatch(context.Background(), strings.NewReader(input), &stdout, blueprint_svc.Blueprint())
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	require.Len(t, lines, 4)

	// 行 1：正常解析，输出 {id, parsed} 且不含 legacy_products
	assert.NotContains(t, lines[0], "legacy_products")
	var out1 batchOut
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &out1))
	assert.Equal(t, "ok-1", out1.ID)
	assert.Empty(t, out1.Error)
	require.NotNil(t, out1.Parsed)
	require.NotNil(t, out1.Parsed.Area)
	assert.Equal(t, 1, out1.Parsed.Area.Count)
	assert.NotEmpty(t, out1.Parsed.Products)
	foundMain := false
	for _, it := range out1.Parsed.Items {
		if it.ItemId == 1106 {
			assert.Equal(t, api.ProductRoleMain, it.Role)
			require.NotNil(t, it.Rate)
			assert.InDelta(t, 60.0, *it.Rate, 1e-6)
			foundMain = true
		}
	}
	assert.True(t, foundMain)

	// 行 2：坏 JSON 输出 error，不中断后续行
	var out2 batchOut
	require.NoError(t, json.Unmarshal([]byte(lines[1]), &out2))
	assert.NotEmpty(t, out2.Error)
	assert.Nil(t, out2.Parsed)

	// 行 3：坏蓝图代码输出带 id 的 error，不中断后续行
	var out3 batchOut
	require.NoError(t, json.Unmarshal([]byte(lines[2]), &out3))
	assert.Equal(t, "bad-bp", out3.ID)
	assert.NotEmpty(t, out3.Error)
	assert.Nil(t, out3.Parsed)

	// 行 4：坏行之后仍然继续正常处理
	var out4 batchOut
	require.NoError(t, json.Unmarshal([]byte(lines[3]), &out4))
	assert.Equal(t, "ok-2", out4.ID)
	assert.Empty(t, out4.Error)
	require.NotNil(t, out4.Parsed)
	assert.Equal(t, &api.AreaInfo{Width: 17, Height: 13, Count: 1}, out4.Parsed.Area)
}
