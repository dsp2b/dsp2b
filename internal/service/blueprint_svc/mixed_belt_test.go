package blueprint_svc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	api "github.com/dsp2b/dsp2b-go/internal/api/blueprint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 解析接口返回 mixed_belt：特点「混带」的识别结果，作为作者发布时的默认值
func Test_blueprintSvc_ParseMixedBelt(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/mixed_belt_samples.json")
	require.NoError(t, err)
	var samples map[string]struct {
		Title     string `json:"title"`
		Code      string `json:"code"`
		MixedBelt bool   `json:"mixed_belt"`
	}
	require.NoError(t, json.Unmarshal(raw, &samples))
	require.NotEmpty(t, samples)

	for name, s := range samples {
		resp, err := Blueprint().Parse(context.Background(), &api.ParseRequest{Blueprint: s.Code})
		require.NoError(t, err, name)
		assert.Equal(t, s.MixedBelt, resp.MixedBelt, "%s: %s", name, s.Title)
		// 没有混带时也要输出 false，前端直接读这个字段
		encoded, err := json.Marshal(resp)
		require.NoError(t, err, name)
		assert.Contains(t, string(encoded), fmt.Sprintf(`"mixed_belt":%t`, s.MixedBelt), name)
	}
}
