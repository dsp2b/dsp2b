package resource_ctr

import (
	"net/http"

	"github.com/codfrm/cago/pkg/utils/httputils"
	api "github.com/dsp2b/dsp2b-go/internal/api/resource"
	"github.com/dsp2b/dsp2b-go/internal/service/resource_svc"
	"github.com/gin-gonic/gin"
)

type Image struct {
}

func NewImage() *Image {
	return &Image{}
}

// ImageThumbnail 缩略图
func (i *Image) ImageThumbnail() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// 地址里的宽高只为兼容旧地址，缩略图固定一种尺寸
		req := &api.ImageThumbnailRequest{
			Path: ctx.Param("path"),
		}
		resp, err := resource_svc.Image().ImageThumbnail(ctx, req)
		if err != nil {
			httputils.HandleResp(ctx, err)
			return
		}
		if resp.Redirect != "" {
			ctx.Redirect(http.StatusFound, resp.Redirect)
			return
		}
		// 原图地址带 uuid，内容不变，可长期缓存
		ctx.Header("Cache-Control", "public, max-age=31536000, immutable")
		ctx.Data(http.StatusOK, "image/jpeg", resp.Bytes)
	}
}
