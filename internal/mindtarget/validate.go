// Package mindtarget 校验锁定 MindAR 1.2.5 编译器输出的单目标文件。
package mindtarget

import (
	"errors"
	"math"
	"strconv"
)

const (
	maxTargetEdge     = 1024
	maxLayerEdge      = 262_144
	maxLayerPixels    = maxFileBytes
	maxMatchingLayers = 32
	maxFeaturePoints  = 4096
	descriptorWords   = 21
	maxDescriptorWord = 1<<32 - 1
)

var errShape = errors.New("识别目标的结构、尺寸或特征数据无效")

// Validate 检查单目标结构及资源边界，图像关联正确性由真实识别验证。
func Validate(data []byte, width, height int) error {
	if len(data) == 0 || len(data) > maxFileBytes || width < 1 || height < 1 || width > maxTargetEdge || height > maxTargetEdge {
		return errShape
	}
	d := decoder{data: data}
	value, err := d.value(0)
	if err != nil || d.offset != len(data) {
		return errEncoding
	}
	root, ok := value.(map[string]any)
	if !ok || root["v"] != float64(2) {
		return errShape
	}
	items, ok := root["dataList"].([]any)
	if !ok || len(items) != 1 {
		return errShape
	}
	item, ok := items[0].(map[string]any)
	if !ok {
		return errShape
	}
	image, ok := item["targetImage"].(map[string]any)
	if !ok || image["width"] != float64(width) || image["height"] != float64(height) {
		return errShape
	}
	if !validTracking(item["trackingData"]) || !validMatching(item["matchingData"]) {
		return errShape
	}
	return nil
}

func number(value any, minimum, maximum float64, integral bool) bool {
	n, ok := value.(float64)
	return ok && n >= minimum && n <= maximum && (!integral || math.Trunc(n) == n)
}

func layer(value any) (map[string]any, int, int, bool) {
	m, ok := value.(map[string]any)
	if !ok || !number(m["width"], 1, maxLayerEdge, true) || !number(m["height"], 1, maxLayerEdge, true) {
		return nil, 0, 0, false
	}
	w, h := int(m["width"].(float64)), int(m["height"].(float64))
	valid := w <= maxLayerPixels/h && number(m["scale"], math.SmallestNonzeroFloat64, maxLayerEdge, false)
	return m, w, h, valid
}

func validTracking(value any) bool {
	layers, ok := value.([]any)
	if !ok || len(layers) != 2 {
		return false
	}
	for _, value := range layers {
		m, w, h, valid := layer(value)
		if !valid {
			return false
		}
		pixels, ok := m["data"].([]byte)
		if !ok || len(pixels) != w*h {
			return false
		}
		points, ok := m["points"].([]any)
		if !ok || len(points) > maxFeaturePoints {
			return false
		}
		for _, p := range points {
			point, ok := p.(map[string]any)
			if !ok || !coordinates(point, w, h) {
				return false
			}
		}
	}
	return true
}

func coordinates(m map[string]any, width, height int) bool {
	return number(m["x"], 0, float64(width), false) &&
		number(m["y"], 0, float64(height), false) &&
		m["x"].(float64) < float64(width) && m["y"].(float64) < float64(height)
}

func validMatching(value any) bool {
	layers, ok := value.([]any)
	if !ok || len(layers) < 1 || len(layers) > maxMatchingLayers {
		return false
	}
	for _, value := range layers {
		m, w, h, valid := layer(value)
		if !valid || !matchingPoints(m, "maxima", w, h) || !matchingPoints(m, "minima", w, h) {
			return false
		}
	}
	return true
}

func matchingPoints(m map[string]any, kind string, w, h int) bool {
	points, ok := m[kind+"Points"].([]any)
	if !ok || len(points) > maxFeaturePoints {
		return false
	}
	for _, p := range points {
		point, ok := p.(map[string]any)
		if !ok || !coordinates(point, w, h) || !validDescriptor(point) {
			return false
		}
		if point["maxima"] != (kind == "maxima") {
			return false
		}
	}
	cluster, ok := m[kind+"PointsCluster"].(map[string]any)
	if !ok {
		return false
	}
	return validCluster(cluster["rootNode"], len(points), true)
}

func validDescriptor(point map[string]any) bool {
	if !number(point["scale"], math.SmallestNonzeroFloat64, maxLayerEdge, false) ||
		!number(point["angle"], -2*math.Pi, 2*math.Pi, false) {
		return false
	}
	words, ok := point["descriptors"].([]any)
	if !ok || len(words) != descriptorWords {
		return false
	}
	for _, value := range words {
		if !number(value, 0, maxDescriptorWord, true) {
			return false
		}
	}
	return true
}

func validIndex(value any, count int) bool {
	if str, ok := value.(string); ok {
		if str == "" {
			return false
		}
		for _, digit := range str {
			if digit < '0' || digit > '9' {
				return false
			}
		}
		n, err := strconv.ParseUint(str, 10, 32)
		return err == nil && n < uint64(count)
	}
	return number(value, 0, float64(count-1), true)
}

func validCluster(value any, count int, root bool) bool {
	node, ok := value.(map[string]any)
	if !ok {
		return false
	}
	center, exists := node["centerPointIndex"]
	if !exists || !(root && center == nil) && !validIndex(center, count) {
		return false
	}
	leaf, ok := node["leaf"].(bool)
	if !ok {
		return false
	}
	if leaf {
		return validLeaf(node["pointIndexes"], count)
	}
	children, ok := node["children"].([]any)
	if !ok || len(children) < 1 || len(children) > maxFeaturePoints {
		return false
	}
	for _, child := range children {
		if !validCluster(child, count, false) {
			return false
		}
	}
	return true
}

func validLeaf(value any, count int) bool {
	indexes, ok := value.([]any)
	if !ok || len(indexes) > count {
		return false
	}
	for _, value := range indexes {
		if !number(value, 0, float64(count-1), true) {
			return false
		}
	}
	return true
}
