package blueprint_svc

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/codfrm/cago/pkg/utils/httputils"
	api "github.com/dsp2b/dsp2b-go/internal/api/blueprint"
	"github.com/dsp2b/dsp2b-go/internal/model/entity/blueprint_entity"
	"github.com/dsp2b/dsp2b-go/internal/repository/blueprint_repo"
	bp "github.com/dsp2b/dsp2b-go/pkg/blueprint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// fakeBlueprintRepo 只有一张蓝图；查不到时和真实仓库一样返回 nil, nil
type fakeBlueprintRepo struct {
	blueprint_repo.BlueprintRepo
	id   primitive.ObjectID
	code string
}

func (f *fakeBlueprintRepo) Find(_ context.Context, id primitive.ObjectID) (*blueprint_entity.Blueprint, error) {
	if id != f.id {
		return nil, nil
	}
	return &blueprint_entity.Blueprint{ID: id, Blueprint: f.code}, nil
}

func registerBlueprint(t *testing.T, code string) primitive.ObjectID {
	t.Helper()
	id := primitive.NewObjectID()
	old := blueprint_repo.Blueprint()
	blueprint_repo.RegisterBlueprint(&fakeBlueprintRepo{id: id, code: code})
	t.Cleanup(func() { blueprint_repo.RegisterBlueprint(old) })
	return id
}

func requireStatus(t *testing.T, err error, status int) {
	t.Helper()
	var e *httputils.Error
	require.True(t, errors.As(err, &e), "%v", err)
	assert.Equal(t, status, e.Status)
}

func TestReplaceBlueprint(t *testing.T) {
	id := registerBlueprint(t, encodeBuildings(t, []bp.Building{
		{ItemId: 2303, RecipeId: 5}, {ItemId: 2304, RecipeId: 5}, {ItemId: 2303}, {ItemId: 2201},
	}))
	var req api.ReplaceBlueprintRequest
	require.NoError(t, json.Unmarshal([]byte(`{
		"building": [{"source":{"item_id":2303},"target":{"item_id":2305}}, {"source":{"item_id":2304}}],
		"recipe": [{"source":{"id":5},"target":{"id":6}}]
	}`), &req))
	req.ID = id
	resp, err := Blueprint().ReplaceBlueprint(context.Background(), &req)
	require.NoError(t, err)
	b, err := bp.Decode(resp.Blueprint)
	require.NoError(t, err)
	got := make([][2]int16, 0, len(b.Buildings))
	for _, v := range b.Buildings {
		got = append(got, [2]int16{v.ItemId, v.RecipeId})
	}
	assert.Equal(t, [][2]int16{{2305, 6}, {2304, 6}, {2305, 0}, {2201, 0}}, got)
}

func TestReplaceBlueprint_NotFound(t *testing.T) {
	registerBlueprint(t, "")
	_, err := Blueprint().ReplaceBlueprint(context.Background(), &api.ReplaceBlueprintRequest{ID: primitive.NewObjectID()})
	requireStatus(t, err, http.StatusNotFound)
}

func TestReplaceBlueprint_InvalidItems(t *testing.T) {
	id := registerBlueprint(t, encodeBuildings(t, []bp.Building{{ItemId: 2303, RecipeId: 5}}))
	for name, body := range map[string]string{
		"建筑为 null":     `{"building":[null]}`,
		"配方为 null":     `{"recipe":[null]}`,
		"建筑缺 source":   `{"building":[{"target":{"item_id":2305}}]}`,
		"配方缺 source":   `{"recipe":[{"target":{"id":6}}]}`,
		"两端都缺":         `{"building":[{}]}`,
		"建筑目标超出 int16": `{"building":[{"source":{"item_id":2303},"target":{"item_id":67841}}]}`,
		"配方目标超出 int16": `{"recipe":[{"source":{"id":5},"target":{"id":32768}}]}`,
		"目标为 0":        `{"building":[{"source":{"item_id":2303},"target":{"id":1}}]}`,
		"目标为负数":        `{"recipe":[{"source":{"id":5},"target":{"id":-1}}]}`,
		"来源超出 int16":   `{"building":[{"source":{"item_id":67839},"target":{"item_id":2305}}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			var req api.ReplaceBlueprintRequest
			require.NoError(t, json.Unmarshal([]byte(body), &req))
			req.ID = id
			assert.NotPanics(t, func() {
				_, err := Blueprint().ReplaceBlueprint(context.Background(), &req)
				requireStatus(t, err, http.StatusBadRequest)
			})
		})
	}
}
