package resource_svc

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/codfrm/cago/pkg/utils/httputils"
	api "github.com/dsp2b/dsp2b-go/internal/api/resource"
	"github.com/dsp2b/dsp2b-go/internal/pkg/limiter"
	"github.com/dsp2b/dsp2b-go/internal/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// striped 左右各 1/4 是红色，中间是绿色
func striped(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{R: 255, A: 255}
			if x >= w/4 && x < w-w/4 {
				c = color.NRGBA{G: 255, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	buf := bytes.NewBuffer(nil)
	require.NoError(t, png.Encode(buf, img))
	return buf.Bytes()
}

func newTestSvc(t *testing.T, files map[string][]byte) (*imageSvc, string) {
	t.Helper()
	root := t.TempDir()
	store := storage.New(root, "dsp2b")
	for name, data := range files {
		require.NoError(t, store.PutObject(context.Background(), "images/blueprint/"+name, bytes.NewReader(data), int64(len(data))))
	}
	return &imageSvc{store: func() *storage.Store { return store }, slots: make(limiter.Slots, 1)},
		filepath.Join(root, "dsp2b/images/blueprint")
}

func TestImageThumbnail(t *testing.T) {
	svc, dir := newTestSvc(t, map[string][]byte{"wide.png": striped(t, 1920, 640), "small.png": striped(t, 100, 100)})
	get := func(path string, w, h uint) image.Image {
		resp, err := svc.ImageThumbnail(context.Background(), &api.ImageThumbnailRequest{Path: path, Width: w, Height: h})
		require.NoError(t, err)
		img, err := jpeg.Decode(bytes.NewReader(resp.Bytes))
		require.NoError(t, err)
		return img
	}
	img := get("/blueprint/wide.png", 480, 320)
	assert.Equal(t, image.Pt(480, 320), img.Bounds().Size())
	// 从中间裁：两侧的红色都在裁掉的部分里
	for _, x := range []int{2, 240, 477} {
		r, g, _, _ := img.At(x, 160).RGBA()
		assert.True(t, g > 0xc000 && r < 0x4000, "x=%d", x)
	}
	assert.Equal(t, image.Pt(100, 66), get("/blueprint/small.png", 480, 320).Bounds().Size(), "小图只裁不放大")

	// 换尺寸请求不会多生成文件；生成过的不再读原图
	require.NoError(t, os.Remove(filepath.Join(dir, "wide.png")))
	assert.Equal(t, image.Pt(480, 320), get("/blueprint/wide.png", 111, 222).Bounds().Size())
	files, err := os.ReadDir(filepath.Join(dir, "thumbnail"))
	require.NoError(t, err)
	assert.Len(t, files, 2)
	assert.Empty(t, svc.slots)
}

func TestImageThumbnail_Unsupported(t *testing.T) {
	// 只改文件头里声明的尺寸：几百字节的文件声称有 100 亿像素
	bomb := striped(t, 10, 10)
	binary.BigEndian.PutUint32(bomb[16:], 100000)
	binary.BigEndian.PutUint32(bomb[20:], 100000)
	binary.BigEndian.PutUint32(bomb[29:], crc32.ChecksumIEEE(bomb[12:29]))
	svc, dir := newTestSvc(t, map[string][]byte{"bomb.png": bomb, "text.jpg": []byte("not an image")})
	for _, name := range []string{"bomb.png", "text.jpg"} {
		resp, err := svc.ImageThumbnail(context.Background(), &api.ImageThumbnailRequest{Path: "/blueprint/" + name})
		require.NoError(t, err)
		assert.Equal(t, "/dsp2b/images/blueprint/"+name, resp.Redirect)
	}
	for _, path := range []string{"/blueprint/missing.png", "/blueprint/thumbnail/a.png", "/blueprint/../avatar/a.png", "/avatar/a.png", ""} {
		_, err := svc.ImageThumbnail(context.Background(), &api.ImageThumbnailRequest{Path: path})
		var e *httputils.Error
		require.True(t, errors.As(err, &e), path)
		assert.Equal(t, http.StatusNotFound, e.Status, path)
	}
	_, err := os.Stat(filepath.Join(dir, "thumbnail"))
	assert.True(t, os.IsNotExist(err))
	assert.Empty(t, svc.slots)
}
