package utils

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
)

// Reader 按小端序读取内存里的二进制数据，并记住遇到的第一个错误。
// 出错后的读取都返回零值，所以可以连续读一组字段再检查一次 Err；
// 所有长度都先和剩余数据比较再分配内存，数据里声明的长度不能让程序多占内存
type Reader struct {
	data []byte
	off  int
	err  error
}

func NewReader(data []byte) *Reader {
	return &Reader{data: data}
}

// Err 返回第一个错误；数据不够时是 io.ErrUnexpectedEOF
func (r *Reader) Err() error {
	return r.err
}

// Fail 记录调用方发现的数据错误，已有错误时保留原来的
func (r *Reader) Fail(err error) {
	if r.err == nil {
		r.err = err
	}
}

// Remaining 还没有读的字节数
func (r *Reader) Remaining() int {
	return len(r.data) - r.off
}

// Bytes 读取 n 个字节，返回的切片与原数据共用内存
func (r *Reader) Bytes(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 {
		r.err = fmt.Errorf("invalid length %d at offset %d", n, r.off)
		return nil
	}
	if n > r.Remaining() {
		r.err = fmt.Errorf("need %d bytes at offset %d, %d left: %w", n, r.off, r.Remaining(), io.ErrUnexpectedEOF)
		return nil
	}
	b := r.data[r.off : r.off+n : r.off+n]
	r.off += n
	return b
}

func (r *Reader) Uint8() uint8 {
	if b := r.Bytes(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *Reader) Int8() int8 {
	return int8(r.Uint8())
}

func (r *Reader) Int16() int16 {
	if b := r.Bytes(2); b != nil {
		return int16(binary.LittleEndian.Uint16(b))
	}
	return 0
}

func (r *Reader) Int32() int32 {
	if b := r.Bytes(4); b != nil {
		return int32(binary.LittleEndian.Uint32(b))
	}
	return 0
}

func (r *Reader) Int64() int64 {
	if b := r.Bytes(8); b != nil {
		return int64(binary.LittleEndian.Uint64(b))
	}
	return 0
}

func (r *Reader) Float32() float32 {
	return math.Float32frombits(uint32(r.Int32()))
}

func (r *Reader) Float64() float64 {
	return math.Float64frombits(uint64(r.Int64()))
}

// Bool Unity 资源文件里的布尔值占 4 字节
func (r *Reader) Bool() bool {
	return r.Int32() == 1
}

// Int32s 读取 n 个 int32
func (r *Reader) Int32s(n int) []int32 {
	return readSlice(r, n, 4, r.Int32)
}

// Float64s 读取 n 个 float64
func (r *Reader) Float64s(n int) []float64 {
	return readSlice(r, n, 8, r.Float64)
}

func readSlice[T any](r *Reader, n, size int, read func() T) []T {
	if !r.CheckCount(n, size) {
		return nil
	}
	ret := make([]T, n)
	for i := range ret {
		ret[i] = read()
	}
	return ret
}

// CheckCount 检查剩余数据够不够 n 个元素，每个元素至少占 minSize 字节；不够时记为错误
func (r *Reader) CheckCount(n, minSize int) bool {
	if r.err != nil {
		return false
	}
	if n < 0 {
		r.err = fmt.Errorf("invalid count %d at offset %d", n, r.off)
		return false
	}
	if n > r.Remaining()/minSize {
		r.err = fmt.Errorf("count %d at offset %d exceeds the %d bytes left: %w", n, r.off, r.Remaining(), io.ErrUnexpectedEOF)
		return false
	}
	return true
}

// AlignedString 读取 Unity 资源文件的字符串：int32 字节数，内容补齐到 4 字节
func (r *Reader) AlignedString() string {
	n := int(r.Int32())
	s := string(r.Bytes(n))
	r.Bytes(-n & 3)
	return s
}

// DotNetString 读取 .NET BinaryWriter 写的字符串：7 位一组的变长字节数，后面是 UTF-8 内容
func (r *Reader) DotNetString() string {
	var n uint32
	for shift := 0; ; shift += 7 {
		b := r.Uint8()
		// 长度是 int32，最多 5 字节，且第 5 字节只剩 3 位可用
		if shift == 28 && b > 0x07 {
			r.Fail(errors.New("invalid string length encoding"))
		}
		n |= uint32(b&0x7f) << shift
		if r.err != nil {
			return ""
		}
		if b&0x80 == 0 {
			break
		}
	}
	return string(r.Bytes(int(n)))
}

// Struct 按字段顺序读取 Unity 资源文件里的结构体，data 必须是结构体指针
func (r *Reader) Struct(data any) error {
	ref := reflect.ValueOf(data).Elem()
	for i := 0; i < ref.NumField(); i++ {
		field := ref.Field(i)
		switch field.Kind() {
		case reflect.String:
			field.SetString(r.AlignedString())
		case reflect.Int8:
			field.SetInt(int64(r.Int8()))
		case reflect.Int16:
			field.SetInt(int64(r.Int16()))
		case reflect.Int32:
			field.SetInt(int64(r.Int32()))
		case reflect.Int64:
			field.SetInt(r.Int64())
		case reflect.Float32:
			field.SetFloat(float64(r.Float32()))
		case reflect.Bool:
			field.SetBool(r.Bool())
		case reflect.Slice:
			switch field.Type().Elem().Kind() {
			case reflect.Int32:
				field.Set(reflect.ValueOf(r.Int32s(int(r.Int32()))))
			case reflect.Float64:
				field.Set(reflect.ValueOf(r.Float64s(int(r.Int32()))))
			default:
				return fmt.Errorf("unsupported field type %s", field.Type())
			}
		case reflect.Struct:
			if err := r.Struct(field.Addr().Interface()); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported field type %s", field.Type())
		}
		if r.err != nil {
			return r.err
		}
	}
	return nil
}
