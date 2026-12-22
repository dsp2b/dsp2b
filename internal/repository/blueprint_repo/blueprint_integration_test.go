package blueprint_repo

import (
	"testing"
	"time"

	"github.com/codfrm/cago/pkg/consts"
	"github.com/dsp2b/dsp2b-go/internal/repository/repositorytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestBlueprintRepoFind(t *testing.T) {
	env := repositorytest.SetupMongo(t)
	ctx := env.Ctx
	repo := NewBlueprint()
	coll := env.DB.Collection("blueprint")

	active := primitive.NewObjectID()
	deleted := primitive.NewObjectID()
	userID := primitive.NewObjectID()
	t0 := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	_, err := coll.InsertMany(ctx, []interface{}{
		bson.M{
			"_id": active, "user_id": userID, "title": "Active", "description": "desc",
			"blueprint": "BLUEPRINT:content", "status": consts.ACTIVE,
			"createtime": t0, "updatetime": t0.Add(time.Hour),
		},
		bson.M{
			"_id": deleted, "title": "Deleted", "blueprint": "deleted",
			"status": consts.DELETE, "createtime": t0, "updatetime": t0,
		},
	})
	require.NoError(t, err)

	got, err := repo.Find(ctx, active)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "Active", got.Title)
	assert.Equal(t, "desc", got.Description)
	assert.Equal(t, "BLUEPRINT:content", got.Blueprint)
	assert.Equal(t, userID, got.UserID)
	assert.True(t, got.Updatetime.Equal(t0.Add(time.Hour)))

	got, err = repo.Find(ctx, deleted)
	require.NoError(t, err)
	assert.Nil(t, got)

	got, err = repo.Find(ctx, primitive.NewObjectID())
	require.NoError(t, err)
	assert.Nil(t, got)
}
