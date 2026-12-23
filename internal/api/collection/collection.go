package collection

import (
	"github.com/codfrm/cago/server/mux"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Collection struct {
	ID          primitive.ObjectID `json:"id"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
}

// DetailRequest 查询蓝图集详情，只供打包下载文件时内部调用，没有对外接口
type DetailRequest struct {
	ID primitive.ObjectID
}

type DetailResponse struct {
	ID          primitive.ObjectID `json:"id"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	ParentID    primitive.ObjectID `json:"parent_id"`
}

// UpdateNotifyRequest 更新通知
type UpdateNotifyRequest struct {
	mux.Meta    `path:"/collection/:id/notify" method:"POST"`
	ID          primitive.ObjectID `uri:"id"`
	BlueprintID primitive.ObjectID `json:"blueprint_id"`
}

type UpdateNotifyResponse struct {
}
