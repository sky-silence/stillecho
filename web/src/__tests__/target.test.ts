import test from 'node:test';
import assert from 'node:assert/strict';
import { encode } from '@msgpack/msgpack';
import { validateTargetBytes } from '../target.ts';

const target = () => ({ v: 2, dataList: [{ targetImage: { width: 10, height: 10 },
  trackingData: [{ width: 2, height: 2, scale: 0.2, points: [], data: new Uint8Array(4) }],
  matchingData: [{ width: 10, height: 10, scale: 1, maximaPoints: [], minimaPoints: [],
    maximaPointsCluster: { rootNode: { centerPointIndex: null, leaf: true, pointIndexes: [] } },
    minimaPointsCluster: { rootNode: { centerPointIndex: null, leaf: true, pointIndexes: [] } } }],
}] });

test('目标包只接受锁定版本的单目标和一致尺寸', () => {
  assert.doesNotThrow(() => validateTargetBytes(encode(target()), { width: 10, height: 10 }));
  assert.throws(() => validateTargetBytes(encode({ ...target(), v: 1 }), { width: 10, height: 10 }));
  assert.throws(() => validateTargetBytes(encode(target()), { width: 9, height: 10 }));
  assert.throws(() => validateTargetBytes(new TextEncoder().encode('<html>login</html>'), { width: 10, height: 10 }));
});

test('目标灰度长度和超大容器在加载引擎前拒绝', () => {
  const invalid = target();
  invalid.dataList[0].trackingData[0].data = new Uint8Array(1);
  assert.throws(() => validateTargetBytes(encode(invalid), { width: 10, height: 10 }));
  assert.throws(() => validateTargetBytes(new Uint8Array([0xdd, 0xff, 0xff, 0xff, 0xff]), { width: 10, height: 10 }));
});

test('匹配层缺失及簇引用越界在进入 Worker 前拒绝', () => {
  const invalidLayer: any = target();
  invalidLayer.dataList[0].matchingData = [null];
  assert.throws(() => validateTargetBytes(encode(invalidLayer), { width: 10, height: 10 }));
  const invalidIndex: any = target();
  invalidIndex.dataList[0].matchingData[0].maximaPointsCluster.rootNode.pointIndexes = [1];
  assert.throws(() => validateTargetBytes(encode(invalidIndex), { width: 10, height: 10 }));
});
