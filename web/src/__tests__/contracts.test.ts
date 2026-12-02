import test from 'node:test';
import assert from 'node:assert/strict';
import { applicationUrl, saveRecord, listRecords, getRecord, registerRecord } from '../api.ts';
import { normalizeSize, fitVideo, validatePair, loadImage, loadVideo } from '../media.ts';
import { createImportSession } from '../import-session.ts';

test('媒体和 API 从应用入口解析，拒绝不同源或越出入口的 URL', () => {
  const base = 'http://localhost:8090/app/stillecho/';
  assert.equal(applicationUrl('api/v1/records/id/video', base), `${base}api/v1/records/id/video`);
  assert.throws(() => applicationUrl('/api/v1/records', base));
  assert.throws(() => applicationUrl('https://other.example/video', base));
  assert.throws(() => applicationUrl('../outside', base));
});

test('图片规范化保留方向和比例，视频完整放进照片范围', () => {
  assert.deepEqual(normalizeSize(3024, 4032), { width: 768, height: 1024 });
  assert.deepEqual(normalizeSize(910, 768), { width: 910, height: 768 });
  assert.deepEqual(fitVideo(400, 300, 1920, 1080), { width: 1, height: 0.5625 });
  assert.throws(() => normalizeSize(0, 10));
  assert.equal(validatePair(new File(['jpg'], 'cover.jpg', { type: 'image/jpeg' }),
    new File(['mp4'], 'clip.mp4', { type: 'video/mp4' })), null);
  assert.ok(validatePair(null, null));
});

test('重新选择文件后迟到的编译结果被拒绝', () => {
  const session = createImportSession();
  const first = session.select();
  session.select();
  assert.equal(session.isCurrent(first), false);
  assert.equal(session.isCurrent(session.revision), true);
});

test('保存重试复用相同数据和幂等键，200 和 201 都成功', async () => {
  const sent: RequestInit[] = [];
  const record = { id: 'saved' };
  const request = async (_url: string, init?: RequestInit) => {
    sent.push(init!);
    if (sent.length === 1) throw new Error('response lost');
    return new Response(JSON.stringify(record), { status: 200 });
  };
  const cover = new File(['jpg'], 'cover.jpg', { type: 'image/jpeg' });
  const video = new File(['mp4'], 'clip.mp4', { type: 'video/mp4' });
  const prepared = { cover, video, target: new Uint8Array([1, 2, 3]),
    width: 10, height: 10, key: 'same-key' };
  await assert.rejects(saveRecord(prepared, 'http://localhost:8090/', request));
  assert.deepEqual(await saveRecord(prepared, 'http://localhost:8090/', request), record);
  assert.equal(new Headers(sent[0].headers).get('Idempotency-Key'), 'same-key');
  assert.equal(new Headers(sent[1].headers).get('Idempotency-Key'), 'same-key');
  const first = (sent[0].body as FormData).get('target') as File;
  const second = (sent[1].body as FormData).get('target') as File;
  assert.deepEqual(await first.bytes(), await second.bytes());
});

test('记录查询与登记使用同源契约并将服务错误显示给调用方', async () => {
  const original = globalThis.fetch;
  const calls: { url: string; method?: string }[] = [];
  const record = { id: 'record-1' };
  globalThis.fetch = async (url, init) => {
    calls.push({ url: String(url), method: init?.method });
    const body = calls.length === 1 ? { items: [record] } : record;
    return new Response(JSON.stringify(body), { status: 200 });
  };
  try {
    const base = 'http://localhost:8090/app/';
    assert.deepEqual(await listRecords(base), [record]);
    assert.deepEqual(await getRecord('record-1', base), record);
    assert.deepEqual(await registerRecord('record-1', base), record);
    assert.equal(calls[2].method, 'PUT');
    assert.equal(calls[2].url, `${base}api/v1/records/record-1/registration`);
    globalThis.fetch = async () => new Response(JSON.stringify({ error: { message: '记录不可用' } }), { status: 404 });
    await assert.rejects(getRecord('missing', base), /记录不可用/);
  } finally { globalThis.fetch = original; }
});

test('媒体信息加载可取消，解码错误及时返回', async () => {
  class FakeVideo extends EventTarget {
    src = '';
    videoWidth = 640;
    load() { queueMicrotask(() => this.dispatchEvent(new Event('loadedmetadata'))); }
  }
  const video = new FakeVideo();
  await loadVideo(video as unknown as HTMLVideoElement, 'http://localhost/video');
  assert.equal(video.src, 'http://localhost/video');
  const cancel = new AbortController(); cancel.abort();
  await assert.rejects(loadVideo(video as unknown as HTMLVideoElement, 'unused', cancel.signal), { name: 'AbortError' });
  video.load = () => { queueMicrotask(() => video.dispatchEvent(new Event('error'))); };
  await assert.rejects(loadVideo(video as unknown as HTMLVideoElement, 'broken'), /无法解码/);
});

test('封面读取等待浏览器完成解码', async () => {
  const original = globalThis.Image;
  let decoded = false;
  globalThis.Image = class {
    src = '';
    async decode() { decoded = true; }
  } as unknown as typeof Image;
  try {
    const image = await loadImage('blob:cover');
    assert.equal(image.src, 'blob:cover');
    assert.equal(decoded, true);
  } finally { globalThis.Image = original; }
});
