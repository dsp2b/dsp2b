package collection_svc

import (
	"context"
	"errors"
	"sort"

	"github.com/codfrm/cago/pkg/logger"
	"github.com/dsp2b/dsp2b-go/internal/repository/blueprint_collection_repo"
	"github.com/dsp2b/dsp2b-go/internal/repository/blueprint_repo"
	"github.com/dsp2b/dsp2b-go/internal/repository/collection_repo"
	"github.com/dsp2b/dsp2b-go/internal/task/producer"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"

	api "github.com/dsp2b/dsp2b-go/internal/api/collection"
)

type CollectionSvc interface {
	// SubCollection 查询子蓝图集
	SubCollection(ctx context.Context, req *api.SubCollectionRequest) (*api.SubCollectionResponse, error)
	// GetCollectionBlueprint 查询蓝图
	GetCollectionBlueprint(ctx context.Context, req *api.GetCollectionBlueprintRequest) (*api.GetCollectionBlueprintResponse, error)
	// DownloadSubCollection 查询下载包包含的公开子蓝图集
	DownloadSubCollection(ctx context.Context, id primitive.ObjectID) ([]api.Collection, error)
	// DownloadCollectionBlueprint 查询下载包包含的蓝图
	DownloadCollectionBlueprint(ctx context.Context, id primitive.ObjectID) ([]DownloadBlueprint, error)
	// Detail 获取蓝图集详情
	Detail(ctx context.Context, req *api.DetailRequest) (*api.DetailResponse, error)
	// UpdateNotify 更新通知
	UpdateNotify(ctx context.Context, req *api.UpdateNotifyRequest) (*api.UpdateNotifyResponse, error)
}

type collectionSvc struct {
}

var defaultCollection = &collectionSvc{}

func Collection() CollectionSvc {
	return defaultCollection
}

// SubCollection 查询子蓝图集
func (c *collectionSvc) SubCollection(ctx context.Context, req *api.SubCollectionRequest) (*api.SubCollectionResponse, error) {
	list, err := collection_repo.Colletcion().FindByParent(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	resp := &api.SubCollectionResponse{
		Collection: make([]api.Collection, 0),
	}
	for _, v := range list {
		resp.Collection = append(resp.Collection, api.Collection{
			ID:          v.ID,
			Title:       v.Title,
			Description: v.Description,
		})
	}
	return resp, nil
}

// GetCollectionBlueprint 查询蓝图
func (c *collectionSvc) GetCollectionBlueprint(ctx context.Context, req *api.GetCollectionBlueprintRequest) (*api.GetCollectionBlueprintResponse, error) {
	list, err := blueprint_collection_repo.BlueprintCollection().FindByCollection(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	resp := &api.GetCollectionBlueprintResponse{
		Blueprint: make([]api.GetCollectionBlueprintItem, 0),
	}
	for _, v := range list {
		blueprint, err := blueprint_repo.Blueprint().Find(ctx, v.BlueprintID)
		if err != nil {
			return nil, err
		}
		resp.Blueprint = append(resp.Blueprint, api.GetCollectionBlueprintItem{
			Title:       blueprint.Title,
			Description: blueprint.Description,
			Blueprint:   blueprint.Blueprint,
			Createtime:  blueprint.Createtime.Unix(),
			Updatetime:  blueprint.Updatetime.Unix(),
		})
	}
	return resp, nil
}

type DownloadBlueprint struct {
	ID          primitive.ObjectID
	Title       string
	Description string
	Blueprint   string
	Updatetime  int64
}

// DownloadSubCollection 只返回公开子蓝图集，私有下级及其子树不进入下载包
func (c *collectionSvc) DownloadSubCollection(ctx context.Context, id primitive.ObjectID) ([]api.Collection, error) {
	list, err := collection_repo.Colletcion().FindPublicByParent(ctx, id)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(list, func(i, j int) bool {
		if !list[i].Createtime.Equal(list[j].Createtime) {
			return list[i].Createtime.Before(list[j].Createtime)
		}
		return list[i].ID.Hex() < list[j].ID.Hex()
	})
	resp := make([]api.Collection, 0, len(list))
	for _, v := range list {
		resp = append(resp, api.Collection{
			ID:          v.ID,
			Title:       v.Title,
			Description: v.Description,
		})
	}
	return resp, nil
}

func (c *collectionSvc) DownloadCollectionBlueprint(ctx context.Context, id primitive.ObjectID) ([]DownloadBlueprint, error) {
	list, err := blueprint_collection_repo.BlueprintCollection().FindByCollection(ctx, id)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(list, func(i, j int) bool {
		if !list[i].Createtime.Equal(list[j].Createtime) {
			return list[i].Createtime.Before(list[j].Createtime)
		}
		return list[i].ID.Hex() < list[j].ID.Hex()
	})
	resp := make([]DownloadBlueprint, 0, len(list))
	for _, v := range list {
		blueprint, err := blueprint_repo.Blueprint().Find(ctx, v.BlueprintID)
		if err != nil {
			return nil, err
		}
		if blueprint == nil {
			// 蓝图在查询期间被删除或存在孤立关联时跳过，避免整包下载生成失败
			logger.Ctx(ctx).Warn("skip missing blueprint in collection download",
				zap.String("collection_id", id.Hex()),
				zap.String("blueprint_id", v.BlueprintID.Hex()),
			)
			continue
		}
		resp = append(resp, DownloadBlueprint{
			ID:          blueprint.ID,
			Title:       blueprint.Title,
			Description: blueprint.Description,
			Blueprint:   blueprint.Blueprint,
			Updatetime:  blueprint.Updatetime.Unix(),
		})
	}
	return resp, nil
}

var (
	ErrNotFound = errors.New("collection not found")
)

// Detail 获取蓝图集详情
func (c *collectionSvc) Detail(ctx context.Context, req *api.DetailRequest) (*api.DetailResponse, error) {
	collection, err := collection_repo.Colletcion().Find(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if collection == nil {
		return nil, ErrNotFound
	}
	return &api.DetailResponse{
		ID:          collection.ID,
		Title:       collection.Title,
		Description: collection.Description,
		ParentID:    collection.ParentID,
	}, nil
}

// UpdateNotify 更新通知
func (c *collectionSvc) UpdateNotify(ctx context.Context, req *api.UpdateNotifyRequest) (*api.UpdateNotifyResponse, error) {
	if err := producer.PublishCollectionUpdate(ctx, req.ID, req.BlueprintID, map[primitive.ObjectID]struct{}{
		req.ID: {},
	}); err != nil {
		return nil, err
	}
	return &api.UpdateNotifyResponse{}, nil
}
