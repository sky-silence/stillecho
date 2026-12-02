import { expect, test, type BrowserContext, type Page, type Response, type TestInfo } from '@playwright/test';
import { createHash } from 'node:crypto';
import { cp, mkdir, readFile, readdir, stat, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { installCamera, observe, showTarget, tracksEnded } from './camera';
import { LocalServer } from './server';
import { verifyCameraRecovery } from './recovery';

const FIXTURES = resolve(import.meta.dirname, 'fixtures');
const COVER_PATH = resolve(FIXTURES, 'target.jpg');
const VIDEO_PATH = resolve(FIXTURES, 'two-colors.mp4');
const COMPILE_TIMEOUT = 100_000;
const PLAYBACK_TIMEOUT = 30_000;
const RANGE_END = 1023;

type SavedRecord = {
  id: string;
  registeredAt: string | null;
  media: { cover: string; video: string; target: string };
};

function sha256(bytes: Buffer): string {
  return createHash('sha256').update(bytes).digest('hex');
}

async function saveRecord(page: Page, server: LocalServer): Promise<{ record: SavedRecord; targetHash: string }> {
  await page.goto(server.url);
  await page.getByTestId('cover-input').setInputFiles(COVER_PATH);
  await page.getByTestId('video-input').setInputFiles(VIDEO_PATH);
  const created = page.waitForResponse(response =>
    response.request().method() === 'POST' && response.url().endsWith('/api/v1/records'),
  { timeout: COMPILE_TIMEOUT });
  await page.getByTestId('prepare-save').click();
  const response = await created;
  expect(response.status(), await response.text()).toBe(201);
  const record = await response.json() as SavedRecord;
  expect(record.registeredAt).toBeNull();
  const compiled = await observe(page);
  expect(compiled.compiledBytes).not.toBeNull();
  const target = Buffer.from(compiled.compiledBytes!);
  const stored = resolve(server.dataRoot, 'records', record.id);
  expect(sha256(await readFile(resolve(stored, 'cover.jpg')))).toBe(sha256(await readFile(COVER_PATH)));
  expect(sha256(await readFile(resolve(stored, 'video.mp4')))).toBe(sha256(await readFile(VIDEO_PATH)));
  expect(sha256(await readFile(resolve(stored, 'target.mind')))).toBe(sha256(target));
  expect(compiled.compileCalls).toBe(1);
  return { record, targetHash: sha256(target) };
}

async function checkSource(response: Response, record: SavedRecord, targetHash: string): Promise<void> {
  expect(response.status()).toBe(200);
  expect(response.fromServiceWorker()).toBe(false);
  expect(response.headers()['cache-control']).toContain('no-store');
  expect(sha256(await response.body())).toBe(targetHash);
  for (const path of Object.values(record.media)) {
    expect(path.startsWith('/')).toBe(false);
    expect(path).not.toContain('://');
  }
}

async function checkVideoResponse(response: Response): Promise<void> {
  expect([200, 206]).toContain(response.status());
  expect(response.fromServiceWorker()).toBe(false);
  const original = await readFile(VIDEO_PATH);
  const received = await response.body();
  const contentRange = response.headers()['content-range'];
  if (!contentRange) {
    expect(received.equals(original)).toBe(true);
    return;
  }
  const match = contentRange.match(/^bytes (\d+)-(\d+)\/(\d+)$/);
  expect(match).not.toBeNull();
  expect(Number(match![3])).toBe(original.length);
  expect(received.equals(original.subarray(Number(match![1]), Number(match![2]) + 1))).toBe(true);
}

async function verifyPlayback(page: Page): Promise<Buffer> {
  const content = page.getByTestId('content-video');
  await expect(page.getByTestId('status')).toContainText('寻找照片');
  await expect.poll(async () => (await observe(page)).transparentFrames).toBeGreaterThan(0);
  expect(await content.evaluate((video: HTMLVideoElement) => video.paused)).toBe(true);
  await showTarget(page, true);
  await expect.poll(async () => (await observe(page)).visibleMatches, { timeout: PLAYBACK_TIMEOUT }).toBeGreaterThan(0);
  await expect.poll(async () => (await observe(page)).magentaFrames, { timeout: PLAYBACK_TIMEOUT }).toBeGreaterThan(0);
  await expect.poll(async () => (await observe(page)).cyanFrames, { timeout: PLAYBACK_TIMEOUT }).toBeGreaterThan(0);
  const rendered = await page.getByTestId('stage').screenshot();
  expect(await content.evaluate((video: HTMLVideoElement) =>
    video.videoWidth > 0 && video.videoHeight > 0 && video.currentTime > 0
    && video.getVideoPlaybackQuality().totalVideoFrames > 0,
  )).toBe(true);
  await showTarget(page, false);
  await expect.poll(() => content.evaluate((video: HTMLVideoElement) => video.paused)).toBe(true);
  await expect.poll(async () => (await observe(page)).lastFrame?.rgba[3]).toBeLessThan(10);
  const previous = (await observe(page)).visibleMatches;
  // 短视频可能在下一轮轮询前自然播完；从重新显示目标前开始观察真实播放事件。
  const pausedTime = await content.evaluate((video: HTMLVideoElement) => {
    video.addEventListener('playing', () => { video.dataset.resumedPlayback = 'true'; }, { once: true });
    return video.currentTime;
  });
  await showTarget(page, true);
  await expect.poll(async () => (await observe(page)).visibleMatches).toBeGreaterThan(previous);
  await expect(content).toHaveAttribute('data-resumed-playback', 'true');
  await expect.poll(async () => {
    const frame = (await observe(page)).lastFrame;
    return frame?.visible && frame.time !== pausedTime;
  }).toBe(true);
  await page.getByTestId('stop-scan').click();
  await expect.poll(() => tracksEnded(page)).toBe(true);
  return rendered;
}

async function verifyRange(context: BrowserContext, url: string): Promise<void> {
  const response = await context.request.get(url, { headers: { Range: `bytes=0-${RANGE_END}` } });
  const original = await readFile(VIDEO_PATH);
  expect(response.status()).toBe(206);
  expect(response.headers()['content-range']).toBe(`bytes 0-${RANGE_END}/${original.length}`);
  expect((await response.body()).equals(original.subarray(0, RANGE_END + 1))).toBe(true);
  const invalid = await context.request.get(url, { headers: { Range: `bytes=${original.length + 1}-` } });
  expect(invalid.status()).toBe(416);
}

test('保存后真实重启，从同一记录识别并渲染上传视频的两段画面', async ({ browser }, testInfo) => {
  const dataRoot = testInfo.outputPath('data');
  await mkdir(dataRoot, { recursive: true });
  const reference = `data:image/jpeg;base64,${(await readFile(COVER_PATH)).toString('base64')}`;
  const server = new LocalServer(dataRoot);
  let context = await browser.newContext();
  try {
    await server.start();
    await installCamera(context, reference, false);
    const saved = await saveRecord(await context.newPage(), server);
    const oldPid = server.pid;
    await context.close();
    await server.stop();
    await server.start();
    expect(server.pid).not.toBe(oldPid);
    context = await browser.newContext();
    await installCamera(context, reference, true);
    const page = await context.newPage();
    const targetPath = `/api/v1/records/${saved.record.id}/target`;
    const videoPath = `/api/v1/records/${saved.record.id}/video`;
    const targetResponse = page.waitForResponse(response => response.url().endsWith(targetPath));
    const videoResponse = page.waitForResponse(response => response.url().endsWith(videoPath));
    await page.goto(server.url);
    await page.locator(`[data-testid="record-open"][data-record-id="${saved.record.id}"]`).click();
    await page.getByTestId('start-scan').click();
    await checkSource(await targetResponse, saved.record, saved.targetHash);
    const rendered = await verifyPlayback(page);
    await checkVideoResponse(await videoResponse);
    expect(await page.getByTestId('content-video').evaluate((video: HTMLVideoElement) => video.currentSrc)).toBe(`${server.url}${videoPath}`);
    expect((await observe(page)).compileCalls).toBe(0);
    expect(server.logs).toContain(`request GET ${targetPath}`);
    expect(server.logs).toContain(`request GET ${videoPath}`);
    await verifyRange(context, `${server.url}${videoPath}`);
    await verifyCameraRecovery(page);
    expect(await readdir(resolve(dataRoot, 'staging'))).toHaveLength(0);
    await saveEvidence(page, server, rendered, testInfo);
    await verifyRegistrationAndMove(page, server, saved.record.id, testInfo);
  } finally {
    await context.close();
    await server.stop();
  }
});

async function saveEvidence(page: Page, server: LocalServer, rendered: Buffer, testInfo: TestInfo): Promise<void> {
  const evidence = [
    { name: 'server.log', bytes: server.logs, type: 'text/plain' },
    { name: 'ar-observations.json', bytes: JSON.stringify(await observe(page), null, 2), type: 'application/json' },
    { name: 'ar-rendered.png', bytes: rendered, type: 'image/png' },
  ];
  for (const item of evidence) {
    const path = testInfo.outputPath(item.name);
    await writeFile(path, item.bytes);
    await testInfo.attach(item.name, { path, contentType: item.type });
  }
}

async function verifyRegistrationAndMove(page: Page, server: LocalServer, id: string, testInfo: TestInfo): Promise<void> {
  const response = page.waitForResponse(response => response.url().endsWith(`/${id}/registration`));
  await page.getByTestId('register-record').click();
  const registered = await (await response).json() as SavedRecord;
  expect(registered.registeredAt).not.toBeNull();
  await server.stop();
  const restoredRoot = testInfo.outputPath('restored-data');
  await copyStoppedLibrary(server.dataRoot, restoredRoot, id);
  const restored = new LocalServer(restoredRoot);
  try {
    await restored.start();
    await page.goto(restored.url);
    const reloaded = await page.request.get(`${restored.url}/api/v1/records/${id}`);
    expect((await reloaded.json()).registeredAt).toBe(registered.registeredAt);
    await page.locator(`[data-testid="record-open"][data-record-id="${id}"]`).click();
    await page.getByTestId('start-scan').click();
    await showTarget(page, true);
    await expect.poll(async () => (await observe(page)).visibleMatches).toBeGreaterThan(0);
    await expect.poll(async () => (await observe(page)).magentaFrames).toBeGreaterThan(0);
    expect((await observe(page)).compileCalls).toBe(0);
    await page.getByTestId('stop-scan').click();
    await expect.poll(() => tracksEnded(page)).toBe(true);
    await writeFile(testInfo.outputPath('restored-server.log'), restored.logs);
  } finally { await restored.stop(); }
}

async function copyStoppedLibrary(source: string, target: string, id: string): Promise<void> {
  const wal = await stat(resolve(source, 'library.sqlite3-wal')).catch(error => {
    if (error.code === 'ENOENT') return null;
    throw error;
  });
  expect(wal?.size || 0).toBe(0);
  await mkdir(target, { recursive: true });
  await cp(resolve(source, 'library.sqlite3'), resolve(target, 'library.sqlite3'));
  await cp(resolve(source, 'records'), resolve(target, 'records'), { recursive: true });
  for (const name of ['cover.jpg', 'video.mp4', 'target.mind']) {
    const original = await readFile(resolve(source, 'records', id, name));
    const restored = await readFile(resolve(target, 'records', id, name));
    expect(sha256(restored)).toBe(sha256(original));
  }
}
