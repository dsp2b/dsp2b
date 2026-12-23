package collection

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/codfrm/cago/pkg/consts"
	"github.com/codfrm/cago/pkg/utils/httputils"
	blueprint_collection_entity "github.com/dsp2b/dsp2b-go/internal/model/entity/blueprint_collection_entity"
	"github.com/dsp2b/dsp2b-go/internal/model/entity/blueprint_entity"
	"github.com/dsp2b/dsp2b-go/internal/model/entity/collection_entity"
	"github.com/dsp2b/dsp2b-go/internal/repository/blueprint_collection_repo"
	"github.com/dsp2b/dsp2b-go/internal/repository/blueprint_repo"
	"github.com/dsp2b/dsp2b-go/internal/repository/collection_repo"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type fakeCollectionRow struct {
	entity *collection_entity.Collection
	public int
}

type fakeCollectionRepo struct {
	rows      []fakeCollectionRow
	publicErr error
}

func (f *fakeCollectionRepo) Find(ctx context.Context, id primitive.ObjectID) (*collection_entity.Collection, error) {
	for _, r := range f.rows {
		if r.entity.ID == id {
			return r.entity, nil
		}
	}
	return nil, nil
}

func (f *fakeCollectionRepo) FindPage(ctx context.Context, page httputils.PageRequest) ([]*collection_entity.Collection, int64, error) {
	return nil, 0, nil
}

func (f *fakeCollectionRepo) Create(ctx context.Context, c *collection_entity.Collection) error {
	return nil
}

func (f *fakeCollectionRepo) Update(ctx context.Context, c *collection_entity.Collection) error {
	return nil
}

func (f *fakeCollectionRepo) Delete(ctx context.Context, id primitive.ObjectID) error {
	return nil
}

func (f *fakeCollectionRepo) FindByParent(ctx context.Context, id primitive.ObjectID) ([]*collection_entity.Collection, error) {
	out := make([]*collection_entity.Collection, 0)
	for _, r := range f.rows {
		if r.entity.ParentID == id && r.entity.Status == consts.ACTIVE {
			out = append(out, r.entity)
		}
	}
	return out, nil
}

func (f *fakeCollectionRepo) FindPublicByParent(ctx context.Context, id primitive.ObjectID) ([]*collection_entity.Collection, error) {
	if f.publicErr != nil {
		return nil, f.publicErr
	}
	out := make([]*collection_entity.Collection, 0)
	for _, r := range f.rows {
		if r.entity.ParentID == id && r.entity.Status == consts.ACTIVE && r.public == 1 {
			out = append(out, r.entity)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Createtime.Equal(out[j].Createtime) {
			return out[i].Createtime.Before(out[j].Createtime)
		}
		return out[i].ID.Hex() < out[j].ID.Hex()
	})
	return out, nil
}

func (f *fakeCollectionRepo) UpdateDownloadFile(ctx context.Context, id primitive.ObjectID, downloadFile string) error {
	return nil
}

type fakeBlueprintCollectionRepo struct {
	rows map[primitive.ObjectID][]*blueprint_collection_entity.BlueprintCollection
}

func (f *fakeBlueprintCollectionRepo) Find(ctx context.Context, id primitive.ObjectID) (*blueprint_collection_entity.BlueprintCollection, error) {
	return nil, nil
}

func (f *fakeBlueprintCollectionRepo) FindPage(ctx context.Context, page httputils.PageRequest) ([]*blueprint_collection_entity.BlueprintCollection, int64, error) {
	return nil, 0, nil
}

func (f *fakeBlueprintCollectionRepo) Create(ctx context.Context, bc *blueprint_collection_entity.BlueprintCollection) error {
	return nil
}

func (f *fakeBlueprintCollectionRepo) Update(ctx context.Context, bc *blueprint_collection_entity.BlueprintCollection) error {
	return nil
}

func (f *fakeBlueprintCollectionRepo) Delete(ctx context.Context, id primitive.ObjectID) error {
	return nil
}

func (f *fakeBlueprintCollectionRepo) FindByCollection(ctx context.Context, id primitive.ObjectID) ([]*blueprint_collection_entity.BlueprintCollection, error) {
	rows := f.rows[id]
	out := make([]*blueprint_collection_entity.BlueprintCollection, len(rows))
	copy(out, rows)
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Createtime.Equal(out[j].Createtime) {
			return out[i].Createtime.After(out[j].Createtime)
		}
		return out[i].ID.Hex() > out[j].ID.Hex()
	})
	return out, nil
}

func (f *fakeBlueprintCollectionRepo) FindByCollectionBlueprint(ctx context.Context, id, blueprint primitive.ObjectID) (*blueprint_collection_entity.BlueprintCollection, error) {
	return nil, nil
}

type fakeBlueprintRepo struct {
	rows map[primitive.ObjectID]*blueprint_entity.Blueprint
}

func (f *fakeBlueprintRepo) Find(ctx context.Context, id primitive.ObjectID) (*blueprint_entity.Blueprint, error) {
	return f.rows[id], nil
}

func (f *fakeBlueprintRepo) FindPage(ctx context.Context, page httputils.PageRequest) ([]*blueprint_entity.Blueprint, int64, error) {
	return nil, 0, nil
}

func (f *fakeBlueprintRepo) Create(ctx context.Context, b *blueprint_entity.Blueprint) error {
	return nil
}

func (f *fakeBlueprintRepo) Update(ctx context.Context, b *blueprint_entity.Blueprint) error {
	return nil
}

func (f *fakeBlueprintRepo) Delete(ctx context.Context, id primitive.ObjectID) error {
	return nil
}

type zipEntry struct {
	name    string
	content string
}

func runWriteZip(t *testing.T, cr *fakeCollectionRepo, bcr *fakeBlueprintCollectionRepo, br *fakeBlueprintRepo, root primitive.ObjectID) ([]zipEntry, error) {
	t.Helper()
	collection_repo.RegisterColletcion(cr)
	blueprint_collection_repo.RegisterBlueprintCollection(bcr)
	blueprint_repo.RegisterBlueprint(br)

	buf := bytes.NewBuffer(nil)
	w := zip.NewWriter(buf)
	err := (&Collection{}).writeZip(context.Background(), w, root, "", map[primitive.ObjectID]struct{}{root: {}}, map[primitive.ObjectID]struct{}{})
	if closeErr := w.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	entries := make([]zipEntry, 0, len(zr.File))
	for _, file := range zr.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", file.Name, err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read zip entry %s: %v", file.Name, err)
		}
		entries = append(entries, zipEntry{name: file.Name, content: string(data)})
	}
	return entries, nil
}

func testCollection(title string, parent primitive.ObjectID) *collection_entity.Collection {
	return &collection_entity.Collection{
		ID:         primitive.NewObjectID(),
		Title:      title,
		ParentID:   parent,
		Status:     consts.ACTIVE,
		Createtime: time.Now(),
		Updatetime: time.Unix(1700000000, 0),
	}
}

func linkBlueprint(t *testing.T, bcr *fakeBlueprintCollectionRepo, br *fakeBlueprintRepo, collectionID primitive.ObjectID, title, content string, at time.Time) primitive.ObjectID {
	t.Helper()
	b := &blueprint_entity.Blueprint{
		ID:         primitive.NewObjectID(),
		Title:      title,
		Blueprint:  content,
		Status:     consts.ACTIVE,
		Createtime: at,
		Updatetime: at,
	}
	br.rows[b.ID] = b
	bcr.rows[collectionID] = append(bcr.rows[collectionID], &blueprint_collection_entity.BlueprintCollection{
		ID:           primitive.NewObjectID(),
		BlueprintID:  b.ID,
		CollectionID: collectionID,
		Status:       consts.ACTIVE,
		Createtime:   at,
	})
	return b.ID
}

func TestWriteZipSkipsPrivateChildAndItsSubtree(t *testing.T) {
	now := time.Unix(1700000000, 0)
	root := testCollection("Root", primitive.NilObjectID)
	publicChild := testCollection("Public", root.ID)
	parentPrivate := testCollection("Secret", root.ID)
	grandchild := testCollection("Grand", parentPrivate.ID)

	cr := &fakeCollectionRepo{rows: []fakeCollectionRow{
		{entity: root, public: 2},
		{entity: publicChild, public: 1},
		{entity: parentPrivate, public: 2},
		{entity: grandchild, public: 1},
	}}
	bcr := &fakeBlueprintCollectionRepo{rows: map[primitive.ObjectID][]*blueprint_collection_entity.BlueprintCollection{}}
	br := &fakeBlueprintRepo{rows: map[primitive.ObjectID]*blueprint_entity.Blueprint{}}

	linkBlueprint(t, bcr, br, root.ID, "root-bp", "root-content", now)
	linkBlueprint(t, bcr, br, publicChild.ID, "public-bp", "public-content", now)
	linkBlueprint(t, bcr, br, parentPrivate.ID, "secret-bp", "secret-content", now)
	linkBlueprint(t, bcr, br, grandchild.ID, "grand-bp", "grand-content", now)

	entries, err := runWriteZip(t, cr, bcr, br, root.ID)
	if err != nil {
		t.Fatalf("writeZip: %v", err)
	}
	want := map[string]string{
		"root-bp.txt":          "root-content",
		"Public/public-bp.txt": "public-content",
	}
	if len(entries) != len(want) {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.name)
		}
		t.Fatalf("entries = %v, want %v", names, want)
	}
	for _, e := range entries {
		if got, ok := want[e.name]; !ok {
			t.Fatalf("unexpected entry %q (entries=%v)", e.name, entries)
		} else if e.content != got {
			t.Fatalf("entry %q content = %q, want %q", e.name, e.content, got)
		}
	}
}

func entryMap(entries []zipEntry) map[string]string {
	m := make(map[string]string, len(entries))
	for _, e := range entries {
		m[e.name] = e.content
	}
	return m
}

func TestWriteZipPacksEachBlueprintOnceInStableOrder(t *testing.T) {
	base := time.Unix(1700000000, 0)
	root := testCollection("Root", primitive.NilObjectID)
	childA := testCollection("A", root.ID)
	childA.Createtime = base.Add(time.Second)
	childB := testCollection("B", root.ID)
	childB.Createtime = base.Add(2 * time.Second)

	cr := &fakeCollectionRepo{rows: []fakeCollectionRow{
		{entity: root, public: 1},
		{entity: childA, public: 1},
		{entity: childB, public: 1},
	}}
	bcr := &fakeBlueprintCollectionRepo{rows: map[primitive.ObjectID][]*blueprint_collection_entity.BlueprintCollection{}}
	br := &fakeBlueprintRepo{rows: map[primitive.ObjectID]*blueprint_entity.Blueprint{}}

	sharedID := linkBlueprint(t, bcr, br, childB.ID, "shared-b", "content-b", base.Add(time.Minute))
	bcr.rows[childA.ID] = append(bcr.rows[childA.ID], &blueprint_collection_entity.BlueprintCollection{
		ID:           primitive.NewObjectID(),
		BlueprintID:  sharedID,
		CollectionID: childA.ID,
		Status:       consts.ACTIVE,
		Createtime:   base.Add(30 * time.Second),
	})
	linkBlueprint(t, bcr, br, root.ID, "root-bp", "root-content", base)

	entries, err := runWriteZip(t, cr, bcr, br, root.ID)
	if err != nil {
		t.Fatalf("writeZip: %v", err)
	}
	got := entryMap(entries)
	want := map[string]string{
		"root-bp.txt":    "root-content",
		"A/shared-b.txt": "content-b",
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	for name, content := range want {
		if got[name] != content {
			t.Fatalf("entry %q content = %q, want %q (entries=%v)", name, got[name], content, got)
		}
	}
	if _, ok := got["B/shared-b.txt"]; ok {
		t.Fatal("shared blueprint must only be in first folder")
	}
}

func TestWriteZipDisambiguatesSameTitleInFolder(t *testing.T) {
	base := time.Unix(1700000000, 0)
	root := testCollection("Root", primitive.NilObjectID)

	cr := &fakeCollectionRepo{rows: []fakeCollectionRow{{entity: root, public: 1}}}
	bcr := &fakeBlueprintCollectionRepo{rows: map[primitive.ObjectID][]*blueprint_collection_entity.BlueprintCollection{}}
	br := &fakeBlueprintRepo{rows: map[primitive.ObjectID]*blueprint_entity.Blueprint{}}

	linkBlueprint(t, bcr, br, root.ID, "Same", "first", base)
	linkBlueprint(t, bcr, br, root.ID, "Same", "second", base.Add(time.Second))
	linkBlueprint(t, bcr, br, root.ID, "Same (2)", "third", base.Add(2*time.Second))

	entries, err := runWriteZip(t, cr, bcr, br, root.ID)
	if err != nil {
		t.Fatalf("writeZip: %v", err)
	}
	got := entryMap(entries)
	want := map[string]string{
		"Same.txt":         "first",
		"Same (2).txt":     "second",
		"Same (2) (2).txt": "third",
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %v, want %v", entries, want)
	}
	for name, content := range want {
		if got[name] != content {
			t.Fatalf("entry %q content = %q, want %q (entries=%v)", name, got[name], content, got)
		}
	}
}

func TestWriteZipSanitizesUnsafeTitles(t *testing.T) {
	base := time.Unix(1700000000, 0)
	root := testCollection("Root", primitive.NilObjectID)
	escapeChild := testCollection("../Secret", root.ID)
	dotChild := testCollection("..", root.ID)

	cr := &fakeCollectionRepo{rows: []fakeCollectionRow{
		{entity: root, public: 1},
		{entity: escapeChild, public: 1},
		{entity: dotChild, public: 1},
	}}
	bcr := &fakeBlueprintCollectionRepo{rows: map[primitive.ObjectID][]*blueprint_collection_entity.BlueprintCollection{}}
	br := &fakeBlueprintRepo{rows: map[primitive.ObjectID]*blueprint_entity.Blueprint{}}

	linkBlueprint(t, bcr, br, root.ID, "../evil", "root-evil", base)
	linkBlueprint(t, bcr, br, root.ID, "a/b", "root-slash", base.Add(time.Second))
	linkBlueprint(t, bcr, br, root.ID, "a\\b", "root-backslash", base.Add(2*time.Second))
	linkBlueprint(t, bcr, br, escapeChild.ID, "child-bp", "child-content", base)
	linkBlueprint(t, bcr, br, dotChild.ID, "dot-bp", "dot-content", base)

	entries, err := runWriteZip(t, cr, bcr, br, root.ID)
	if err != nil {
		t.Fatalf("writeZip: %v", err)
	}
	if len(entries) != 5 {
		t.Fatalf("len(entries) = %d, entries = %v", len(entries), entries)
	}
	contents := make(map[string]bool)
	for _, e := range entries {
		contents[e.content] = true
		if strings.HasPrefix(e.name, "/") || strings.Contains(e.name, "\\") {
			t.Fatalf("unsafe entry name %q", e.name)
		}
		for _, seg := range strings.Split(e.name, "/") {
			if seg == "" || seg == "." || seg == ".." {
				t.Fatalf("unsafe path segment in %q", e.name)
			}
		}
	}
	for _, c := range []string{"root-evil", "root-slash", "root-backslash", "child-content", "dot-content"} {
		if !contents[c] {
			t.Fatalf("missing content %q in entries %v", c, entries)
		}
	}
	for _, unsafe := range []string{"/", ".."} {
		if safeName(unsafe) == unsafe {
			t.Fatalf("safeName(%q) = %q", unsafe, safeName(unsafe))
		}
	}
}

func TestWriteZipPropagatesChildQueryError(t *testing.T) {
	root := testCollection("Root", primitive.NilObjectID)
	cr := &fakeCollectionRepo{
		rows:      []fakeCollectionRow{{entity: root, public: 1}},
		publicErr: errors.New("query failed"),
	}
	bcr := &fakeBlueprintCollectionRepo{rows: map[primitive.ObjectID][]*blueprint_collection_entity.BlueprintCollection{}}
	br := &fakeBlueprintRepo{rows: map[primitive.ObjectID]*blueprint_entity.Blueprint{}}

	if _, err := runWriteZip(t, cr, bcr, br, root.ID); err == nil {
		t.Fatal("expected error from child query")
	}
}

func TestWriteZipSkipsMissingBlueprint(t *testing.T) {
	base := time.Unix(1700000000, 0)
	root := testCollection("Root", primitive.NilObjectID)
	cr := &fakeCollectionRepo{rows: []fakeCollectionRow{{entity: root, public: 1}}}
	bcr := &fakeBlueprintCollectionRepo{rows: map[primitive.ObjectID][]*blueprint_collection_entity.BlueprintCollection{}}
	br := &fakeBlueprintRepo{rows: map[primitive.ObjectID]*blueprint_entity.Blueprint{}}

	linkBlueprint(t, bcr, br, root.ID, "alive", "alive-content", base)
	// 模拟已删除或孤立的 blueprint_collection 关联：blueprint_repo.Find 返回 (nil, nil)
	bcr.rows[root.ID] = append(bcr.rows[root.ID], &blueprint_collection_entity.BlueprintCollection{
		ID:           primitive.NewObjectID(),
		BlueprintID:  primitive.NewObjectID(),
		CollectionID: root.ID,
		Status:       consts.ACTIVE,
		Createtime:   base.Add(time.Second),
	})

	entries, err := runWriteZip(t, cr, bcr, br, root.ID)
	if err != nil {
		t.Fatalf("writeZip should skip missing blueprint, got error: %v", err)
	}
	got := entryMap(entries)
	want := map[string]string{"alive.txt": "alive-content"}
	if len(entries) != 1 || got["alive.txt"] != want["alive.txt"] {
		t.Fatalf("entries = %v, want %v", got, want)
	}
}

// 包注释和单张蓝图的注释都要截到上限以内，且不能把一个汉字切成两半
func TestPackTruncatesLongComments(t *testing.T) {
	root := testCollection("Root", primitive.NilObjectID)
	cr := &fakeCollectionRepo{rows: []fakeCollectionRow{{entity: root, public: 1}}}
	bcr := &fakeBlueprintCollectionRepo{rows: map[primitive.ObjectID][]*blueprint_collection_entity.BlueprintCollection{}}
	br := &fakeBlueprintRepo{rows: map[primitive.ObjectID]*blueprint_entity.Blueprint{}}
	at := time.Unix(1700000000, 0)
	// "a" 让后面的 3 字节汉字与 3000、65535 都不对齐
	long := "a" + strings.Repeat("蓝", 30000)
	br.rows[linkBlueprint(t, bcr, br, root.ID, "long", "long-content", at)].Description = long
	br.rows[linkBlueprint(t, bcr, br, root.ID, "short", "short-content", at.Add(time.Second))].Description = "短描述"
	collection_repo.RegisterColletcion(cr)
	blueprint_collection_repo.RegisterBlueprintCollection(bcr)
	blueprint_repo.RegisterBlueprint(br)

	buf, err := (&Collection{}).pack(context.Background(), root.ID, long)
	if err != nil {
		t.Fatalf("pack: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	if want := long[:2998]; zr.Comment != want {
		t.Errorf("包注释 %d 字节, want %d", len(zr.Comment), len(want))
	}
	if len(zr.File) != 2 {
		t.Fatalf("len(File) = %d, want 2", len(zr.File))
	}
	for i, want := range []string{long[:65533], "短描述"} {
		if zr.File[i].Comment != want {
			t.Errorf("%s 注释 %d 字节, want %d", zr.File[i].Name, len(zr.File[i].Comment), len(want))
		}
	}
}
