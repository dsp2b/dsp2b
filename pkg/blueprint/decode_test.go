package blueprint

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/dsp2b/dsp2b-go/pkg/blueprint/md5f"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testHeaderV0 = "BLUEPRINT:0,10,0,0,0,0,0,0,638783526515281167,0.10.32.25712,t,"
	testHeaderV1 = "BLUEPRINT:1,10,0,0,0,0,0,0,639305347823681518,0.10.35.29151,t,,,,"
)

// payload 按游戏 BinaryWriter 的写法拼二进制内容。测试不用本包的编码函数造数据，
// 避免读写两边错得一样而测不出来
type payload struct{ bytes.Buffer }

func (p *payload) put(vs ...any) *payload {
	for _, v := range vs {
		if err := binary.Write(p, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	return p
}

// head 写 BuildingHeader、一个区域和建筑数量
func (p *payload) head(version, buildings int32) *payload {
	return p.put([]int32{version, 0, 0, 0, 10, 10, 0}, uint8(1),
		[]int8{0, -1}, []int16{0, 200, 0, 0, 10, 10}, buildings)
}

// building 写一个 -102 / -101 格式、没有额外角度字段的建筑，到文字之前为止
func (p *payload) building(version, index int32, item int16, params ...int32) *payload {
	p.put(version, index, item, int16(65), int8(0), []float32{0.1, 2.3, 0, 90},
		[]int32{-1, -1}, make([]int8, 6), int16(5), int16(0), int16(len(params)))
	if len(params) > 0 {
		p.put(params)
	}
	return p
}

// text 写 -102 格式的建筑文字：int32 字符数，不为 0 时再写 .NET BinaryWriter 的字符串
func (p *payload) text(s string) *payload {
	p.put(int32(len(utf16.Encode([]rune(s)))))
	if s == "" {
		return p
	}
	n := len(s)
	for n >= 0x80 {
		p.put(uint8(n&0x7f) | 0x80)
		n >>= 7
	}
	p.put(uint8(n))
	p.WriteString(s)
	return p
}

// tail 写 0.10.34+ 的尾部：没有地改数据
func (p *payload) tail() *payload { return p.put(int32(1), uint8(0)) }

func gzipBytes(data []byte) []byte {
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write(data)
	_ = w.Close()
	return z.Bytes()
}

func codeFromGzip(header string, z []byte) string {
	s := header + "\"" + base64.StdEncoding.EncodeToString(z)
	return s + "\"" + fmt.Sprintf("%X", md5f.MD5Hash(s))
}

func codeFrom(header string, data []byte) string { return codeFromGzip(header, gzipBytes(data)) }

// rawPayload 取出蓝图代码解压后的二进制内容
func rawPayload(t testing.TB, code string) []byte {
	t.Helper()
	z, err := base64.StdEncoding.DecodeString(code[strings.IndexByte(code, '"')+1 : strings.LastIndexByte(code, '"')])
	require.NoError(t, err)
	r, err := gzip.NewReader(bytes.NewReader(z))
	require.NoError(t, err)
	data, err := io.ReadAll(r)
	require.NoError(t, err)
	return data
}

// sampleCodes 仓库里的全部真实样例
func sampleCodes(t testing.TB) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/mixed_belt_samples.json")
	require.NoError(t, err)
	var samples map[string]struct {
		Code string `json:"code"`
	}
	require.NoError(t, json.Unmarshal(raw, &samples))
	require.NotEmpty(t, samples)
	codes := map[string]string{"new_format": newFormatStr, "oldest_layout": oldFormatStr}
	for name, s := range samples {
		codes[name] = s.Code
	}
	return codes
}

// 数量字段超出范围、为负数或比实际数据多时必须报错，不能 panic
func TestDecodeRejectsBadCounts(t *testing.T) {
	paramCount := func(n int16) []byte {
		p := (&payload{}).head(2, 1).building(-102, 0, 2303)
		b := p.Bytes()
		binary.LittleEndian.PutUint16(b[len(b)-2:], uint16(n))
		return b
	}
	building := func() *payload { return (&payload{}).head(2, 1).building(-102, 0, 2303) }
	cases := map[string][]byte{
		"建筑数为负数":        (&payload{}).head(2, -1).Bytes(),
		"建筑数超过上限":       (&payload{}).head(2, 1048577).Bytes(),
		"建筑数比数据多":       (&payload{}).head(2, 1000).building(-102, 0, 2303).text("").tail().Bytes(),
		"区域数超过 64":      (&payload{}).put(make([]int32, 7), uint8(65), make([]byte, 65*14), int32(0), int32(1), uint8(0)).Bytes(),
		"参数个数为负数":       paramCount(-1),
		"参数个数比数据多":      paramCount(32767),
		"文字长度比数据多":      building().put(int32(4), uint8(200), uint8(1)).put([]byte("ab")).Bytes(),
		"文字长度超过 int32":  building().put(int32(4), []byte{0xff, 0xff, 0xff, 0xff, 0x0f}).put([]byte("ab")).Bytes(),
		"文字长度编码超过 5 字节": building().put(int32(4), []byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x01}).put([]byte("ab")).Bytes(),
		"地改数量为负数":       (&payload{}).head(2, 0).put(int32(1), uint8(1), uint8(0), int32(-1)).Bytes(),
		"地改数量比数据多":      (&payload{}).head(2, 0).put(int32(1), uint8(1), uint8(0), int32(1000)).Bytes(),
		"空内容":           {},
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			assert.NotPanics(t, func() {
				_, err := Decode(codeFrom(testHeaderV1, data))
				assert.Error(t, err)
			})
		})
	}
}

// 数据在任何位置被截断都要报错，不能当成解析成功
func TestDecodeRejectsTruncatedPayload(t *testing.T) {
	p := (&payload{}).head(2, 3).
		building(-102, 0, 2303, 1, 2).text("请放入铁矿").
		building(-101, 1, 2304).
		building(-102, 2, 2305).text("")
	p.put(int32(1), uint8(1), uint8(0), int32(1), make([]byte, 9), uint32(1), int32(2), []uint32{7, 8})
	payloads := map[string][]byte{"synthetic": p.Bytes()}
	for _, name := range []string{"new_format", "oldest_layout"} {
		payloads[name] = rawPayload(t, sampleCodes(t)[name])
	}
	for name, data := range payloads {
		header := testHeaderV1
		_, err := Decode(codeFrom(header, data))
		require.NoError(t, err, "%s 完整时应能解析", name)
		for n := range data {
			_, err := Decode(codeFrom(header, data[:n]))
			if !assert.Error(t, err, "%s 截断到 %d / %d 字节", name, n, len(data)) {
				break
			}
		}
	}
}

// 0.10.34+ 的建筑文字：中文按 UTF-8 字节数读，后面的建筑不能错位
func TestDecodeBuildingText(t *testing.T) {
	long := strings.Repeat("请在此处放入铁矿，", 20) // 超过 127 字节，长度要用两个字节
	for _, text := range []string{"铁矿入口", "Input iron", "入口A", "表情😀", long} {
		data := (&payload{}).head(2, 4).
			building(-102, 0, 2303, 9).text(text).
			building(-102, 1, 2304, 7, 8).text("").
			building(-102, 2, 2305).text(text).
			building(-102, 3, 2302, 5).text("").
			tail().Bytes()
		var b Blueprint
		var err error
		if !assert.NotPanics(t, func() { b, err = Decode(codeFrom(testHeaderV1, data)) }) {
			continue
		}
		if !assert.NoError(t, err) || !assert.Len(t, b.Buildings, 4) {
			continue
		}
		for i, want := range []struct {
			item   int16
			text   string
			params []int32
		}{{2303, text, []int32{9}}, {2304, "", []int32{7, 8}}, {2305, text, []int32{}}, {2302, "", []int32{5}}} {
			assert.EqualValues(t, i, b.Buildings[i].Index)
			assert.Equal(t, want.item, b.Buildings[i].ItemId)
			assert.Equal(t, want.text, b.Buildings[i].Content)
			assert.Equal(t, want.params, b.Buildings[i].Parameters)
		}
		assert.Equal(t, []byte{1, 0, 0, 0, 0}, b.Tail)
	}
}

// 坐标和角度是 float32，读出来要是真实数值
func TestDecodeReadsFloatValues(t *testing.T) {
	data := (&payload{}).head(2, 1).building(-102, 0, 2303).text("").tail().Bytes()
	b, err := Decode(codeFrom(testHeaderV1, data))
	require.NoError(t, err)
	assert.Equal(t, float32(0.1), b.Buildings[0].LocalOffsetX)
	assert.Equal(t, float32(2.3), b.Buildings[0].LocalOffsetY)
	assert.Equal(t, float32(90), b.Buildings[0].Yaw)
}

// 解码再编码，头部和二进制内容都要逐字节不变：格式版本、文字、坐标精度、时间、尾部都不能丢
func TestEncodeRoundTripIsLossless(t *testing.T) {
	codes := sampleCodes(t)
	mixed := (&payload{}).head(2, 5).
		building(-102, 0, 2303, 1).text("铁矿入口").
		building(-102, 1, 2304).text("").
		building(-101, 2, 2305, 3)
	// 传送带多一个倾角，分拣器多一组终点坐标和角度
	mixed.put(int32(-102), int32(3), int16(2001), int16(35), int8(0), []float32{1.1, 2.2, 3.3, 44.4, 5.5},
		[]int32{-1, -1}, make([]int8, 6), int16(0), int16(0), int16(0)).text("带")
	mixed.put(int32(-102), int32(4), int16(2011), int16(41), int8(0),
		[]float32{0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1.1, 1.2, 1.3},
		[]int32{3, 0}, make([]int8, 6), int16(0), int16(1101), int16(0)).text("")
	codes["building_text"] = codeFrom(testHeaderV1, mixed.tail().Bytes())
	// -100 和最老布局：两组坐标都写在文件里
	full := (&payload{}).head(0, 2)
	full.put(int32(-100), int32(0), int8(0), []float32{0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 7.7, 8.8, 9.9},
		int16(2303), int16(65), []int32{-1, -1}, make([]int8, 6), int16(5), int16(0), int16(1), int32(6))
	full.put(int32(1), int8(0), []float32{1.1, 1.2, 1.3, 1.4, 1.5, 1.6, 1.7, 1.8},
		int16(2303), int16(65), []int32{-1, -1}, make([]int8, 6), int16(5), int16(0), int16(0))
	codes["old_layouts"] = codeFrom(testHeaderV0, full.Bytes())

	for name, code := range codes {
		b, err := Decode(code)
		if !assert.NoError(t, err, name) {
			continue
		}
		out, err := b.Encode()
		require.NoError(t, err, name)
		// 本站旧版改名留下的 '+' 按空格解码，编码时写成标准的 %20
		header := strings.ReplaceAll(code[:strings.IndexByte(code, '"')], "+", "%20")
		assert.Equal(t, header, out[:strings.IndexByte(out, '"')], "%s 头部", name)
		assert.True(t, bytes.Equal(rawPayload(t, code), rawPayload(t, out)), "%s 二进制内容有变化", name)
	}
}

// 时间超出 .NET DateTime 的范围时游戏拒绝导入；放行会让解析接口输出 JSON 时失败
func TestDecodeRejectsTimeOutOfRange(t *testing.T) {
	data := (&payload{}).head(2, 0).tail().Bytes()
	withTime := func(ticks string) string {
		return codeFrom(strings.Replace(testHeaderV1, "639305347823681518", ticks, 1), data)
	}
	for _, ticks := range []string{"9223372036854775807", "3155378976000000000", "-1", "-9223372036854775808"} {
		_, err := Decode(withTime(ticks))
		assert.Error(t, err, ticks)
	}
	for _, ticks := range []string{"0", "639305347823681518"} {
		b, err := Decode(withTime(ticks))
		require.NoError(t, err, ticks)
		_, err = json.Marshal(b)
		assert.NoError(t, err, ticks)
	}
}

// FuzzDecodePayload 任何输入都只能返回错误，不能 panic；能解析的必须能再编码、再解析出同样的结果
func FuzzDecodePayload(f *testing.F) {
	for name, code := range sampleCodes(f) {
		if data := rawPayload(f, code); len(data) < 4096 {
			f.Add(data)
		} else {
			f.Logf("%s 太大，不作种子", name)
		}
	}
	f.Add((&payload{}).head(2, 2).building(-102, 0, 2303, 1).text("铁矿入口").building(-102, 1, 2304).text("").tail().Bytes())
	f.Fuzz(func(t *testing.T, data []byte) {
		b, err := Decode(codeFrom(testHeaderV1, data))
		if err != nil {
			return
		}
		code, err := b.Encode()
		require.NoError(t, err)
		again, err := Decode(code)
		require.NoError(t, err)
		require.Len(t, again.Buildings, len(b.Buildings))
		require.Equal(t, b.Tail, again.Tail)
		for i := range b.Buildings {
			require.Equal(t, b.Buildings[i].Content, again.Buildings[i].Content)
			require.Equal(t, b.Buildings[i].ItemId, again.Buildings[i].ItemId)
		}
	})
}
