package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"
)

// newTestStore 构造一个指向临时目录的存储实例，不依赖固定的 /data 路径
func newTestStore(t *testing.T) *Store {
	t.Helper()
	root := t.TempDir()
	bucket := "dsp2b"
	if err := os.MkdirAll(filepath.Join(root, bucket), 0o755); err != nil {
		t.Fatalf("create bucket dir: %v", err)
	}
	return &Store{root: root, bucket: bucket}
}

func TestPutAndGetObject(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	key := "images/blueprint/abc.png"
	want := []byte("hello blueprint")

	if err := s.PutObject(ctx, key, bytes.NewReader(want), int64(len(want))); err != nil {
		t.Fatalf("PutObject: %v", err)
	}

	obj, err := s.GetObject(ctx, key)
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	defer obj.Close()

	got, err := io.ReadAll(obj)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("content = %q, want %q", got, want)
	}

	info, err := obj.Stat()
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Size != int64(len(want)) {
		t.Fatalf("size = %d, want %d", info.Size, len(want))
	}
}

func TestGetObjectMissingReturnsNotFound(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	_, err := s.GetObject(ctx, "images/blueprint/missing.png")
	if err == nil {
		t.Fatal("expected error for missing object")
	}
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	var respErr RespError
	if !errors.As(err, &respErr) {
		t.Fatalf("err does not implement RespError: %v", err)
	}
	if respErr.StatusCode() != 404 {
		t.Fatalf("status = %d, want 404", respErr.StatusCode())
	}
}

func TestExists(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	key := "blueprint/collection/1/a.zip"

	if ok, err := s.Exists(ctx, key); err != nil || ok {
		t.Fatalf("Exists before put = (%v, %v), want (false, nil)", ok, err)
	}
	if err := s.PutObject(ctx, key, bytes.NewReader([]byte("zip")), 3); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	if ok, err := s.Exists(ctx, key); err != nil || !ok {
		t.Fatalf("Exists after put = (%v, %v), want (true, nil)", ok, err)
	}
}

func TestPutObjectRejectsTraversal(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	cases := []string{
		"../outside.png",
		"images/../../outside.png",
		"/../outside.png",
	}
	for _, key := range cases {
		if err := s.PutObject(ctx, key, bytes.NewReader([]byte("x")), 1); err == nil {
			t.Fatalf("PutObject(%q) should fail", key)
		}
	}

	// 确认没有在桶目录之外落盘
	if _, err := os.Stat(filepath.Join(s.root, "outside.png")); !os.IsNotExist(err) {
		t.Fatalf("file escaped bucket dir: %v", err)
	}
}

func TestPutObjectRejectsEmptyKey(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	if err := s.PutObject(ctx, "", bytes.NewReader([]byte("x")), 1); err == nil {
		t.Fatal("expected error for empty key")
	}
}

// hookReader 第一次被读时先执行 hook，用来在一次写入的中途插入另一次写入
type hookReader struct {
	io.Reader
	hook func()
}

func (r *hookReader) Read(p []byte) (int, error) {
	if hook := r.hook; hook != nil {
		r.hook = nil
		hook()
	}
	return r.Reader.Read(p)
}

// 两次写入同一个 key 交错进行时互不影响：都要成功，读到的是后完成的那份完整内容
func TestPutObjectConcurrentSameKey(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	key := "blueprint/collection/1/a.zip"
	outer, inner := []byte("outer-content"), []byte("inner")

	r := &hookReader{Reader: bytes.NewReader(outer), hook: func() {
		if err := s.PutObject(ctx, key, bytes.NewReader(inner), int64(len(inner))); err != nil {
			t.Errorf("inner PutObject: %v", err)
		}
		if got, err := os.ReadFile(filepath.Join(s.BucketDir(), key)); err != nil || !bytes.Equal(got, inner) {
			t.Errorf("after inner put = %q, %v", got, err)
		}
	}}
	if err := s.PutObject(ctx, key, r, int64(len(outer))); err != nil {
		t.Fatalf("outer PutObject: %v", err)
	}
	file := filepath.Join(s.BucketDir(), key)
	if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, outer) {
		t.Fatalf("content = %q, %v, want %q", got, err, outer)
	}
	// 文件由前端进程读取，权限要和 os.Create 创建的一样
	st, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v, want 0644", st.Mode().Perm())
	}
}

func TestPutObjectFailureLeavesNoTempFile(t *testing.T) {
	s := newTestStore(t)
	if err := s.PutObject(context.Background(), "a/b.zip", iotest.ErrReader(errors.New("boom")), 1); err == nil {
		t.Fatal("expected error")
	}
	entries, err := os.ReadDir(filepath.Join(s.BucketDir(), "a"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("留下了文件: %v", entries)
	}
}
