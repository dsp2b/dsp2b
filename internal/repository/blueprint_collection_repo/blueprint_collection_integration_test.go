package blueprint_collection_repo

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

func TestBlueprintCollectionRepoZipQueries(t *testing.T) {
	env := repositorytest.SetupMongo(t)
	ctx := env.Ctx
	repo := NewBlueprintCollection()
	coll := env.DB.Collection("blueprint_collection")

	collectionID := primitive.NewObjectID()
	otherCollectionID := primitive.NewObjectID()
	bpOld := primitive.NewObjectID()
	bpNew := primitive.NewObjectID()
	bpOther := primitive.NewObjectID()
	bpDeleted := primitive.NewObjectID()
	t0 := time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC)

	linkOld := primitive.NewObjectID()
	linkNew := primitive.NewObjectID()
	linkOther := primitive.NewObjectID()
	linkDeleted := primitive.NewObjectID()
	_, err := coll.InsertMany(ctx, []interface{}{
		bson.M{
			"_id": linkOld, "blueprint_id": bpOld, "collection_id": collectionID,
			"root_collection_id": collectionID, "status": consts.ACTIVE, "createtime": t0,
		},
		bson.M{
			"_id": linkNew, "blueprint_id": bpNew, "collection_id": collectionID,
			"root_collection_id": collectionID, "status": consts.ACTIVE, "createtime": t0.Add(time.Hour),
		},
		bson.M{
			"_id": linkOther, "blueprint_id": bpOther, "collection_id": otherCollectionID,
			"root_collection_id": otherCollectionID, "status": consts.ACTIVE, "createtime": t0.Add(2 * time.Hour),
		},
		bson.M{
			"_id": linkDeleted, "blueprint_id": bpDeleted, "collection_id": collectionID,
			"root_collection_id": collectionID, "status": consts.DELETE, "createtime": t0.Add(3 * time.Hour),
		},
	})
	require.NoError(t, err)

	list, err := repo.FindByCollection(ctx, collectionID)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, []primitive.ObjectID{linkNew, linkOld}, []primitive.ObjectID{list[0].ID, list[1].ID})
	assert.Equal(t, []primitive.ObjectID{bpNew, bpOld}, []primitive.ObjectID{list[0].BlueprintID, list[1].BlueprintID})

	got, err := repo.FindByCollectionBlueprint(ctx, collectionID, bpOld)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, linkOld, got.ID)
	assert.Equal(t, collectionID, got.RootCollectionID)

	got, err = repo.FindByCollectionBlueprint(ctx, collectionID, bpNew)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, linkNew, got.ID)

	got, err = repo.FindByCollectionBlueprint(ctx, collectionID, bpDeleted)
	require.NoError(t, err)
	assert.Nil(t, got)

	got, err = repo.FindByCollectionBlueprint(ctx, collectionID, primitive.NewObjectID())
	require.NoError(t, err)
	assert.Nil(t, got)

	got, err = repo.Find(ctx, linkNew)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, bpNew, got.BlueprintID)

	got, err = repo.Find(ctx, linkDeleted)
	require.NoError(t, err)
	assert.Nil(t, got)
}
