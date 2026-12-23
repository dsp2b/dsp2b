package assets

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/dsp2b/dsp2b-go/pkg/utils"
)

type ProtoSet[T any] struct {
	Type      string
	TableName string
	Signature string
	DataArray []Proto[T]
}

type Proto[T any] struct {
	Name  string
	ID    int32
	SID   string
	Proto T
}

func (p *ProtoSet[T]) Map() map[int32]Proto[T] {
	ret := make(map[int32]Proto[T])
	for _, v := range p.DataArray {
		ret[v.ID] = v
	}
	return ret
}

// protoSetFlag Unity 导出的 MonoBehaviour 文件头
var protoSetFlag = [20]byte{12: 1, 16: 1}

// minProtoSize 一条记录至少有名称长度、ID、SID 长度三个 int32
const minProtoSize = 12

// Load 读取从游戏资源里导出的 ProtoSet 文件（.dat）
func (p *ProtoSet[T]) Load(datFile string) error {
	data, err := os.ReadFile(datFile)
	if err != nil {
		return err
	}
	r := utils.NewReader(data)
	if !bytes.Equal(r.Bytes(len(protoSetFlag)), protoSetFlag[:]) {
		return errors.New("not a ProtoSet file")
	}
	r.Int64()
	p.Type = r.AlignedString()
	p.TableName = r.AlignedString()
	p.Signature = r.AlignedString()
	n := int(r.Int32())
	if !r.CheckCount(n, minProtoSize) {
		return r.Err()
	}
	p.DataArray = make([]Proto[T], n)
	for i := range p.DataArray {
		if err := r.Struct(&p.DataArray[i]); err != nil {
			return fmt.Errorf("record %d: %w", i, err)
		}
	}
	return nil
}
