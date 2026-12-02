import { expect, type APIRequestContext, type Page, type TestInfo } from '@playwright/test';
import { createHash, randomUUID } from 'node:crypto';
import { readFile, readdir, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import type { ARRecord } from '../src/types';

const FIXTURES = resolve(import.meta.dirname, 'fixtures');
const COMPILE_TIMEOUT_MS = 100_000;
const MEDIA_FILES = ['cover.jpg', 'video.mp4', 'target.mind'];

export function recordCard(page: Page, record: ARRecord) {
  return page.locator(`article[data-record-id="${record.id}"]`);
}

export async function createFirst(page: Page, base: string): Promise<ARRecord> {
  await page.goto(base);
  await page.getByLabel('照片封面').setInputFiles(resolve(FIXTURES, 'target.jpg'));
  await page.getByLabel('对应视频').setInputFiles(resolve(FIXTURES, 'two-colors.mp4'));
  const created = page.waitForResponse(response =>
    response.url() === `${base}api/v1/records` && response.request().method() === 'POST',
  { timeout: COMPILE_TIMEOUT_MS });
  await page.getByRole('button', { name: '准备并保存', exact: true }).click();
  const response = await created;
  expect(response.status(), await response.text()).toBe(201);
  await expect(page.getByTestId('status')).toContainText('已保存');
  return response.json();
}

// 已编译素材通过真实上传接口创建独立记录，批量登记阶段再核对三件素材字节。
export async function createAnother(request: APIRequestContext, base: string,
  dataRoot: string, source: ARRecord): Promise<ARRecord> {
  const directory = resolve(dataRoot, 'records', source.id);
  const [cover, video, target] = await Promise.all(MEDIA_FILES.map(name => readFile(resolve(directory, name))));
  const response = await request.post(`${base}api/v1/records`, {
    headers: { Origin: new URL(base).origin, 'Idempotency-Key': randomUUID() },
    multipart: {
      cover: { name: 'cover.jpg', mimeType: 'image/jpeg', buffer: cover },
      video: { name: 'video.mp4', mimeType: 'video/mp4', buffer: video },
      target: { name: 'target.mind', mimeType: 'application/octet-stream', buffer: target },
      metadata: JSON.stringify({ width: source.width, height: source.height,
        engineVersion: source.engineVersion, targetFormatVersion: source.targetFormatVersion }),
    },
  });
  expect(response.status(), await response.text()).toBe(201);
  return response.json();
}

export async function storedMedia(dataRoot: string): Promise<Record<string, string>> {
  const result: Record<string, string> = {};
  for (const id of (await readdir(resolve(dataRoot, 'records'))).sort()) {
    for (const file of MEDIA_FILES) {
      const bytes = await readFile(resolve(dataRoot, 'records', id, file));
      result[`${id}/${file}`] = createHash('sha256').update(bytes).digest('hex');
    }
  }
  return result;
}

export async function loadRecords(request: APIRequestContext, base: string): Promise<ARRecord[]> {
  const response = await request.get(`${base}api/v1/records`);
  expect(response.status()).toBe(200);
  return (await response.json()).items;
}

export async function selectRecords(page: Page, records: ARRecord[]): Promise<void> {
  for (const record of records) await recordCard(page, record).getByRole('checkbox').check();
}

export async function expectRegistered(page: Page, records: ARRecord[]): Promise<void> {
  for (const record of records) {
    await expect(recordCard(page, record).getByTestId('record-open')).toContainText('已登记打印');
    await expect(recordCard(page, record).getByRole('checkbox')).toHaveCount(0);
  }
}

export async function saveBatchEvidence(testInfo: TestInfo, page: Page, proof: object): Promise<void> {
  const jsonPath = testInfo.outputPath('batch-registration.json');
  const imagePath = testInfo.outputPath('batch-registration.png');
  await writeFile(jsonPath, JSON.stringify(proof, null, 2));
  await page.screenshot({ path: imagePath, fullPage: true });
  await testInfo.attach('batch-registration.json', { path: jsonPath, contentType: 'application/json' });
  await testInfo.attach('batch-registration.png', { path: imagePath, contentType: 'image/png' });
}
