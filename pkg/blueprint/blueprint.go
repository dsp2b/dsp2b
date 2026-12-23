package blueprint

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/dsp2b/dsp2b-go/pkg/blueprint/md5f"

	"github.com/dsp2b/dsp2b-go/pkg/utils"
)

type Blueprint struct {
	Header
	BuildingHeader
	Areas     []Area
	Buildings []Building
	Hash      string
	// Tail 0.10.34+ 二进制负载尾部(建筑数据之后: Patch int32 + reformFlag byte + 可选地改数据),
	// 解析时原样保留, 重新编码时写回, 避免丢失地改(reform)蓝图数据
	Tail []byte
}

const (
	// maxPayloadSize 二进制内容解压后的上限。当前格式一个建筑至少占 53 字节，
	// 游戏最多允许 1048576 个，合计约 53MB，64MB 能放下
	maxPayloadSize = 64 << 20
	// 与游戏 BlueprintData.Import 的检查一致
	maxAreas       = 64
	maxBuildings   = 1048576
	maxReformRects = 2930400
	// 一个区域、一个地改矩形的字节数
	areaSize       = 14
	reformRectSize = 9
	// .NET Ticks（100 纳秒，从公元 1 年起）换算成 Unix 秒
	ticksPerSecond   = 10000 * 1000
	unixEpochSeconds = 62135596800
)

func (b *Blueprint) Encode() (string, error) {
	fields := []string{
		strconv.Itoa(b.Patch), strconv.Itoa(b.Layout),
		strconv.Itoa(b.Icon0), strconv.Itoa(b.Icon1), strconv.Itoa(b.Icon2),
		strconv.Itoa(b.Icon3), strconv.Itoa(b.Icon4), strconv.Itoa(b.Icon5),
		strconv.FormatInt((b.Time.Unix()+unixEpochSeconds)*ticksPerSecond+b.subSecondTicks, 10),
		b.GameVersion, escape(b.ShortDesc),
	}
	if b.Patch >= 1 {
		// 0.10.34+ 新格式: 新增 author/customVersion/externalFields 三个字段
		fields = append(fields, escape(b.Author), escape(b.CustomVersion), escape(b.ExternalFields))
	}
	fields = append(fields, escape(b.Desc))

	payload, err := b.encodePayload()
	if err != nil {
		return "", err
	}
	buf := bytes.NewBufferString("BLUEPRINT:" + strings.Join(fields, ",") + "\"")
	b64 := base64.NewEncoder(base64.StdEncoding, buf)
	gzipW := gzip.NewWriter(b64)
	if _, err := gzipW.Write(payload); err != nil {
		return "", err
	}
	if err := gzipW.Close(); err != nil {
		return "", err
	}
	if err := b64.Close(); err != nil {
		return "", err
	}
	return buf.String() + fmt.Sprintf("\"%X", md5f.MD5Hash(buf.String())), nil
}

// encodePayload 写出二进制内容，与 decodePayload 对应
func (b *Blueprint) encodePayload() ([]byte, error) {
	if len(b.Areas) > maxAreas || len(b.Buildings) > maxBuildings {
		return nil, fmt.Errorf("too many areas or buildings: %d, %d", len(b.Areas), len(b.Buildings))
	}
	buf, err := binary.Append(nil, binary.LittleEndian, b.BuildingHeader)
	if err != nil {
		return nil, err
	}
	buf = append(buf, uint8(len(b.Areas)))
	if buf, err = binary.Append(buf, binary.LittleEndian, b.Areas); err != nil {
		return nil, err
	}
	buf = appendInt32(buf, int32(len(b.Buildings)))
	for i := range b.Buildings {
		if buf, err = b.Buildings[i].appendTo(buf); err != nil {
			return nil, fmt.Errorf("building %d: %w", i, err)
		}
	}
	// 0.10.34+ 二进制尾部: 原样写回; 数据版本>=2 但无尾部时补默认值(Patch=1, 无地改数据)
	if len(b.Tail) > 0 {
		buf = append(buf, b.Tail...)
	} else if b.BuildingHeader.Version >= 2 {
		buf = append(appendInt32(buf, 1), 0)
	}
	return buf, nil
}

// Decode BLUEPRINT:0,10,0,0,0,0,0,0,638395809227381327,0.10.28.21014,%E6%96%B0%E8%93%9D%E5%9B%BE,"H4sIA...=="2881F...
// Decode BLUEPRINT:1,10,0,0,0,0,0,0,639305347823681518,0.10.35.29151,%E6%96%B0%E8%93%9D%E5%9B%BE,,,,,,"H4sIA...=="183B...
// (新格式 0.10.34+: 名称后多 author/customVersion/externalFields/desc 四个字段)
func (b *Blueprint) Decode(data string) error {
	if !strings.HasPrefix(data, "BLUEPRINT:") {
		return errors.New("not a blueprint")
	}
	// 头部到第一个引号为止, 与游戏 BlueprintData.HeaderFromBase64String 一致
	quote := strings.IndexByte(data, '"')
	if quote < 0 {
		return errors.New("not a blueprint")
	}
	fields := strings.Split(data[10:quote], ",")
	// hash 为最后一个引号后的 32 个字符
	lastQuote := strings.LastIndexByte(data, '"')
	if lastQuote <= quote || len(data)-lastQuote-1 != 32 {
		return errors.New("not a blueprint")
	}
	hash := data[lastQuote+1:]
	// hash校验
	if fmt.Sprintf("%X", md5f.MD5Hash(data[:lastQuote])) != hash {
		return errors.New("blueprint hash not match")
	}
	building := data[quote+1 : lastQuote]
	buildingByte := make([]byte, base64.StdEncoding.DecodedLen(len(building)))
	n, err := base64.StdEncoding.Decode(buildingByte, []byte(building))
	if err != nil {
		return err
	}
	gzipR, err := gzip.NewReader(bytes.NewReader(buildingByte[:n]))
	if err != nil {
		return err
	}
	if err := b.Header.Decode(fields); err != nil {
		return err
	}
	payload, err := readPayload(gzipR, buildingByte[:n])
	if err != nil {
		return err
	}
	if err := b.decodePayload(utils.NewReader(payload)); err != nil {
		return fmt.Errorf("corrupt blueprint data: %w", err)
	}
	b.Hash = hash
	return nil
}

// readPayload 解压出二进制内容。gzip 末尾 4 字节是解压后的长度，按它一次分配好，
// 大蓝图不必反复扩容；长度可能是伪造的，所以最多按上限分配，实际多少仍以解压结果为准
func readPayload(r io.Reader, compressed []byte) ([]byte, error) {
	size := binary.LittleEndian.Uint32(compressed[len(compressed)-4:])
	// 多留的部分让 ReadFrom 读到结尾时不再扩容
	buf := bytes.NewBuffer(make([]byte, 0, min(size, maxPayloadSize)+bytes.MinRead))
	if _, err := buf.ReadFrom(io.LimitReader(r, maxPayloadSize+1)); err != nil {
		return nil, err
	}
	if buf.Len() > maxPayloadSize {
		return nil, errors.New("blueprint data too large")
	}
	return buf.Bytes(), nil
}

// decodePayload 解析解压后的二进制内容，与游戏 BlueprintData.Import 一致
func (b *Blueprint) decodePayload(r *utils.Reader) error {
	b.BuildingHeader = BuildingHeader{
		Version:          r.Int32(),
		CursorOffsetX:    r.Int32(),
		CursorOffsetY:    r.Int32(),
		CursorTargetArea: r.Int32(),
		DragBoxSizeX:     r.Int32(),
		DragBoxSizeY:     r.Int32(),
		PrimaryAreaIdx:   r.Int32(),
	}
	areas := int(r.Uint8())
	if areas > maxAreas {
		return fmt.Errorf("too many areas: %d", areas)
	}
	if !r.CheckCount(areas, areaSize) {
		return r.Err()
	}
	b.Areas = make([]Area, areas)
	for i := range b.Areas {
		b.Areas[i] = Area{
			Index:              r.Int8(),
			ParentIndex:        r.Int8(),
			TropicAnchor:       r.Int16(),
			AreaSegments:       r.Int16(),
			AnchorLocalOffsetX: r.Int16(),
			AnchorLocalOffsetY: r.Int16(),
			Width:              r.Int16(),
			Height:             r.Int16(),
		}
	}
	buildings := int(r.Int32())
	if buildings > maxBuildings {
		return fmt.Errorf("too many buildings: %d", buildings)
	}
	// 先确认剩余数据放得下这么多建筑再分配，声明的数量本身不能让程序多占内存
	if !r.CheckCount(buildings, minBuildingSize) {
		return r.Err()
	}
	b.Buildings = make([]Building, buildings)
	for i := range b.Buildings {
		if err := b.Buildings[i].parse(r); err != nil {
			return fmt.Errorf("building %d: %w", i, err)
		}
	}
	// 0.10.34+ 建筑数据之后还有尾部(Patch/地改数据), 原样保留
	b.Tail = bytes.Clone(r.Bytes(r.Remaining()))
	if b.BuildingHeader.Version >= 2 {
		return checkTail(b.Tail)
	}
	return r.Err()
}

// checkTail 检查 0.10.34+ 的尾部是否完整，格式见游戏 BPReformData.Import。
// 地改数据以后可能换格式，只检查目前已知的版本 0，内容不解析
func checkTail(tail []byte) error {
	r := utils.NewReader(tail)
	r.Int32() // Patch
	if r.Uint8() == 0 || r.Uint8() != 0 {
		return r.Err()
	}
	rects := int(r.Int32())
	if rects > maxReformRects {
		return fmt.Errorf("too many reform rects: %d", rects)
	}
	if r.CheckCount(rects, reformRectSize) {
		r.Bytes(rects * reformRectSize)
	}
	r.Int32() // customReformColorMask
	// 游戏把负数当成没有颜色
	if colors := int(r.Int32()); colors > 0 && r.CheckCount(colors, 4) {
		r.Bytes(colors * 4)
	}
	return r.Err()
}
