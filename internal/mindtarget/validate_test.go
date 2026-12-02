package mindtarget

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestValidateAcceptsCompilerShape(t *testing.T) {
	for _, center := range []any{"0", float64(0)} {
		doc := sampleTarget()
		frame := sampleFrame(doc)
		frame["maximaPointsCluster"] = map[string]any{"rootNode": map[string]any{
			"centerPointIndex": nil, "leaf": false,
			"children": []any{map[string]any{"centerPointIndex": center,
				"leaf": true, "pointIndexes": []any{float64(0)}}},
		}}
		if err := Validate(pack(doc), 64, 64); err != nil {
			t.Fatalf("有效的中心索引 %v 被拒绝: %v", center, err)
		}
	}
}

func TestValidateRejectsInvalidTargets(t *testing.T) {
	cases := []struct {
		name string
		edit func(map[string]any)
	}{
		{"version", func(d map[string]any) { d["v"] = float64(1) }},
		{"empty targets", func(d map[string]any) { d["dataList"] = []any{} }},
		{"multiple targets", func(d map[string]any) { d["dataList"] = append(d["dataList"].([]any), sampleItem(d)) }},
		{"dimensions", func(d map[string]any) { sampleItem(d)["targetImage"].(map[string]any)["width"] = float64(12) }},
		{"tracking bytes", func(d map[string]any) { sampleTracking(d)["data"] = []byte{0} }},
		{"tracking point", func(d map[string]any) {
			sampleTracking(d)["points"] = []any{map[string]any{"x": float64(-1), "y": float64(0)}}
		}},
		{"nonfinite scale", func(d map[string]any) { sampleTracking(d)["scale"] = math.Inf(1) }},
		{"descriptor", func(d map[string]any) {
			sampleFrame(d)["maximaPoints"].([]any)[0].(map[string]any)["descriptors"] = []any{float64(1)}
		}},
		{"cluster index", func(d map[string]any) {
			sampleFrame(d)["maximaPointsCluster"].(map[string]any)["rootNode"].(map[string]any)["pointIndexes"] = []any{float64(1)}
		}},
		{"cluster center", func(d map[string]any) {
			sampleFrame(d)["maximaPointsCluster"].(map[string]any)["rootNode"].(map[string]any)["centerPointIndex"] = "-1"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := sampleTarget()
			tc.edit(doc)
			if Validate(pack(doc), 64, 64) == nil {
				t.Fatal("应拒绝无效的目标包")
			}
		})
	}
}

func TestValidateRejectsMalformedMessagePack(t *testing.T) {
	valid := pack(sampleTarget())
	deep := append(bytes.Repeat([]byte{0x91}, 70), 0xc0)
	for _, data := range [][]byte{nil, valid[:len(valid)-1], append(valid, 0),
		{0xdd, 0xff, 0xff, 0xff, 0xff}, {0xdf, 0xff, 0xff, 0xff, 0xff},
		{0xc6, 0xff, 0xff, 0xff, 0xff}, {0xc1}, {0xd4, 0, 0}, deep,
		{0x82, 0xa1, 'v', 2, 0xa1, 'v', 2}} {
		if Validate(data, 64, 64) == nil {
			t.Fatalf("应拒绝非法编码 %x", data[:min(len(data), 16)])
		}
	}
	if Validate(valid, 0, 64) == nil || Validate(valid, 1025, 64) == nil {
		t.Fatal("应拒绝非法请求尺寸")
	}
	if Validate(make([]byte, 4*1024*1024+1), 64, 64) == nil {
		t.Fatal("应拒绝超限输入")
	}
}

func sampleTarget() map[string]any {
	point := map[string]any{"x": float64(12), "y": float64(13), "angle": float64(0),
		"scale": float64(1), "maxima": true, "descriptors": make([]any, 21)}
	for i := range point["descriptors"].([]any) {
		point["descriptors"].([]any)[i] = float64(i)
	}
	root := func(indexes []any) map[string]any {
		return map[string]any{"rootNode": map[string]any{
			"leaf": true, "centerPointIndex": nil, "pointIndexes": indexes}}
	}
	frame := map[string]any{"width": float64(64), "height": float64(64), "scale": float64(1),
		"maximaPoints": []any{point}, "minimaPoints": []any{},
		"maximaPointsCluster": root([]any{float64(0)}), "minimaPointsCluster": root([]any{})}
	tracking := func(size float64) map[string]any {
		return map[string]any{
			"width": size, "height": size, "scale": size / 64,
			"data": make([]byte, int(size*size)), "points": []any{map[string]any{"x": float64(16), "y": float64(16)}}}
	}
	return map[string]any{"v": float64(2), "dataList": []any{map[string]any{
		"targetImage":  map[string]any{"width": float64(64), "height": float64(64)},
		"trackingData": []any{tracking(256), tracking(128)}, "matchingData": []any{frame}}}}
}

func sampleItem(d map[string]any) map[string]any { return d["dataList"].([]any)[0].(map[string]any) }
func sampleFrame(d map[string]any) map[string]any {
	return sampleItem(d)["matchingData"].([]any)[0].(map[string]any)
}
func sampleTracking(d map[string]any) map[string]any {
	return sampleItem(d)["trackingData"].([]any)[0].(map[string]any)
}

// 测试编码器仅生成测试夹具，真实产物另由浏览器闭环检验。
func pack(value any) []byte {
	var buf bytes.Buffer
	writePacked(&buf, value)
	return buf.Bytes()
}

func writePacked(buf *bytes.Buffer, value any) {
	switch v := value.(type) {
	case nil:
		buf.WriteByte(0xc0)
	case bool:
		if v {
			buf.WriteByte(0xc3)
		} else {
			buf.WriteByte(0xc2)
		}
	case float64:
		buf.WriteByte(0xcb)
		binary.Write(buf, binary.BigEndian, v)
	case string:
		buf.WriteByte(0xdb)
		binary.Write(buf, binary.BigEndian, uint32(len(v)))
		buf.WriteString(v)
	case []byte:
		buf.WriteByte(0xc6)
		binary.Write(buf, binary.BigEndian, uint32(len(v)))
		buf.Write(v)
	case []any:
		buf.WriteByte(0xdd)
		binary.Write(buf, binary.BigEndian, uint32(len(v)))
		for _, item := range v {
			writePacked(buf, item)
		}
	case map[string]any:
		buf.WriteByte(0xdf)
		binary.Write(buf, binary.BigEndian, uint32(len(v)))
		for key, item := range v {
			writePacked(buf, key)
			writePacked(buf, item)
		}
	default:
		panic("测试夹具类型不支持")
	}
}
