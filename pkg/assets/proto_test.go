package assets

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// signalDat 拼一个只有一条记录的 SignalProtoSet 文件
func signalDat() []byte {
	var b bytes.Buffer
	w := func(vs ...any) {
		for _, v := range vs {
			_ = binary.Write(&b, binary.LittleEndian, v)
		}
	}
	str := func(s string) {
		w(int32(len(s)), []byte(s), make([]byte, -len(s)&3))
	}
	flag := [20]byte{12: 1, 16: 1}
	w(flag[:], int64(7))
	str("SignalProtoSet")
	str("table")
	str("")
	w(int32(1))
	str("信号")
	w(int32(401))
	str("401")
	w(int32(3))
	str("Icons/Signal/signal-401")
	return b.Bytes()
}

func TestProtoSetLoad(t *testing.T) {
	file := filepath.Join(t.TempDir(), "SignalProtoSet.dat")
	data := signalDat()
	require.NoError(t, os.WriteFile(file, data, 0o600))
	set := &SignalProtoSet{}
	require.NoError(t, set.Load(file))
	assert.Equal(t, "SignalProtoSet", set.Type)
	assert.Equal(t, "table", set.TableName)
	assert.Equal(t, []Proto[SignalProto]{{
		Name: "信号", ID: 401, SID: "401",
		Proto: SignalProto{GridIndex: 3, IconPath: "Icons/Signal/signal-401"},
	}}, set.DataArray)

	// 文件不完整或不是 ProtoSet 时要报错，不能返回残缺的数据
	for n := range data {
		require.NoError(t, os.WriteFile(file, data[:n], 0o600))
		require.Error(t, (&SignalProtoSet{}).Load(file), "截断到 %d 字节", n)
	}
	require.NoError(t, os.WriteFile(file, bytes.Repeat([]byte{1}, len(data)), 0o600))
	require.Error(t, (&SignalProtoSet{}).Load(file))
}
