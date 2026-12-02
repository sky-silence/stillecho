package mindtarget

import (
	"encoding/binary"
	"errors"
	"math"
	"unicode/utf8"
)

const (
	maxFileBytes   = 4 * 1024 * 1024
	maxDepth       = 64
	maxNodes       = 400_000
	maxCollection  = 65_536
	maxStringBytes = 256
	maxMapEntries  = 64
	maxSafeInteger = 1<<53 - 1
)

var errEncoding = errors.New("识别目标的 MessagePack 编码无效或超限")

type decoder struct {
	data   []byte
	offset int
	nodes  int
}

func (d *decoder) read(size int) ([]byte, error) {
	if size < 0 || size > len(d.data)-d.offset {
		return nil, errEncoding
	}
	result := d.data[d.offset : d.offset+size]
	d.offset += size
	return result, nil
}

func (d *decoder) unsigned(size int) (uint64, error) {
	data, err := d.read(size)
	if err != nil {
		return 0, err
	}
	var value uint64
	for _, part := range data {
		value = value<<8 | uint64(part)
	}
	return value, nil
}

func (d *decoder) value(depth int) (any, error) {
	d.nodes++
	if depth > maxDepth || d.nodes > maxNodes {
		return nil, errEncoding
	}
	data, err := d.read(1)
	if err != nil {
		return nil, err
	}
	tag := data[0]
	switch {
	case tag <= 0x7f:
		return float64(tag), nil
	case tag >= 0xe0:
		return float64(int8(tag)), nil
	case tag >= 0xa0 && tag <= 0xbf:
		return d.text(int(tag & 0x1f))
	case tag >= 0x90 && tag <= 0x9f:
		return d.array(int(tag&0x0f), depth)
	case tag >= 0x80 && tag <= 0x8f:
		return d.object(int(tag&0x0f), depth)
	}
	return d.extended(tag, depth)
}

func (d *decoder) extended(tag byte, depth int) (any, error) {
	switch tag {
	case 0xc0:
		return nil, nil
	case 0xc2, 0xc3:
		return tag == 0xc3, nil
	case 0xca, 0xcb:
		return d.float(tag)
	case 0xcc, 0xcd, 0xce, 0xcf:
		return d.integer(1<<uint(tag-0xcc), false)
	case 0xd0, 0xd1, 0xd2, 0xd3:
		return d.integer(1<<uint(tag-0xd0), true)
	case 0xc4, 0xc5, 0xc6:
		return d.sized(tag, 0xc4, depth)
	case 0xd9, 0xda, 0xdb:
		return d.sized(tag, 0xd9, depth)
	case 0xdc, 0xdd:
		return d.sized(tag, 0xdc, depth)
	case 0xde, 0xdf:
		return d.sized(tag, 0xde, depth)
	default:
		return nil, errEncoding
	}
}

func (d *decoder) integer(size int, signed bool) (any, error) {
	number, err := d.unsigned(size)
	if err != nil {
		return nil, err
	}
	value := float64(number)
	if signed {
		shift := uint(64 - size*8)
		value = float64(int64(number<<shift) >> shift)
	}
	if value > maxSafeInteger || value < -maxSafeInteger {
		return nil, errEncoding
	}
	return value, nil
}

func (d *decoder) float(tag byte) (any, error) {
	size := 4
	if tag == 0xcb {
		size = 8
	}
	data, err := d.read(size)
	if err != nil {
		return nil, err
	}
	var value float64
	if size == 4 {
		value = float64(math.Float32frombits(binary.BigEndian.Uint32(data)))
	} else {
		value = math.Float64frombits(binary.BigEndian.Uint64(data))
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, errEncoding
	}
	return value, nil
}

func (d *decoder) sized(tag, start byte, depth int) (any, error) {
	size := 1 << uint(tag-start)
	if start == 0xdc || start == 0xde {
		size *= 2
	}
	length, err := d.unsigned(size)
	if err != nil || length > uint64(len(d.data)-d.offset) {
		return nil, errEncoding
	}
	switch start {
	case 0xc4:
		return d.read(int(length))
	case 0xd9:
		return d.text(int(length))
	case 0xdc:
		return d.array(int(length), depth)
	case 0xde:
		return d.object(int(length), depth)
	default:
		return nil, errEncoding
	}
}

func (d *decoder) text(length int) (any, error) {
	if length > maxStringBytes {
		return nil, errEncoding
	}
	data, err := d.read(length)
	if err != nil || !utf8.Valid(data) {
		return nil, errEncoding
	}
	return string(data), nil
}

func (d *decoder) array(length, depth int) (any, error) {
	if length > maxCollection || length > len(d.data)-d.offset || length > maxNodes-d.nodes {
		return nil, errEncoding
	}
	items := make([]any, length)
	for i := range items {
		value, err := d.value(depth + 1)
		if err != nil {
			return nil, err
		}
		items[i] = value
	}
	return items, nil
}

func (d *decoder) object(length, depth int) (any, error) {
	if length > maxMapEntries || length > (len(d.data)-d.offset)/2 || length > (maxNodes-d.nodes)/2 {
		return nil, errEncoding
	}
	result := make(map[string]any, length)
	for i := 0; i < length; i++ {
		key, err := d.value(depth + 1)
		name, valid := key.(string)
		if err != nil || !valid {
			return nil, errEncoding
		}
		if _, exists := result[name]; exists {
			return nil, errEncoding
		}
		value, err := d.value(depth + 1)
		if err != nil {
			return nil, err
		}
		result[name] = value
	}
	return result, nil
}
