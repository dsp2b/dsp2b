package collection_ctr

import (
	"context"

	api "github.com/dsp2b/dsp2b-go/internal/api/collection"
	"github.com/dsp2b/dsp2b-go/internal/service/collection_svc"
)

type Collection struct {
}

func NewCollection() *Collection {
	return &Collection{}
}

// UpdateNotify 更新通知
func (c *Collection) UpdateNotify(ctx context.Context, req *api.UpdateNotifyRequest) (*api.UpdateNotifyResponse, error) {
	return collection_svc.Collection().UpdateNotify(ctx, req)
}
