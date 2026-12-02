import { expect, test, type BrowserContext, type Page } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { GATEWAY_PREFIX, TEST_SESSIONS, startGateway } from './gateway';

const COVER = resolve(import.meta.dirname, 'fixtures/target.jpg');
const VIDEO = resolve(import.meta.dirname, 'fixtures/two-colors.mp4');
const RECORDS = `${GATEWAY_PREFIX}/api/v1/records`;
const COMPILE_TIMEOUT_MS = 100_000;
const RANGE_LENGTH = 1024;
type SavedRecord = { id: string; registeredAt: string | null; media: Record<'video' | 'cover' | 'target', string> };

async function useSession(context: BrowserContext, origin: string, member: keyof typeof TEST_SESSIONS) {
  await context.addCookies([{ url: origin, name: 'se_session', value: member, secure: true, httpOnly: true }]);
}

async function saveFromPage(page: Page, origin: string, checkWorker = false): Promise<SavedRecord> {
  const entryAssets = ['script', 'stylesheet'].map(type =>
    page.waitForResponse(response => response.url().startsWith(origin + GATEWAY_PREFIX + '/assets/index-')
      && response.request().resourceType() === type));
  await page.goto(origin + GATEWAY_PREFIX);
  for (const asset of await Promise.all(entryAssets)) expect(asset.status(), asset.url()).toBe(200);
  await expect(page).toHaveURL(origin + GATEWAY_PREFIX + '/');
  await expect(page.getByTestId('record-open')).toHaveCount(0);
  await page.getByTestId('cover-input').setInputFiles(COVER);
  await page.getByTestId('video-input').setInputFiles(VIDEO);
  const request = page.waitForResponse(response =>
    response.url() === origin + RECORDS && response.request().method() === 'POST',
  { timeout: COMPILE_TIMEOUT_MS });
  const worker = checkWorker ? page.waitForEvent('worker', { timeout: COMPILE_TIMEOUT_MS }) : undefined;
  await page.getByTestId('prepare-save').click();
  const [response, compiler] = await Promise.all([request, worker]);
  if (compiler) {
    expect(compiler.url()).toMatch(/\/app\/stillecho-test\/assets\/compiler\.worker-[^/]+\.js$/);
  }
  expect(response.status(), await response.text()).toBe(201);
  expect((await response.request().allHeaders()).origin).toBe(origin);
  await expect(page.getByTestId('status')).toContainText('已保存');
  return response.json();
}

async function verifyMedia(context: BrowserContext, origin: string, record: SavedRecord) {
  const mediaUrl = (file: string) => new URL(file, origin + GATEWAY_PREFIX + '/').href;
  const cover = await context.request.get(mediaUrl(record.media.cover));
  expect(cover.status()).toBe(200);
  expect(await cover.body()).toEqual(await readFile(COVER));
  const target = await context.request.get(mediaUrl(record.media.target));
  expect(target.status()).toBe(200);
  expect((await target.body()).length).toBeGreaterThan(0);
  const video = await context.request.get(mediaUrl(record.media.video), {
    headers: { Range: `bytes=0-${RANGE_LENGTH - 1}` },
  });
  const fixture = await readFile(VIDEO);
  expect(video.status()).toBe(206);
  expect(video.headers()['content-range']).toBe(`bytes 0-${RANGE_LENGTH - 1}/${fixture.length}`);
  expect(video.headers()['cache-control']).toContain('no-store');
  expect(await video.body()).toEqual(fixture.subarray(0, RANGE_LENGTH));
}

async function verifyPrivate(context: BrowserContext, origin: string, own: SavedRecord, other: SavedRecord) {
  const listed = await context.request.get(origin + RECORDS);
  expect(listed.status()).toBe(200);
  expect((await listed.json()).items.map((record: SavedRecord) => record.id)).toEqual([own.id]);
  expect((await context.request.get(origin + RECORDS + '/' + other.id)).status()).toBe(404);
  expect((await context.request.put(origin + RECORDS + '/' + other.id + '/registration',
    { headers: { Origin: origin } })).status()).toBe(404);
  for (const file of Object.values(other.media)) {
    const result = await context.request.get(origin + GATEWAY_PREFIX + '/' + file, {
      headers: { Range: `bytes=0-${RANGE_LENGTH - 1}` },
    });
    expect(result.status()).toBe(404);
  }
}

test('模拟飞牛 HTTPS 网关，验证前缀、Worker、媒体 Range 和双账号隔离', async ({ browser }, testInfo) => {
  const gateway = await startGateway(testInfo.outputPath('fnos-data'));
  const alpha = await browser.newContext({ ignoreHTTPSErrors: true });
  const beta = await browser.newContext({ ignoreHTTPSErrors: true });
  try {
    const { origin } = gateway;
    expect((await alpha.request.get(origin + RECORDS)).status()).toBe(401);
    await useSession(alpha, origin, 'alpha');
    await useSession(beta, origin, 'beta');
    const foreignHost = await alpha.request.get(origin + RECORDS, { headers: { Host: 'other.test' } });
    expect(foreignHost.status()).toBe(403);
    const page = await alpha.newPage();
    const requests: URL[] = [];
    alpha.on('request', req => { if (req.url().startsWith(origin)) requests.push(new URL(req.url())); });
    const first = await saveFromPage(page, origin, true);
    const second = await saveFromPage(await beta.newPage(), origin);
    expect(first.id).not.toBe(second.id);
    expect(requests.some(url => /\/assets\/[^/]+\.css$/.test(url.pathname))).toBe(true);
    expect(requests.filter(url => url.pathname !== GATEWAY_PREFIX)
      .every(url => url.pathname.startsWith(GATEWAY_PREFIX + '/'))).toBe(true);
    await verifyMedia(alpha, origin, first);
    await verifyPrivate(alpha, origin, first, second);
    await verifyPrivate(beta, origin, second, first);
    const registration = origin + RECORDS + '/' + first.id + '/registration';
    expect((await alpha.request.put(registration, { headers: { Origin: 'https://other.test' } })).status()).toBe(403);
    expect((await alpha.request.put(registration, { headers: { Origin: origin } })).status()).toBe(200);
    await alpha.clearCookies();
    expect((await alpha.request.get(origin + GATEWAY_PREFIX + '/' + first.media.video)).status()).toBe(401);
    await useSession(alpha, origin, 'beta');
    await page.reload();
    await expect(page.getByTestId('record-open')).toHaveCount(1);
    await expect(page.getByTestId('record-open')).toHaveAttribute('data-record-id', second.id);
  } finally {
    await Promise.all([alpha.close(), beta.close()]);
    await gateway.close();
    await testInfo.attach('fnos-app.log', { body: gateway.logs(), contentType: 'text/plain' });
  }
});
