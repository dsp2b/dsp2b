package collection_repo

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

func mustObjectID(t *testing.T, hex string) primitive.ObjectID {
	t.Helper()
	id, err := primitive.ObjectIDFromHex(hex)
	require.NoError(t, err)
	return id
}

func TestCollectionRepoFindPublicByParent(t *testing.T) {
	env := repositorytest.SetupMongo(t)
	ctx := env.Ctx
	repo := NewColletcion()
	coll := env.DB.Collection("collection")

	parent := mustObjectID(t, "650000000000000000000000")
	otherParent := mustObjectID(t, "650000000000000000000001")
	early := mustObjectID(t, "6500000000000000000000ff")
	tieA := mustObjectID(t, "650000000000000000000010")
	tieB := mustObjectID(t, "650000000000000000000020")
	late := mustObjectID(t, "650000000000000000000002")
	private := mustObjectID(t, "650000000000000000000030")
	deleted := mustObjectID(t, "650000000000000000000040")
	other := mustObjectID(t, "650000000000000000000050")
	noPublic := mustObjectID(t, "650000000000000000000060")

	t0 := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	docs := []interface{}{
		bson.M{"_id": late, "title": "Late", "parent_id": parent, "status": consts.ACTIVE, "public": 1, "createtime": t0.Add(time.Hour)},
		bson.M{"_id": tieB, "title": "TieB", "parent_id": parent, "status": consts.ACTIVE, "public": 1, "createtime": t0},
		bson.M{"_id": tieA, "title": "TieA", "parent_id": parent, "status": consts.ACTIVE, "public": 1, "createtime": t0},
		bson.M{"_id": early, "title": "Early", "parent_id": parent, "status": consts.ACTIVE, "public": 1, "createtime": t0.Add(-time.Hour)},
		bson.M{"_id": private, "title": "Private", "parent_id": parent, "status": consts.ACTIVE, "public": 2, "createtime": t0.Add(-2 * time.Hour)},
		bson.M{"_id": deleted, "title": "Deleted", "parent_id": parent, "status": consts.DELETE, "public": 1, "createtime": t0.Add(-3 * time.Hour)},
		bson.M{"_id": other, "title": "Other", "parent_id": otherParent, "status": consts.ACTIVE, "public": 1, "createtime": t0.Add(-4 * time.Hour)},
		bson.M{"_id": noPublic, "title": "NoPublic", "parent_id": parent, "status": consts.ACTIVE, "createtime": t0.Add(-5 * time.Hour)},
	}
	_, err := coll.InsertMany(ctx, docs)
	require.NoError(t, err)

	got, err := repo.FindPublicByParent(ctx, parent)
	require.NoError(t, err)
	require.Len(t, got, 4)
	assert.Equal(t, []primitive.ObjectID{early, tieA, tieB, late}, []primitive.ObjectID{
		got[0].ID, got[1].ID, got[2].ID, got[3].ID,
	})
	assert.Equal(t, []string{"Early", "TieA", "TieB", "Late"}, []string{
		got[0].Title, got[1].Title, got[2].Title, got[3].Title,
	})
	assert.True(t, got[1].Createtime.Equal(t0))
	assert.True(t, got[2].Createtime.Equal(t0))
	for _, c := range got {
		assert.Equal(t, parent, c.ParentID)
		assert.Equal(t, int8(consts.ACTIVE), c.Status)
	}
}

func TestCollectionRepoZipPathQueries(t *testing.T) {
	env := repositorytest.SetupMongo(t)
	ctx := env.Ctx
	repo := NewColletcion()
	coll := env.DB.Collection("collection")

	root := primitive.NewObjectID()
	active := primitive.NewObjectID()
	deleted := primitive.NewObjectID()
	childPublic := primitive.NewObjectID()
	childPrivate := primitive.NewObjectID()
	childDeleted := primitive.NewObjectID()
	t0 := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

	_, err := coll.InsertMany(ctx, []interface{}{
		bson.M{"_id": root, "title": "Root", "parent_id": primitive.NilObjectID, "status": consts.ACTIVE, "public": 1, "createtime": t0},
		bson.M{"_id": active, "title": "Active", "parent_id": root, "status": consts.ACTIVE, "public": 1, "createtime": t0, "download_file": ""},
		bson.M{"_id": deleted, "title": "Deleted", "parent_id": root, "status": consts.DELETE, "public": 1, "createtime": t0},
		bson.M{"_id": childPublic, "title": "ChildPublic", "parent_id": active, "status": consts.ACTIVE, "public": 1, "createtime": t0},
		bson.M{"_id": childPrivate, "title": "ChildPrivate", "parent_id": active, "status": consts.ACTIVE, "public": 2, "createtime": t0},
		bson.M{"_id": childDeleted, "title": "ChildDeleted", "parent_id": active, "status": consts.DELETE, "public": 1, "createtime": t0},
	})
	require.NoError(t, err)

	got, err := repo.Find(ctx, active)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "Active", got.Title)
	assert.Equal(t, root, got.ParentID)

	got, err = repo.Find(ctx, deleted)
	require.NoError(t, err)
	assert.Nil(t, got)

	got, err = repo.Find(ctx, primitive.NewObjectID())
	require.NoError(t, err)
	assert.Nil(t, got)

	children, err := repo.FindByParent(ctx, active)
	require.NoError(t, err)
	require.Len(t, children, 2)
	childIDs := map[primitive.ObjectID]bool{}
	for _, c := range children {
		childIDs[c.ID] = true
	}
	assert.True(t, childIDs[childPublic])
	assert.True(t, childIDs[childPrivate])
	assert.False(t, childIDs[childDeleted])

	filename := "blueprint/collection/" + active.Hex() + "/Active.zip"
	require.NoError(t, repo.UpdateDownloadFile(ctx, active, filename))
	var updated struct {
		DownloadFile string `bson:"download_file"`
	}
	require.NoError(t, coll.FindOne(ctx, bson.M{"_id": active}).Decode(&updated))
	assert.Equal(t, filename, updated.DownloadFile)

	require.NoError(t, repo.UpdateDownloadFile(ctx, deleted, "should-not-write.zip"))
	var deletedDoc struct {
		DownloadFile string `bson:"download_file"`
	}
	require.NoError(t, coll.FindOne(ctx, bson.M{"_id": deleted}).Decode(&deletedDoc))
	assert.Equal(t, "", deletedDoc.DownloadFile)
}
