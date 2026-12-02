package migrations

import (
	"context"
	"encoding/json"

	"github.com/codfrm/cago/database/migrate/mongomigrate"
	"github.com/codfrm/cago/database/mongo"
	"github.com/codfrm/cago/pkg/logger"
	"github.com/dsp2b/dsp2b-go/internal/model/entity/blueprint_entity"
	"github.com/dsp2b/dsp2b-go/pkg/utils"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"
)

func normalizeBuildingsIconPath(raw string) (string, bool, error) {
	var buildings []*blueprint_entity.Buildings
	if err := json.Unmarshal([]byte(raw), &buildings); err != nil {
		return "", false, err
	}
	changed := false
	for _, b := range buildings {
		normalized := utils.NormalizeIconPath(b.IconPath)
		if normalized != b.IconPath {
			b.IconPath = normalized
			changed = true
		}
	}
	if !changed {
		return raw, false, nil
	}
	data, err := json.Marshal(buildings)
	if err != nil {
		return "", false, err
	}
	return string(data), true, nil
}

func T20261202() *mongomigrate.Migration {
	return &mongomigrate.Migration{
		ID: "20261202",
		Migrate: func(ctx context.Context, db *mongo.Client) error {
			coll := db.Database(ctx).Collection((&blueprint_entity.Blueprint{}).CollectionName())
			cur, err := coll.Find(bson.M{
				"buildings": bson.M{"$regex": "Icons/"},
			}, options.Find().SetProjection(bson.M{"_id": 1, "buildings": 1}))
			if err != nil {
				return err
			}
			defer func() {
				_ = cur.Close(ctx)
			}()
			for cur.Next(ctx) {
				var doc struct {
					ID        primitive.ObjectID `bson:"_id"`
					Buildings string             `bson:"buildings"`
				}
				if err := cur.Decode(&doc); err != nil {
					return err
				}
				normalized, changed, err := normalizeBuildingsIconPath(doc.Buildings)
				if err != nil {
					return err
				}
				if !changed {
					continue
				}
				if _, err := coll.UpdateOne(bson.M{"_id": doc.ID}, bson.M{
					"$set": bson.M{"buildings": normalized},
				}); err != nil {
					return err
				}
				logger.Ctx(ctx).Info("修复蓝图建筑图标路径成功", zap.String("id", doc.ID.Hex()))
			}
			return cur.Err()
		},
		Rollback: func(ctx context.Context, db *mongo.Client) error {
			return nil
		},
	}
}
