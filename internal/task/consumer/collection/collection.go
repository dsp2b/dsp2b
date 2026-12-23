package collection

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/dsp2b/dsp2b-go/internal/repository/blueprint_collection_repo"
	"github.com/dsp2b/dsp2b-go/internal/utils"

	"github.com/codfrm/cago/pkg/logger"
	api "github.com/dsp2b/dsp2b-go/internal/api/collection"
	"github.com/dsp2b/dsp2b-go/internal/repository/collection_repo"
	"github.com/dsp2b/dsp2b-go/internal/service/collection_svc"
	"github.com/dsp2b/dsp2b-go/internal/storage"
	"github.com/dsp2b/dsp2b-go/internal/task/producer"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"
)

type Collection struct {
	lock sync.Mutex
}

func (c *Collection) Subscribe(ctx context.Context) error {
	if err := producer.SubscribeCollectionUpdate(ctx, c.Update); err != nil {
		return err
	}
	return nil
}

func (c *Collection) Update(ctx context.Context, id, blueprint primitive.ObjectID, exist map[primitive.ObjectID]struct{}) error {
	c.lock.Lock()
	defer c.lock.Unlock()
	logger.Ctx(ctx).Info("collection update", zap.String("id", id.Hex()))
	// 如果有蓝图id, 则将root蓝图集记录一下
	if !blueprint.IsZero() {
		m, err := blueprint_collection_repo.BlueprintCollection().
			FindByCollectionBlueprint(ctx, id, blueprint)
		if err != nil {
			return err
		}
		if m != nil {
			root, err := utils.RootCollection(ctx, m.CollectionID)
			if err != nil {
				return err
			}
			m.RootCollectionID = root
			if err := blueprint_collection_repo.BlueprintCollection().Update(ctx, m); err != nil {
				return err
			}
		}
	}
	// 打包蓝图集zip文件上传到oss
	collection, err := collection_svc.Collection().Detail(ctx, &api.DetailRequest{
		ID: id,
	})
	if err != nil {
		if errors.Is(err, collection_svc.ErrNotFound) {
			logger.Ctx(ctx).Error("collection not found", zap.String("id", id.Hex()))
			return nil
		}
		return err
	}
	buf, err := c.pack(ctx, id, collection.Description)
	if err != nil {
		return err
	}
	filename := "blueprint/collection/" + collection.ID.Hex() +
		"/" + safeName(collection.Title) + ".zip"
	if err := storage.Default().PutObject(ctx, filename, bytes.NewReader(buf.Bytes()), int64(buf.Len())); err != nil {
		return err
	}
	// 更新蓝图集下载地址
	if err := collection_repo.Colletcion().UpdateDownloadFile(ctx, id, filename); err != nil {
		return err
	}
	logger.Ctx(ctx).Info("update collection download file success", zap.String("filename", filename))
	// 更新父蓝图集
	if !collection.ParentID.IsZero() {
		if _, ok := exist[collection.ParentID]; ok {
			// 存在闭环
			logger.Ctx(ctx).Error("collection update exist loop", zap.String("id", id.Hex()))
			return nil
		}
		exist[collection.ParentID] = struct{}{}
		if err := producer.PublishCollectionUpdate(ctx, collection.ParentID, primitive.NilObjectID, exist); err != nil {
			return err
		}
	}
	return nil
}

// pack 把蓝图集及其公开下级打包成 zip，description 写在包注释里
func (c *Collection) pack(ctx context.Context, id primitive.ObjectID, description string) (*bytes.Buffer, error) {
	buf := bytes.NewBuffer(nil)
	w := zip.NewWriter(buf)
	if err := w.SetComment(truncateUTF8(description, maxPackageComment)); err != nil {
		return nil, err
	}
	if err := c.writeZip(ctx, w, id, "", map[primitive.ObjectID]struct{}{
		id: {},
	}, map[primitive.ObjectID]struct{}{}); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf, nil
}

func (c *Collection) writeZip(ctx context.Context, w *zip.Writer, id primitive.ObjectID,
	pathname string, subCollectionMap map[primitive.ObjectID]struct{},
	seenBlueprint map[primitive.ObjectID]struct{}) error {
	// 查询蓝图子集
	subCollection, err := collection_svc.Collection().DownloadSubCollection(ctx, id)
	if err != nil {
		return err
	}
	// 查询蓝图
	blueprint, err := collection_svc.Collection().DownloadCollectionBlueprint(ctx, id)
	if err != nil {
		return err
	}
	usedNames := make(map[string]struct{})
	for _, v := range blueprint {
		if _, ok := seenBlueprint[v.ID]; ok {
			continue
		}
		seenBlueprint[v.ID] = struct{}{}
		name := uniqueName(usedNames, safeName(v.Title), ".txt")
		fh := &zip.FileHeader{
			Name:     path.Join(pathname, name),
			Comment:  truncateUTF8(v.Description, maxEntryComment),
			Method:   zip.Deflate,
			Modified: time.Unix(v.Updatetime, 0),
		}
		f, err := w.CreateHeader(fh)
		if err != nil {
			return err
		}
		_, err = f.Write([]byte(v.Blueprint))
		if err != nil {
			return err
		}
	}
	// 遍历子集
	for _, v := range subCollection {
		if _, ok := subCollectionMap[v.ID]; ok {
			continue
		}
		subCollectionMap[v.ID] = struct{}{}
		dirName := uniqueName(usedNames, safeName(v.Title), "")
		err := c.writeZip(ctx, w, v.ID, path.Join(pathname, dirName), subCollectionMap, seenBlueprint)
		if err != nil {
			return err
		}
	}
	return nil
}

const (
	maxPackageComment = 3000
	// zip 用 2 字节记录注释长度，超出时 archive/zip 不报错，但写出的整个包无法打开
	maxEntryComment = 65535
)

// truncateUTF8 截到不超过 limit 字节，且不把一个字符切成两半
func truncateUTF8(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}

// safeName 去掉路径分隔符并避免 "." 和 ".."，防止标题逃出所在目录
func safeName(title string) string {
	var b strings.Builder
	for _, r := range title {
		switch {
		case r == '/' || r == '\\' || r == 0 || r < 0x20 || r == 0x7f:
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	name := strings.TrimSpace(b.String())
	if name == "" || name == "." || name == ".." {
		return "_"
	}
	return name
}

func uniqueName(used map[string]struct{}, base, ext string) string {
	name := base + ext
	if _, ok := used[name]; !ok {
		used[name] = struct{}{}
		return name
	}
	for i := 2; ; i++ {
		name = fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, ok := used[name]; !ok {
			used[name] = struct{}{}
			return name
		}
	}
}
