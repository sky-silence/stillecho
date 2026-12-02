import test from 'node:test';
import assert from 'node:assert/strict';
import { BatchRegistration } from '../batch-registration.ts';
import type { ARRecord } from '../types.ts';

const FIRST_REGISTRATION = '2026-11-30T09:00:00.000Z';
const NO_CHANGE = () => {};

function record(id: string, registeredAt: string | null = FIRST_REGISTRATION): ARRecord {
  return {
    id, registeredAt, createdAt: '2026-11-29T00:00:00.000Z',
    width: 640, height: 480, engineVersion: '1.2.5', targetFormatVersion: 2,
    media: { cover: `${id}/cover`, video: `${id}/video`, target: `${id}/target` },
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>(done => { resolve = done; });
  return { promise, resolve };
}

test('勾选去重且可取消，完整列表刷新移除已登记和不可见的勾选', () => {
  const batch = new BatchRegistration();
  for (const id of ['pending', 'pending', 'registered', 'hidden', 'cancelled']) batch.setSelected(id, true);
  batch.setSelected('cancelled', false);
  assert.deepEqual([...batch.selected], ['pending', 'registered', 'hidden']);
  batch.reconcile([record('pending', null), record('registered')]);
  assert.deepEqual([...batch.selected], ['pending']);
});

test('多个成功逐条通知并清除成功项勾选，保留服务端首次时间', async () => {
  const batch = new BatchRegistration();
  batch.setSelected('first', true); batch.setSelected('second', true);
  const observed: { id: string; timestamp: string | null; status: string | undefined }[] = [];
  const notifications: boolean[] = [];
  await batch.run(false, async id => record(id), (id, saved) => {
    notifications.push(batch.running);
    if (id && saved) observed.push({ id, timestamp: saved.registeredAt, status: batch.results.get(id)?.status });
  });
  assert.deepEqual(observed, [
    { id: 'first', timestamp: FIRST_REGISTRATION, status: 'success' },
    { id: 'second', timestamp: FIRST_REGISTRATION, status: 'success' },
  ]);
  assert.deepEqual([...batch.selected], []);
  assert.deepEqual([...batch.results.values()].map(result => result.status), ['success', 'success']);
  assert.equal(notifications[0], true); assert.equal(notifications.at(-1), false);
  assert.equal(batch.running, false);
});

test('部分失败继续后续记录，重试只发失败项并保留成功结果和新勾选', async () => {
  const batch = new BatchRegistration();
  for (const id of ['first', 'failed', 'last']) batch.setSelected(id, true);
  await batch.run(false, async id => {
    if (id === 'failed') throw new Error('网络中断');
    return record(id);
  }, NO_CHANGE);
  assert.equal(batch.results.get('last')?.status, 'success');
  assert.deepEqual(batch.results.get('failed'), { status: 'failed', message: '网络中断' });
  assert.deepEqual([...batch.selected], []);
  batch.setSelected('new-selection', true);
  const requests: string[] = [];
  await batch.run(true, async id => { requests.push(id); return record(id); }, NO_CHANGE);
  assert.deepEqual(requests, ['failed']);
  assert.deepEqual([...batch.results.values()].map(result => result.status), ['success', 'success', 'success']);
  assert.deepEqual([...batch.selected], ['new-selection']);
});

test('批次串行冻结勾选且阻止重入，处理中刷新不覆盖结果', async () => {
  const batch = new BatchRegistration();
  batch.setSelected('first', true); batch.setSelected('second', true);
  const first = deferred<ARRecord>();
  const requests: string[] = [];
  const run = batch.run(false, async id => {
    requests.push(id);
    return id === 'first' ? first.promise : record(id);
  }, NO_CHANGE);
  assert.equal(batch.running, true);
  assert.deepEqual(requests, ['first']);
  assert.equal(batch.results.get('first')?.status, 'working');
  assert.equal(batch.results.get('second')?.status, 'waiting');
  batch.setSelected('third', true); batch.setSelected('second', false);
  batch.reconcile([]);
  await batch.run(false, async () => { throw new Error('重复提交'); }, NO_CHANGE);
  assert.deepEqual([...batch.selected], []);
  first.resolve(record('first'));
  await run;
  assert.deepEqual(requests, ['first', 'second']);
  assert.equal(batch.running, false);
});

test('刷新将已落库的失败项改为成功，清除当前账号不可见结果', async () => {
  const batch = new BatchRegistration();
  for (const id of ['lost-response', 'hidden', 'still-pending']) batch.setSelected(id, true);
  await batch.run(false, async () => { throw new Error('响应丢失'); }, NO_CHANGE);
  for (const id of ['lost-response', 'hidden', 'still-pending']) batch.setSelected(id, true);
  batch.reconcile([record('lost-response'), record('still-pending', null)]);
  assert.deepEqual(batch.results.get('lost-response'), { status: 'success' });
  assert.equal(batch.results.has('hidden'), false);
  assert.deepEqual([...batch.selected], ['still-pending']);
  assert.equal(batch.results.get('still-pending')?.status, 'failed');
});

test('新批次使用当前勾选并重置旧批次结果', async () => {
  const batch = new BatchRegistration();
  batch.setSelected('old', true);
  await batch.run(false, async id => record(id), NO_CHANGE);
  batch.setSelected('new', true);
  await batch.run(false, async id => record(id), NO_CHANGE);
  assert.deepEqual([...batch.results.keys()], ['new']);
  assert.equal(batch.results.get('new')?.status, 'success');
});

test('失败记录可重新勾选进入新批次，未勾选时普通提交保留已有结果', async () => {
  const batch = new BatchRegistration(); batch.setSelected('failed', true);
  await batch.run(false, async () => { throw new Error('网络中断'); }, NO_CHANGE);
  const failed = batch.results.get('failed');
  await batch.run(false, async () => { throw new Error('不应发请求'); }, NO_CHANGE);
  assert.equal(batch.results.get('failed'), failed);
  batch.setSelected('failed', true); batch.setSelected('new', true);
  const requests: string[] = [];
  await batch.run(false, async id => { requests.push(id); return record(id); }, NO_CHANGE);
  assert.deepEqual(requests, ['failed', 'new']);
  assert.deepEqual([...batch.selected], []);
  assert.deepEqual([...batch.results.values()].map(result => result.status), ['success', 'success']);
});

test('重试消耗再次勾选的失败项，即使再次失败也保留其他新勾选', async () => {
  const batch = new BatchRegistration(); batch.setSelected('failed', true);
  const fail = async () => { throw new Error('网络中断'); };
  await batch.run(false, fail, NO_CHANGE);
  batch.setSelected('failed', true); batch.setSelected('new', true);
  await batch.run(true, fail, NO_CHANGE);
  assert.deepEqual([...batch.selected], ['new']);
  assert.equal(batch.results.get('failed')?.status, 'failed');
});

test('登记返回其他 ID 或缺失有效登记时间时保留失败项供重试', async () => {
  const invalid = [record('other'), record('pending', null), record('pending', 'invalid')];
  for (const response of invalid) {
    const batch = new BatchRegistration(); batch.setSelected('pending', true);
    const saved: ARRecord[] = [];
    await batch.run(false, async () => response, (_id, value) => { if (value) saved.push(value); });
    assert.equal(batch.results.get('pending')?.status, 'failed');
    assert.equal(batch.selected.has('pending'), false);
    assert.deepEqual(saved, []);
  }
});

test('未知异常提供中文错误提示并可再次重试', async () => {
  const batch = new BatchRegistration(); batch.setSelected('pending', true);
  await batch.run(false, async () => { throw null; }, NO_CHANGE);
  assert.match(batch.results.get('pending')?.message ?? '', /登记.*重试/);
  await batch.run(true, async id => record(id), NO_CHANGE);
  assert.equal(batch.results.get('pending')?.status, 'success');
});

test('显示回调异常保留真实登记结果并继续批次，完成后向调用方报告', async () => {
  const batch = new BatchRegistration();
  batch.setSelected('first', true); batch.setSelected('second', true);
  const displayError = new Error('渲染失败');
  let notifications = 0;
  await assert.rejects(batch.run(false, async id => record(id), () => {
    notifications += 1;
    throw notifications === 1 ? displayError : new Error('后续渲染失败');
  }), displayError);
  assert.equal(batch.results.get('first')?.status, 'success');
  assert.equal(batch.results.get('second')?.status, 'success');
  assert.equal(batch.running, false);
  assert.deepEqual([...batch.selected], []);
});

test('空选择或没有失败项时不会提交且保留已有结果', async () => {
  const batch = new BatchRegistration();
  const unexpected = async () => { throw new Error('不应发请求'); };
  await batch.run(false, unexpected, NO_CHANGE);
  assert.equal(batch.running, false); assert.equal(batch.results.size, 0);
  batch.setSelected('done', true);
  await batch.run(false, async id => record(id), NO_CHANGE);
  await batch.run(true, unexpected, NO_CHANGE);
  await batch.run(false, unexpected, NO_CHANGE);
  assert.equal(batch.results.get('done')?.status, 'success');
});
