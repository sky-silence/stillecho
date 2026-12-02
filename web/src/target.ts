import { decode } from '@msgpack/msgpack';

const MAX_TARGET_BYTES = 4 * 1024 * 1024;
const MAX_CONTAINER_LENGTH = 20_000;
const MAX_DEPTH = 64;
const MAX_NODES = 200_000;
const MAX_UINT32 = 0xffffffff;
const invalid = () => new Error('识别目标文件无法读取，请重新准备。');

function validateTree(value: unknown, depth: number, budget: { nodes: number }): void {
  if (depth > MAX_DEPTH || ++budget.nodes > MAX_NODES) throw invalid();
  if (typeof value === 'number' && !Number.isFinite(value)) throw invalid();
  if (!value || typeof value !== 'object' || value instanceof Uint8Array) return;
  for (const child of Object.values(value)) validateTree(child, depth + 1, budget);
}

function validateIndex(value: unknown, count: number): void {
  if (typeof value === 'string' && !/^(0|[1-9]\d*)$/.test(value)) throw invalid();
  const index = typeof value === 'string' ? Number(value) : value;
  if (!Number.isInteger(index) || (index as number) < 0 || (index as number) >= count) throw invalid();
}

function validateCluster(node: any, count: number, root = true): void {
  if (!node || typeof node.leaf !== 'boolean') throw invalid();
  if (root) { if (node.centerPointIndex !== null) throw invalid(); }
  else validateIndex(node.centerPointIndex, count);
  if (node.leaf) {
    if (!Array.isArray(node.pointIndexes)) throw invalid();
    node.pointIndexes.forEach((index: unknown) => validateIndex(index, count));
  } else {
    if (!Array.isArray(node.children) || !node.children.length) throw invalid();
    node.children.forEach((child: unknown) => validateCluster(child, count, false));
  }
}

function validateMatchingLayer(layer: any): void {
  if (!layer || !Number.isInteger(layer.width) || !Number.isInteger(layer.height) || layer.width < 1 || layer.height < 1 || !(layer.scale > 0)) throw invalid();
  for (const name of ['maxima', 'minima']) {
    const points = layer[`${name}Points`];
    if (!Array.isArray(points)) throw invalid();
    for (const point of points) {
      if (!point || !Number.isFinite(point.x) || !Number.isFinite(point.y) || !Number.isFinite(point.angle) || !(point.scale > 0) || typeof point.maxima !== 'boolean') throw invalid();
      if (!Array.isArray(point.descriptors) || !point.descriptors.length) throw invalid();
      if (!point.descriptors.every((value: number) => Number.isInteger(value) && value >= 0 && value <= MAX_UINT32)) throw invalid();
    }
    validateCluster(layer[`${name}PointsCluster`]?.rootNode, points.length);
  }
}

export function validateTargetBytes(bytes: Uint8Array, dimensions: { width: number; height: number }): void {
  if (!bytes.length || bytes.length > MAX_TARGET_BYTES) throw invalid();
  const root = decode(bytes, { maxArrayLength: MAX_CONTAINER_LENGTH, maxMapLength: 32,
    maxBinLength: MAX_TARGET_BYTES, maxStrLength: 128, maxExtLength: 0 }) as any;
  validateTree(root, 0, { nodes: 0 });
  if (root?.v !== 2 || !Array.isArray(root.dataList) || root.dataList.length !== 1) throw invalid();
  const target = root.dataList[0];
  if (target?.targetImage?.width !== dimensions.width || target?.targetImage?.height !== dimensions.height) throw invalid();
  if (!Array.isArray(target.trackingData) || !target.trackingData.length || !Array.isArray(target.matchingData) || !target.matchingData.length) throw invalid();
  for (const layer of target.trackingData) {
    if (!Number.isInteger(layer.width) || !Number.isInteger(layer.height) || layer.width < 1 || layer.height < 1) throw invalid();
    if (!(layer.data instanceof Uint8Array) || layer.data.length !== layer.width * layer.height) throw invalid();
    if (!Array.isArray(layer.points) || !(layer.scale > 0)) throw invalid();
  }
  target.matchingData.forEach(validateMatchingLayer);
}
