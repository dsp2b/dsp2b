package resource_svc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"regexp"

	"github.com/codfrm/cago/pkg/logger"
	"github.com/codfrm/cago/pkg/utils/httputils"
	api "github.com/dsp2b/dsp2b-go/internal/api/resource"
	"github.com/dsp2b/dsp2b-go/internal/pkg/limiter"
	"github.com/dsp2b/dsp2b-go/internal/storage"
	"github.com/nfnt/resize"
	"go.uber.org/zap"
)

const (
	// 缩略图固定一种尺寸：卡片是 3:2，最宽约 290 像素，高分屏上也够清楚。
	// 不按请求里的宽高生成，否则换着尺寸请求就能写满磁盘
	thumbnailWidth  = 480
	thumbnailHeight = 320
	// 解码后每像素最多占 8 字节，8K 截图（3300 万像素）约 265 MB；再大的不处理
	maxImagePixels = 35_000_000
)

// 只处理用户上传的蓝图截图，不给缩略图再生成缩略图
var uploadPath = regexp.MustCompile(`(?i)^/blueprint/([\w-]+\.(?:png|jpe?g|gif))$`)

type ImageSvc interface {
	// ImageThumbnail 缩略图
	ImageThumbnail(ctx context.Context, req *api.ImageThumbnailRequest) (*api.ImageThumbnailResponse, error)
}

type imageSvc struct {
	store func() *storage.Store
	// 解码大图很占内存，一次只生成一张；生成过的直接读文件，不用排队
	slots limiter.Slots
}

var defaultImage = &imageSvc{store: storage.Default, slots: make(limiter.Slots, 1)}

func Image() ImageSvc {
	return defaultImage
}

// ImageThumbnail 缩略图。没法生成时跳转到原图
func (i *imageSvc) ImageThumbnail(ctx context.Context, req *api.ImageThumbnailRequest) (*api.ImageThumbnailResponse, error) {
	match := uploadPath.FindStringSubmatch(req.Path)
	if match == nil {
		return nil, httputils.NewNotFoundError(-1, "图片不存在")
	}
	original := "images/blueprint/" + match[1]
	thumbnail := fmt.Sprintf("images/blueprint/thumbnail/%s.%dx%d.jpg", match[1], thumbnailWidth, thumbnailHeight)

	if data, err := i.read(ctx, thumbnail); err == nil {
		return &api.ImageThumbnailResponse{Bytes: data}, nil
	} else if !errors.Is(err, storage.ErrNotFound) {
		return nil, err
	}
	release, err := i.slots.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	// 排队期间别的请求可能已经生成好了
	if data, err := i.read(ctx, thumbnail); err == nil {
		return &api.ImageThumbnailResponse{Bytes: data}, nil
	}

	src, err := i.store().GetObject(ctx, original)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, httputils.NewNotFoundError(-1, "图片不存在")
	} else if err != nil {
		return nil, err
	}
	defer src.Close()
	data, err := makeThumbnail(src)
	if err != nil {
		logger.Ctx(ctx).Warn("make thumbnail failed", zap.String("path", original), zap.Error(err))
		return &api.ImageThumbnailResponse{Redirect: "/dsp2b/" + original}, nil
	}
	if err := i.store().PutObject(ctx, thumbnail, bytes.NewReader(data), int64(len(data))); err != nil {
		return nil, err
	}
	return &api.ImageThumbnailResponse{Bytes: data}, nil
}

func (i *imageSvc) read(ctx context.Context, key string) ([]byte, error) {
	f, err := i.store().GetObject(ctx, key)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// makeThumbnail 从中间裁出目标比例再缩小，不放大小图
func makeThumbnail(src io.ReadSeeker) ([]byte, error) {
	config, _, err := image.DecodeConfig(src)
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxImagePixels/config.Height {
		return nil, fmt.Errorf("unsupported image size %dx%d", config.Width, config.Height)
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(src)
	if err != nil {
		return nil, err
	}
	sub, ok := img.(interface {
		SubImage(r image.Rectangle) image.Image
	})
	if !ok {
		return nil, fmt.Errorf("unsupported image type %T", img)
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w*thumbnailHeight > h*thumbnailWidth {
		w = max(1, h*thumbnailWidth/thumbnailHeight)
	} else {
		h = max(1, w*thumbnailHeight/thumbnailWidth)
	}
	corner := bounds.Min.Add(image.Pt((bounds.Dx()-w)/2, (bounds.Dy()-h)/2))
	img = sub.SubImage(image.Rectangle{Min: corner, Max: corner.Add(image.Pt(w, h))})
	if w > thumbnailWidth {
		img = resize.Resize(thumbnailWidth, thumbnailHeight, img, resize.Lanczos3)
	}
	buf := bytes.NewBuffer(nil)
	if err := jpeg.Encode(buf, img, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
