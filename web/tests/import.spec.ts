import { expect, test, type Browser, type BrowserContext, type Page, type TestInfo } from '@playwright/test';
import { createHash } from 'node:crypto';
import { mkdir, readFile, readdir } from 'node:fs/promises';
import { resolve } from 'node:path';
import { installCamera, observe } from './camera';
import { LocalServer } from './server';
import { DropCreateResponse } from './drop-response';

const FIXTURES = resolve(import.meta.dirname, 'fixtures');
const COVER_PATH = resolve(FIXTURES, 'target.jpg');
const VIDEO_PATH = resolve(FIXTURES, 'two-colors.mp4');
const COMPILE_TIMEOUT = 100_000;
const RECORDS_PATH = '/api/v1/records';

type Submission = { key: string; cover: string; video: string; target: string };
type StoredRecord = { id: string; width: number; height: number };
type ImportRun = { server: LocalServer; context: BrowserContext; page: Page };

function sha256(bytes: Buffer): string {
  return createHash('sha256').update(bytes).digest('hex');
}

async function captureSubmissions(context: BrowserContext): Promise<void> {
  // 在浏览器取实际 FormData 文件字节，避免 Chromium 省略 multipart postData。
  await context.addInitScript(() => {
    const submissions: Submission[] = [];
    Object.assign(window, { __importSubmissions: submissions });
    const original = window.fetch.bind(window);
    window.fetch = async (input, init) => {
      if (init?.method === 'POST' && init.body instanceof FormData) {
        const form = init.body;
        const hashes: Record<string, string> = {};
        for (const name of ['cover', 'video', 'target']) {
          const bytes = await (form.get(name) as Blob).arrayBuffer();
          const digest = new Uint8Array(await crypto.subtle.digest('SHA-256', bytes));
          hashes[name] = Array.from(digest, byte => byte.toString(16).padStart(2, '0')).join('');
        }
        submissions.push({ key: new Headers(init.headers).get('Idempotency-Key')!,
          cover: hashes.cover, video: hashes.video, target: hashes.target });
      }
      return original(input, init);
    };
  });
}

async function startImport(browser: Browser, testInfo: TestInfo): Promise<ImportRun> {
  const server = new LocalServer(testInfo.outputPath('data'));
  await mkdir(server.dataRoot, { recursive: true });
  const context = await browser.newContext();
  const reference = `data:image/jpeg;base64,${(await readFile(COVER_PATH)).toString('base64')}`;
  await installCamera(context, reference, false);
  await captureSubmissions(context);
  await server.start();
  return { server, context, page: await context.newPage() };
}

async function choosePair(page: Page, url: string): Promise<void> {
  await page.goto(url);
  await page.getByTestId('cover-input').setInputFiles(COVER_PATH);
  await page.getByTestId('video-input').setInputFiles(VIDEO_PATH);
}

async function submissions(page: Page): Promise<Submission[]> {
  return page.evaluate(() => (window as any).__importSubmissions);
}

async function assertStored(run: ImportRun, record: StoredRecord, sent: Submission): Promise<void> {
  const stored = resolve(run.server.dataRoot, 'records', record.id);
  for (const [role, file] of Object.entries({ cover: 'cover.jpg', video: 'video.mp4', target: 'target.mind' })) {
    expect(sha256(await readFile(resolve(stored, file)))).toBe(sent[role as keyof Submission]);
  }
  const list = await run.page.request.get(`${run.server.url}${RECORDS_PATH}`);
  expect((await list.json()).items.map((item: StoredRecord) => item.id)).toEqual([record.id]);
  expect(await readdir(resolve(run.server.dataRoot, 'staging'))).toHaveLength(0);
  expect(await readdir(resolve(run.server.dataRoot, 'records'))).toEqual([record.id]);
}

async function saveEvidence(run: ImportRun, testInfo: TestInfo, extra: object): Promise<void> {
  await testInfo.attach('import-observations.json', {
    body: JSON.stringify({ ...extra, submissions: await submissions(run.page),
      compileCalls: (await observe(run.page)).compileCalls }, null, 2), contentType: 'application/json',
  });
  await testInfo.attach('server.log', { body: run.server.logs, contentType: 'text/plain' });
}

test('服务端保存成功后丢失响应，网页原样重试并接受同记录 200', async ({ browser }, testInfo) => {
  const run = await startImport(browser, testInfo);
  const proxy = new DropCreateResponse(run.server.url);
  try {
    await proxy.start();
    await choosePair(run.page, proxy.url);
    await run.page.getByTestId('prepare-save').click();
    await expect(run.page.getByTestId('prepare-save')).toHaveText('重新保存', { timeout: COMPILE_TIMEOUT });
    expect(proxy.firstReply?.status, proxy.firstReply?.body).toBe(201);
    const firstRecord = JSON.parse(proxy.firstReply!.body) as StoredRecord;
    expect((await observe(run.page)).compileCalls).toBe(1);
    const replayResponse = run.page.waitForResponse(response =>
      response.url().endsWith(RECORDS_PATH) && response.request().method() === 'POST');
    await run.page.getByTestId('prepare-save').click();
    const response = await replayResponse;
    expect(response.status(), await response.text()).toBe(200);
    const replay = await response.json() as StoredRecord;
    expect(replay.id).toBe(firstRecord.id);
    await expect(run.page.getByTestId('status')).toContainText('已保存');
    const sent = await submissions(run.page);
    expect(sent).toHaveLength(2);
    expect(sent[1]).toEqual(sent[0]);
    expect((await observe(run.page)).compileCalls).toBe(1);
    await assertStored(run, replay, sent[0]);
    await saveEvidence(run, testInfo, { firstStatus: 201, replayStatus: 200, recordId: replay.id });
  } finally { await run.context.close(); await proxy.close(); await run.server.stop(); }
});

async function holdFirstCompileResult(context: BrowserContext): Promise<void> {
  await context.addInitScript(() => {
    const gate = { held: false, released: false, terminated: false, release: () => {} };
    Object.assign(window, { __compileGate: gate });
    const NativeWorker = window.Worker;
    let first = true;
    window.Worker = class extends NativeWorker {
      private handler: ((this: Worker, event: MessageEvent) => any) | null = null;
      private gated = false;
      constructor(url: string | URL, options?: WorkerOptions) {
        super(url, options);
        this.gated = first; first = false;
        this.addEventListener('message', event => {
          if (this.gated && event.data.type === 'compileDone') {
            const handler = this.handler;
            gate.held = true;
            gate.release = () => { gate.released = true; handler?.call(this, event); };
          } else this.handler?.call(this, event);
        });
      }
      get onmessage() { return this.handler; }
      set onmessage(handler) { this.handler = handler; }
      terminate() {
        if (this.gated) gate.terminated = true;
        super.terminate();
      }
    };
  });
}

async function rotatedCover(page: Page): Promise<Buffer> {
  const encoded = `data:image/jpeg;base64,${(await readFile(COVER_PATH)).toString('base64')}`;
  const bytes = await page.evaluate(async source => {
    const image = new Image(); image.src = source; await image.decode();
    const canvas = document.createElement('canvas');
    canvas.width = image.naturalHeight; canvas.height = image.naturalWidth;
    const context = canvas.getContext('2d')!;
    context.translate(canvas.width, 0); context.rotate(Math.PI / 2);
    context.drawImage(image, 0, 0);
    const blob = await new Promise<Blob>(resolveBlob => canvas.toBlob(value => resolveBlob(value!), 'image/jpeg', 0.95));
    return Array.from(new Uint8Array(await blob.arrayBuffer()));
  }, encoded);
  return Buffer.from(bytes);
}

test('编译时更换封面并投递旧结果，只保存新封面及其真实目标', async ({ browser }, testInfo) => {
  const run = await startImport(browser, testInfo);
  try {
    await holdFirstCompileResult(run.context);
    await choosePair(run.page, run.server.url);
    await run.page.getByTestId('prepare-save').click();
    await expect.poll(() => run.page.evaluate(() => (window as any).__compileGate.held),
      { timeout: COMPILE_TIMEOUT }).toBe(true);
    const cover = await rotatedCover(run.page);
    await run.page.getByTestId('cover-input').setInputFiles({ name: 'rotated.jpg', mimeType: 'image/jpeg', buffer: cover });
    await expect.poll(() => run.page.evaluate(() => (window as any).__compileGate.terminated)).toBe(true);
    expect(await submissions(run.page)).toHaveLength(0);
    const responsePromise = run.page.waitForResponse(response =>
      response.url().endsWith(RECORDS_PATH) && response.request().method() === 'POST', { timeout: COMPILE_TIMEOUT });
    await run.page.getByTestId('prepare-save').click();
    await expect.poll(async () => (await observe(run.page)).compileCalls).toBe(2);
    await run.page.evaluate(() => (window as any).__compileGate.release());
    const response = await responsePromise;
    expect(response.status(), await response.text()).toBe(201);
    const record = await response.json() as StoredRecord;
    expect({ width: record.width, height: record.height }).toEqual({ width: 768, height: 910 });
    const sent = await submissions(run.page);
    expect(sent).toHaveLength(1);
    expect(sent[0].cover).toBe(sha256(cover));
    expect(sent[0].cover).not.toBe(sha256(await readFile(COVER_PATH)));
    const compiled = (await observe(run.page)).compiledBytes;
    expect(sha256(Buffer.from(compiled!))).toBe(sent[0].target);
    await assertStored(run, record, sent[0]);
    await saveEvidence(run, testInfo, { recordId: record.id, obsoleteResultDelivered: true });
  } finally { await run.context.close(); await run.server.stop(); }
});

for (const failure of [
  { status: 409, code: 'IDEMPOTENCY_CONFLICT', message: '这次提交已用于另一组素材。' },
  { status: 422, code: 'INVALID_MIND', message: '识别目标无法读取。' },
]) {
  test(`${failure.status} ${failure.code} 需显式重新准备，随后真实保存成功`, async ({ browser }, testInfo) => {
    const run = await startImport(browser, testInfo);
    let attempts = 0;
    try {
      await run.page.route(`**${RECORDS_PATH}`, async route => {
        if (route.request().method() !== 'POST' || attempts++ > 0) return route.continue();
        await route.fulfill({ status: failure.status, contentType: 'application/json',
          body: JSON.stringify({ error: { code: failure.code, message: failure.message } }) });
      });
      await choosePair(run.page, run.server.url);
      await run.page.getByTestId('prepare-save').click();
      await expect(run.page.getByTestId('prepare-save')).toHaveText('重新准备并保存', { timeout: COMPILE_TIMEOUT });
      expect(await submissions(run.page)).toHaveLength(1);
      expect((await observe(run.page)).compileCalls).toBe(1);
      expect((await (await run.page.request.get(`${run.server.url}${RECORDS_PATH}`)).json()).items).toHaveLength(0);
      const responsePromise = run.page.waitForResponse(response =>
        response.url().endsWith(RECORDS_PATH) && response.request().method() === 'POST', { timeout: COMPILE_TIMEOUT });
      await run.page.getByTestId('prepare-save').click();
      const response = await responsePromise;
      expect(response.status(), await response.text()).toBe(201);
      const record = await response.json() as StoredRecord;
      const sent = await submissions(run.page);
      expect(sent).toHaveLength(2);
      expect(sent[1].key).not.toBe(sent[0].key);
      expect((await observe(run.page)).compileCalls).toBe(2);
      await assertStored(run, record, sent[1]);
      await saveEvidence(run, testInfo, { simulatedError: failure, recoveryStatus: 201, recordId: record.id });
    } finally { await run.context.close(); await run.server.stop(); }
  });
}

test('422 无效视频要求重选素材，修正后可以真实保存', async ({ browser }, testInfo) => {
  const run = await startImport(browser, testInfo);
  let attempts = 0;
  try {
    await run.page.route(`**${RECORDS_PATH}`, async route => {
      if (route.request().method() !== 'POST' || attempts++ > 0) return route.continue();
      await route.fulfill({ status: 422, contentType: 'application/json',
        body: JSON.stringify({ error: { code: 'INVALID_VIDEO', message: '视频格式无效。' } }) });
    });
    await choosePair(run.page, run.server.url);
    await run.page.getByTestId('prepare-save').click();
    await expect(run.page.getByTestId('prepare-save')).toHaveText('请重新选择素材', { timeout: COMPILE_TIMEOUT });
    await expect(run.page.getByTestId('prepare-save')).toBeDisabled();
    expect(await submissions(run.page)).toHaveLength(1);
    await run.page.getByTestId('video-input').setInputFiles({
      name: 'corrected-video.mp4', mimeType: 'video/mp4', buffer: await readFile(VIDEO_PATH),
    });
    await expect(run.page.getByTestId('prepare-save')).toHaveText('准备并保存');
    const responsePromise = run.page.waitForResponse(response =>
      response.url().endsWith(RECORDS_PATH) && response.request().method() === 'POST', { timeout: COMPILE_TIMEOUT });
    await run.page.getByTestId('prepare-save').click();
    const response = await responsePromise;
    expect(response.status(), await response.text()).toBe(201);
    const record = await response.json() as StoredRecord;
    const sent = await submissions(run.page);
    expect(sent[1].key).not.toBe(sent[0].key);
    await assertStored(run, record, sent[1]);
    await saveEvidence(run, testInfo, { simulatedError: 'INVALID_VIDEO', recordId: record.id });
  } finally { await run.context.close(); await run.server.stop(); }
});
