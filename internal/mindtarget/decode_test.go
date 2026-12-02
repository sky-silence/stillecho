package mindtarget

import (
	"reflect"
	"testing"
)

func TestDecoderAcceptsMessagePackScalarWidths(t *testing.T) {
	cases := []struct {
		encoded []byte
		want    any
	}{
		{[]byte{42}, float64(42)},
		{[]byte{0xff}, float64(-1)},
		{[]byte{0xcc, 200}, float64(200)},
		{[]byte{0xcd, 1, 0}, float64(256)},
		{[]byte{0xce, 0, 1, 0, 0}, float64(65536)},
		{[]byte{0xcf, 0, 0, 0, 1, 0, 0, 0, 0}, float64(1 << 32)},
		{[]byte{0xd0, 0x80}, float64(-128)},
		{[]byte{0xd1, 0xff, 0}, float64(-256)},
		{[]byte{0xd2, 0xff, 0xff, 0, 0}, float64(-65536)},
		{[]byte{0xd3, 0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0}, -float64(1 << 32)},
		{[]byte{0xca, 0x3f, 0x80, 0, 0}, float64(1)},
		{[]byte{0xd9, 1, 'x'}, "x"},
		{[]byte{0xda, 0, 1, 'x'}, "x"},
		{[]byte{0xc4, 1, 7}, []byte{7}},
		{[]byte{0xc5, 0, 1, 7}, []byte{7}},
		{[]byte{0x91, 7}, []any{float64(7)}},
		{[]byte{0xdc, 0, 1, 7}, []any{float64(7)}},
		{[]byte{0x81, 0xa1, 'x', 7}, map[string]any{"x": float64(7)}},
		{[]byte{0xde, 0, 1, 0xa1, 'x', 7}, map[string]any{"x": float64(7)}},
	}
	for _, tc := range cases {
		d := decoder{data: tc.encoded}
		got, err := d.value(0)
		if err != nil || !reflect.DeepEqual(got, tc.want) || d.offset != len(tc.encoded) {
			t.Fatalf("%x 解码为 %v，期望 %v，错误 %v", tc.encoded, got, tc.want, err)
		}
	}
}

func TestDecoderRejectsUnsafeNumbersAndCollections(t *testing.T) {
	inputs := [][]byte{
		{0xcf, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
		{0xd3, 0x80, 0, 0, 0, 0, 0, 0, 0},
		{0xca, 0x7f, 0xc0, 0, 0},
		{0xdb, 0, 0, 1, 1},
		{0x81, 0, 0},
		{0xa1, 0xff},
	}
	for _, input := range inputs {
		d := decoder{data: input}
		if _, err := d.value(0); err == nil {
			t.Fatalf("应拒绝 %x", input)
		}
	}
}

func FuzzValidateNeverPanics(f *testing.F) {
	f.Add(pack(sampleTarget()))
	f.Add([]byte{0xdd, 0xff, 0xff, 0xff, 0xff})
	f.Add([]byte{0x81, 0xa1, 'v', 2})
	f.Fuzz(func(t *testing.T, data []byte) {
		_ = Validate(data, 64, 64)
	})
}
