package blueprint

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

const memoryTestEnv = "DSP2B_TEST_DECODE_BOMB"

// bombs 很小、但按旧写法会申请几百 MB 到几 GB 内存的蓝图代码
var bombs = map[string]func() string{
	// 声明约 800 万个建筑，实际一个都没有
	"building_count": func() string {
		return codeFrom(testHeaderV1, (&payload{}).head(2, 8388607).Bytes())
	},
	// 文字长度声明为近 2GB
	"text_length": func() string {
		p := (&payload{}).head(2, 1).building(-102, 0, 2303)
		return codeFrom(testHeaderV1, p.put(int32(0x7ffffff0), []byte{0xf0, 0xff, 0xff, 0xff, 0x07}).Bytes())
	},
	// 1GB 的 0 压缩后约 1MB：同一段 gzip 数据首尾相接
	"gzip_bomb": func() string {
		return codeFromGzip(testHeaderV1, bytes.Repeat(gzipBytes(make([]byte, 32<<20)), 32))
	},
}

// 在子进程里解析，并用 RLIMIT_AS 把可新增的内存限制在 400MB：
// 超限时子进程自己退出，不会真的占用机器内存
func TestDecodeMemoryIsBounded(t *testing.T) {
	if name := os.Getenv(memoryTestEnv); name != "" {
		code := bombs[name]()
		limitMemory(t, 400<<20)
		if _, err := Decode(code); err == nil {
			t.Fatal("应当返回错误")
		}
		return
	}
	for name := range bombs {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestDecodeMemoryIsBounded$") //nolint:gosec // 重新运行本测试程序
			cmd.Env = append(os.Environ(), memoryTestEnv+"="+name, "GOMAXPROCS=2")
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "%.400s", out)
		})
	}
}

// limitMemory 在当前已占用的地址空间之上，只允许再增加 extra 字节
func limitMemory(t *testing.T, extra uint64) {
	t.Helper()
	statm, err := os.ReadFile("/proc/self/statm")
	require.NoError(t, err)
	var pages uint64
	_, err = fmt.Fscan(strings.NewReader(string(statm)), &pages)
	require.NoError(t, err)
	limit := pages*uint64(os.Getpagesize()) + extra
	require.NoError(t, syscall.Setrlimit(syscall.RLIMIT_AS, &syscall.Rlimit{Cur: limit, Max: limit}))
}
