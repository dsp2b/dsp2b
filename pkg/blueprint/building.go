package blueprint

import (
	"encoding/binary"
	"errors"
	"math"
	"unicode/utf16"

	"github.com/dsp2b/dsp2b-go/pkg/utils"
)

type Area struct {
	Index              int8
	ParentIndex        int8
	TropicAnchor       int16
	AreaSegments       int16
	AnchorLocalOffsetX int16
	AnchorLocalOffsetY int16
	Width              int16
	Height             int16
}

type Building struct {
	// Version 决定二进制布局，编码时按同样的布局写回：
	//   <= -102 在 -101 的基础上增加 Content
	//      -101 省略能由其它字段推出的坐标和角度
	//      -100 在最老布局的基础上增加 Tilt
	//   >  -100 最老布局，没有版本号，这个位置就是 Index
	Version          int32
	Index            int32
	AreaIndex        int8
	LocalOffsetX     float32
	LocalOffsetY     float32
	LocalOffsetZ     float32
	LocalOffsetX2    float32
	LocalOffsetY2    float32
	LocalOffsetZ2    float32
	Yaw              float32
	Yaw2             float32
	Tilt             float32
	Tilt2            float32
	Pitch            float32
	Pitch2           float32
	ItemId           int16
	ModelIndex       int16
	OutputToSlot     int8
	InputFromSlot    int8
	OutputFromSlot   int8
	InputToSlot      int8
	OutputOffset     int8
	InputOffset      int8
	RecipeId         int16
	FilterId         int16
	Parameters       []int32
	TempOutputObjIdx int32
	TempInputObjIdx  int32
	Content          string // 0.10.34+ 建筑上的文字
}

const (
	versionContent int32 = -102
	versionCompact int32 = -101
	versionTilt    int32 = -100

	// minBuildingSize 各种布局里最小的一种（-101，没有额外角度和参数）的字节数
	minBuildingSize = 49
)

// hasTilt / hasEndpoint 游戏按物品编号区间决定 -101、-102 布局带哪些坐标：
// 传送带多一个倾角，分拣器多倾角、俯仰和终点的一组
func (b *Building) hasTilt() bool     { return b.ItemId > 2000 && b.ItemId < 2010 }
func (b *Building) hasEndpoint() bool { return b.ItemId > 2010 && b.ItemId < 2020 }

// parse 对应游戏 BlueprintBuilding.Import
func (b *Building) parse(r *utils.Reader) error {
	b.Version = r.Int32()
	if b.Version <= versionCompact {
		b.parseCompact(r)
	} else {
		b.parseFull(r)
	}
	b.TempOutputObjIdx = r.Int32()
	b.TempInputObjIdx = r.Int32()
	b.OutputToSlot = r.Int8()
	b.InputFromSlot = r.Int8()
	b.OutputFromSlot = r.Int8()
	b.InputToSlot = r.Int8()
	b.OutputOffset = r.Int8()
	b.InputOffset = r.Int8()
	b.RecipeId = r.Int16()
	b.FilterId = r.Int16()
	b.Parameters = r.Int32s(int(r.Int16()))
	// 字符数只用来表示有没有文字，真正的长度在字符串自己的前缀里
	if b.Version <= versionContent && r.Int32() > 0 {
		b.Content = r.DotNetString()
	}
	return r.Err()
}

// parseCompact -101、-102 布局的编号、坐标和角度
func (b *Building) parseCompact(r *utils.Reader) {
	b.Index = r.Int32()
	b.ItemId = r.Int16()
	b.ModelIndex = r.Int16()
	b.AreaIndex = r.Int8()
	b.LocalOffsetX = r.Float32()
	b.LocalOffsetY = r.Float32()
	b.LocalOffsetZ = r.Float32()
	b.Yaw = r.Float32()
	if b.hasTilt() || b.hasEndpoint() {
		b.Tilt = r.Float32()
	}
	if b.hasEndpoint() {
		b.Pitch = r.Float32()
		b.LocalOffsetX2 = r.Float32()
		b.LocalOffsetY2 = r.Float32()
		b.LocalOffsetZ2 = r.Float32()
		b.Yaw2 = r.Float32()
		b.Tilt2 = r.Float32()
		b.Pitch2 = r.Float32()
		return
	}
	b.LocalOffsetX2 = b.LocalOffsetX
	b.LocalOffsetY2 = b.LocalOffsetY
	b.LocalOffsetZ2 = b.LocalOffsetZ
	b.Yaw2 = b.Yaw
	b.Tilt2 = b.Tilt
}

// parseFull -100 和最老布局的编号、坐标和角度
func (b *Building) parseFull(r *utils.Reader) {
	if b.Version == versionTilt {
		b.Index = r.Int32()
	} else {
		b.Index = b.Version
	}
	b.AreaIndex = r.Int8()
	b.LocalOffsetX = r.Float32()
	b.LocalOffsetY = r.Float32()
	b.LocalOffsetZ = r.Float32()
	b.LocalOffsetX2 = r.Float32()
	b.LocalOffsetY2 = r.Float32()
	b.LocalOffsetZ2 = r.Float32()
	b.Yaw = r.Float32()
	b.Yaw2 = r.Float32()
	if b.Version == versionTilt {
		b.Tilt = r.Float32()
	}
	b.ItemId = r.Int16()
	b.ModelIndex = r.Int16()
}

// appendTo 按 Version 对应的布局写出，与 parse 对称
func (b *Building) appendTo(buf []byte) ([]byte, error) {
	if len(b.Parameters) > math.MaxInt16 {
		return nil, errors.New("too many parameters")
	}
	if b.Version <= versionCompact {
		buf = appendInt32(buf, b.Version, b.Index)
		buf = appendInt16(buf, b.ItemId, b.ModelIndex)
		buf = append(buf, byte(b.AreaIndex))
		buf = appendFloat32(buf, b.LocalOffsetX, b.LocalOffsetY, b.LocalOffsetZ, b.Yaw)
		if b.hasTilt() || b.hasEndpoint() {
			buf = appendFloat32(buf, b.Tilt)
		}
		if b.hasEndpoint() {
			buf = appendFloat32(buf, b.Pitch, b.LocalOffsetX2, b.LocalOffsetY2, b.LocalOffsetZ2, b.Yaw2, b.Tilt2, b.Pitch2)
		}
	} else {
		if b.Version == versionTilt {
			buf = appendInt32(buf, versionTilt)
		}
		buf = appendInt32(buf, b.Index)
		buf = append(buf, byte(b.AreaIndex))
		buf = appendFloat32(buf, b.LocalOffsetX, b.LocalOffsetY, b.LocalOffsetZ,
			b.LocalOffsetX2, b.LocalOffsetY2, b.LocalOffsetZ2, b.Yaw, b.Yaw2)
		if b.Version == versionTilt {
			buf = appendFloat32(buf, b.Tilt)
		}
		buf = appendInt16(buf, b.ItemId, b.ModelIndex)
	}
	buf = appendInt32(buf, b.TempOutputObjIdx, b.TempInputObjIdx)
	buf = append(buf, byte(b.OutputToSlot), byte(b.InputFromSlot), byte(b.OutputFromSlot),
		byte(b.InputToSlot), byte(b.OutputOffset), byte(b.InputOffset))
	buf = appendInt16(buf, b.RecipeId, b.FilterId, int16(len(b.Parameters)))
	buf = appendInt32(buf, b.Parameters...)
	if b.Version <= versionContent {
		// 游戏写的是 C# 字符串长度，即 UTF-16 码元数
		buf = appendInt32(buf, int32(len(utf16.Encode([]rune(b.Content)))))
		if b.Content != "" {
			buf = binary.AppendUvarint(buf, uint64(len(b.Content)))
			buf = append(buf, b.Content...)
		}
	}
	return buf, nil
}

func appendInt16(buf []byte, vs ...int16) []byte {
	for _, v := range vs {
		buf = binary.LittleEndian.AppendUint16(buf, uint16(v))
	}
	return buf
}

func appendInt32(buf []byte, vs ...int32) []byte {
	for _, v := range vs {
		buf = binary.LittleEndian.AppendUint32(buf, uint32(v))
	}
	return buf
}

func appendFloat32(buf []byte, vs ...float32) []byte {
	for _, v := range vs {
		buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(v))
	}
	return buf
}
