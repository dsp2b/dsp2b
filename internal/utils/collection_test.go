package utils

import (
	"context"
	"testing"

	"github.com/dsp2b/dsp2b-go/internal/model/entity/collection_entity"
	"github.com/dsp2b/dsp2b-go/internal/repository/collection_repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// fakeRepo id → 父级 id；查不到时和真实仓库一样返回 nil, nil
type fakeRepo struct {
	collection_repo.ColletcionRepo
	parents map[primitive.ObjectID]primitive.ObjectID
}

func (f *fakeRepo) Find(_ context.Context, id primitive.ObjectID) (*collection_entity.Collection, error) {
	parent, ok := f.parents[id]
	if !ok {
		return nil, nil
	}
	return &collection_entity.Collection{ID: id, ParentID: parent}, nil
}

func TestRootCollection(t *testing.T) {
	root, mid, leaf := primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID()
	orphan, deleted := primitive.NewObjectID(), primitive.NewObjectID()
	loopA, loopB := primitive.NewObjectID(), primitive.NewObjectID()
	old := collection_repo.Colletcion()
	t.Cleanup(func() { collection_repo.RegisterColletcion(old) })
	collection_repo.RegisterColletcion(&fakeRepo{parents: map[primitive.ObjectID]primitive.ObjectID{
		root: primitive.NilObjectID, mid: root, leaf: mid,
		orphan: deleted,
		loopA:  loopB, loopB: loopA,
	}})
	for name, c := range map[string]struct{ id, want primitive.ObjectID }{
		"自己就是根":        {root, root},
		"逐级向上":         {leaf, root},
		"上级已删除时以自己为根":  {orphan, orphan},
		"蓝图集本身已删除":     {deleted, primitive.NilObjectID},
		"上下级成环时没有根蓝图集": {loopA, primitive.NilObjectID},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := RootCollection(context.Background(), c.id)
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}
