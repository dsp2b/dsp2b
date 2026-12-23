package collection_repo

import (
	"context"

	"github.com/codfrm/cago/database/mongo"
	"github.com/codfrm/cago/pkg/consts"
	"github.com/dsp2b/dsp2b-go/internal/model/entity/collection_entity"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type ColletcionRepo interface {
	Find(ctx context.Context, id primitive.ObjectID) (*collection_entity.Collection, error)
	FindPublicByParent(ctx context.Context, id primitive.ObjectID) ([]*collection_entity.Collection, error)
	UpdateDownloadFile(ctx context.Context, id primitive.ObjectID, downloadFile string) error
}

var defaultColletcion ColletcionRepo

func Colletcion() ColletcionRepo {
	return defaultColletcion
}

func RegisterColletcion(i ColletcionRepo) {
	defaultColletcion = i
}

type colletcionRepo struct {
}

func NewColletcion() ColletcionRepo {
	return &colletcionRepo{}
}

func (u *colletcionRepo) Find(ctx context.Context, id primitive.ObjectID) (*collection_entity.Collection, error) {
	colletcion := &collection_entity.Collection{}
	err := mongo.Ctx(ctx).Collection(colletcion.CollectionName()).FindOne(bson.M{
		"_id":    id,
		"status": consts.ACTIVE,
	}).Decode(colletcion)
	if err != nil {
		if mongo.IsNoDocuments(err) {
			return nil, nil
		}
		return nil, err
	}
	return colletcion, nil
}

func (u *colletcionRepo) FindPublicByParent(ctx context.Context, id primitive.ObjectID) ([]*collection_entity.Collection, error) {
	collection := collection_entity.Collection{}
	filter := bson.M{
		"status":    consts.ACTIVE,
		"parent_id": id,
		"public":    1,
	}
	findOptions := options.Find()
	findOptions.SetSort(bson.D{{Key: "createtime", Value: 1}, {Key: "_id", Value: 1}})
	curs, err := mongo.Ctx(ctx).Collection(collection.CollectionName()).Find(filter, findOptions)
	if err != nil {
		return nil, err
	}
	list := make([]*collection_entity.Collection, 0)
	if err = curs.All(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (u *colletcionRepo) UpdateDownloadFile(ctx context.Context, id primitive.ObjectID, downloadFile string) error {
	collection := collection_entity.Collection{}
	_, err := mongo.Ctx(ctx).Collection(collection.CollectionName()).UpdateOne(bson.M{
		"_id":    id,
		"status": consts.ACTIVE,
	}, bson.M{
		"$set": bson.M{
			"download_file": downloadFile,
		},
	})
	return err
}
