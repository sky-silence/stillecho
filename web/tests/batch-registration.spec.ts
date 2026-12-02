import { expect, test, type Browser, type BrowserContext, type Page, type TestInfo } from '@playwright/test';
import { mkdir } from 'node:fs/promises';
import type { ARRecord } from '../src/types';
import { LocalServer } from './server';
import { GATEWAY_PREFIX, TEST_SESSIONS, startGateway } from './gateway';
import { createAnother, createFirst, expectRegistered, loadRecords, recordCard,
  saveBatchEvidence, selectRecords, storedMedia } from './batch-registration';

const RECORDS_PATH = '/api/v1/records';
type BatchRun = { server: LocalServer; context: BrowserContext; page: Page; records: ARRecord[]; base: string };

async function startBatch(browser: Browser, testInfo: TestInfo): Promise<BatchRun> {
  const server = new LocalServer(testInfo.outputPath('data'));
  await mkdir(server.dataRoot, { recursive: true });
  await server.start();
  const context = await browser.newContext();
  const page = await context.newPage();
  const base = `${server.url}/`;
  try {
    const first = await createFirst(page, base);
    const second = await createAnother(context.request, base, server.dataRoot, first);
    const third = await createAnother(context.request, base, server.dataRoot, first);
    await page.getByRole('button', { name: '刷新', exact: true }).click();
    await expect(page.getByTestId('record-open')).toHaveCount(3);
    return { server, context, page, records: [first, second, third], base };
  } catch (error) { await context.close(); await server.stop(); throw error; }
}

function captureWrites(page: Page): string[] {
  const requests: string[] = [];
  page.on('request', request => {
    if (['POST', 'PUT'].includes(request.method())) requests.push(`${request.method()} ${new URL(request.url()).pathname}`);
  });
  return requests;
}

async function registerBatch(page: Page): Promise<void> {
  await page.getByRole('region', { name: '我的照片' }).getByRole('button', { name: '登记已打印', exact: true }).click();
}

test('F08 多选成功后刷新与重启保留登记，素材字节及首次登记时间保持', async ({ browser }, testInfo) => {
  const run = await startBatch(browser, testInfo);
  const { page, records, server, context } = run;
  try {
    const originalMedia = await storedMedia(server.dataRoot);
    const writes = captureWrites(page);
    await expect(page.getByRole('region', { name: '我的照片' }).getByRole('button', { name: '登记已打印', exact: true })).toBeDisabled();
    await selectRecords(page, records.slice(0, 2));
    await registerBatch(page);
    await expectRegistered(page, records.slice(0, 2));
    await expect(recordCard(page, records[0])).toContainText('登记成功');
    await expect(recordCard(page, records[1])).toContainText('登记成功');
    await expect(recordCard(page, records[2]).getByRole('checkbox')).not.toBeChecked();
    await expect(recordCard(page, records[2]).getByTestId('record-open')).toContainText('待登记');
    const firstResult = await loadRecords(context.request, run.base);
    for (const record of records.slice(0, 2)) {
      const response = await context.request.put(`${run.base}api/v1/records/${record.id}/registration`,
        { headers: { Origin: server.url } });
      expect(response.status()).toBe(200);
      expect((await response.json()).registeredAt).toBe(firstResult.find(item => item.id === record.id)!.registeredAt);
    }
    await recordCard(page, records[2]).getByTestId('record-open').click();
    await page.getByTestId('register-record').click();
    await expectRegistered(page, records);
    await page.getByRole('button', { name: '刷新', exact: true }).click();
    await expectRegistered(page, records);
    const persisted = await loadRecords(context.request, run.base);
    const previousPid = server.pid;
    await server.stop();
    await server.start();
    expect(server.pid).not.toBe(previousPid);
    await page.goto(`${server.url}/`);
    await expectRegistered(page, records);
    expect(await loadRecords(context.request, `${server.url}/`)).toEqual(persisted);
    expect(await storedMedia(server.dataRoot)).toEqual(originalMedia);
    expect(writes.sort()).toEqual(records.map(record => `PUT ${RECORDS_PATH}/${record.id}/registration`).sort());
    await saveBatchEvidence(testInfo, page, { firstResult, persisted, writes, mediaHashes: originalMedia,
      previousPid, restartedPid: server.pid, serverLog: server.logs });
  } finally { await context.close(); await server.stop(); }
});

test('F08 部分失败与成功后丢响应保留逐条结果，只重试失败项并保留首次时间', async ({ browser }, testInfo) => {
  const run = await startBatch(browser, testInfo);
  const { page, records, server, context } = run;
  const attempts: Record<string, number> = {};
  let committed: ARRecord | undefined;
  try {
    const originalMedia = await storedMedia(server.dataRoot);
    await page.route('**/registration', async route => {
      const id = new URL(route.request().url()).pathname.split('/').at(-2)!;
      attempts[id] = (attempts[id] || 0) + 1;
      if (id === records[1].id && attempts[id] === 1) {
        return route.fulfill({ status: 503, contentType: 'application/json',
          body: JSON.stringify({ error: { code: 'SERVICE_UNAVAILABLE', message: '服务暂时不可用，请重试。' } }) });
      }
      if (id === records[2].id && attempts[id] === 1) {
        const response = await route.fetch();
        expect(response.status()).toBe(200);
        committed = await response.json();
        return route.fulfill({ response, body: '{' });
      }
      return route.continue();
    });
    await selectRecords(page, records);
    await registerBatch(page);
    await expect(recordCard(page, records[0])).toContainText('登记成功');
    await expect(recordCard(page, records[1])).toContainText('登记未确认');
    await expect(recordCard(page, records[2])).toContainText('登记未确认');
    await expect(page.getByRole('button', { name: '重试失败项', exact: true })).toBeEnabled();
    const partial = await loadRecords(context.request, run.base);
    expect(partial.find(record => record.id === records[1].id)!.registeredAt).toBeNull();
    expect(committed?.registeredAt).toBeTruthy();
    const partialImage = testInfo.outputPath('partial-results.png');
    await page.screenshot({ path: partialImage, fullPage: true });
    await testInfo.attach('partial-results.png', { path: partialImage, contentType: 'image/png' });
    await expect(page.getByTestId('status')).toContainText('打印登记已保存');
    await page.getByRole('button', { name: '重试失败项', exact: true }).click();
    await expectRegistered(page, records);
    const final = await loadRecords(context.request, run.base);
    expect(final.find(record => record.id === records[2].id)!.registeredAt).toBe(committed!.registeredAt);
    expect(final.find(record => record.id === records[0].id)!.registeredAt).toBe(partial.find(record => record.id === records[0].id)!.registeredAt);
    expect(attempts).toEqual({ [records[0].id]: 1, [records[1].id]: 2, [records[2].id]: 2 });
    expect(await storedMedia(server.dataRoot)).toEqual(originalMedia);
    await page.reload();
    await expectRegistered(page, records);
    await saveBatchEvidence(testInfo, page, { partial, committedBeforeLostResponse: committed, final, attempts, mediaHashes: originalMedia });
  } finally { await context.close(); await server.stop(); }
});

async function useSession(context: BrowserContext, origin: string, member: keyof typeof TEST_SESSIONS) {
  await context.addCookies([{ url: origin, name: 'se_session', value: member, secure: true, httpOnly: true }]);
}

test('F08 模拟网关当前账号批量登记，切换账号后旧选择逐条拒绝且记录隔离', async ({ browser }, testInfo) => {
  const dataRoot = testInfo.outputPath('fnos-data');
  const gateway = await startGateway(dataRoot);
  const alpha = await browser.newContext({ ignoreHTTPSErrors: true });
  const beta = await browser.newContext({ ignoreHTTPSErrors: true });
  const base = `${gateway.origin}${GATEWAY_PREFIX}/`;
  try {
    await useSession(alpha, gateway.origin, 'alpha');
    await useSession(beta, gateway.origin, 'beta');
    const page = await alpha.newPage();
    const first = await createFirst(page, base);
    const second = await createAnother(alpha.request, base, dataRoot, first);
    const foreign = await createAnother(beta.request, base, dataRoot, first);
    await page.getByRole('button', { name: '刷新', exact: true }).click();
    await expect(page.getByTestId('record-open')).toHaveCount(2);
    await selectRecords(page, [first, second]);
    await useSession(alpha, gateway.origin, 'beta');
    await registerBatch(page);
    await expect(recordCard(page, first)).toContainText('登记未确认');
    await expect(recordCard(page, second)).toContainText('登记未确认');
    expect((await loadRecords(beta.request, base)).map(record => record.id)).toEqual([foreign.id]);
    await useSession(alpha, gateway.origin, 'alpha');
    expect((await loadRecords(alpha.request, base)).every(record => record.registeredAt === null)).toBe(true);
    await page.getByRole('button', { name: '重试失败项', exact: true }).click();
    await expectRegistered(page, [first, second]);
    const pending = await createAnother(alpha.request, base, dataRoot, first);
    await page.getByRole('button', { name: '刷新', exact: true }).click();
    await selectRecords(page, [pending]);
    const owned = await loadRecords(alpha.request, base);
    const other = await loadRecords(beta.request, base);
    expect(other[0].registeredAt).toBeNull();
    const refreshEvidence = await verifyRefreshAfterAccountChange(page, alpha, gateway.origin,
      [first, second, pending], foreign, testInfo);
    await saveBatchEvidence(testInfo, page, { ownerRecords: owned, otherRecords: other, refreshEvidence, serverLog: gateway.logs() });
  } finally { await Promise.all([alpha.close(), beta.close()]); await gateway.close(); }
});

async function verifyRefreshAfterAccountChange(page: Page, context: BrowserContext, origin: string,
  previous: ARRecord[], current: ARRecord, testInfo: TestInfo) {
  const refresh = page.getByRole('button', { name: '刷新', exact: true });
  await expect(page.locator('#selection-count')).toHaveText('已选 1 张');
  await useSession(context, origin, 'beta');
  await refresh.click();
  await expect(page.getByTestId('record-open')).toHaveCount(1);
  for (const record of previous) await expect(recordCard(page, record)).toHaveCount(0);
  await expect(page.locator('#selection-count')).toHaveText('已选 0 张');
  await expect(page.locator('#batch-status')).toBeEmpty();
  await expect(page.locator('#record-preview')).toBeHidden();
  expect(await page.locator('#record-preview').getAttribute('src')).toBeNull();
  await expect(page.getByTestId('start-scan')).toBeDisabled();
  await expect(page.getByTestId('register-record')).toBeDisabled();
  await recordCard(page, current).getByRole('checkbox').check();
  await recordCard(page, current).getByTestId('record-open').click();
  await expect(page.locator('#record-preview')).toBeVisible();
  await context.clearCookies();
  const unauthenticated = page.waitForResponse(response =>
    response.url() === `${origin}${GATEWAY_PREFIX}${RECORDS_PATH}` && response.request().method() === 'GET');
  await refresh.click();
  const expiredStatus = (await unauthenticated).status();
  expect(expiredStatus).toBe(401);
  await expect(page.getByTestId('record-open')).toHaveCount(0);
  await expect(page.locator('#selection-count')).toHaveText('已选 0 张');
  await expect(page.locator('#register-batch')).toBeDisabled();
  await expect(page.locator('#record-preview')).toBeHidden();
  await expect(page.getByTestId('start-scan')).toBeDisabled();
  await expect(page.getByTestId('register-record')).toBeDisabled();
  const expiredRecordCount = await page.getByTestId('record-open').count();
  const expiredSelection = await page.locator('#selection-count').textContent();
  const expiredImage = testInfo.outputPath('session-expired.png');
  await page.screenshot({ path: expiredImage, fullPage: true });
  await testInfo.attach('session-expired.png', { path: expiredImage, contentType: 'image/png' });
  await useSession(context, origin, 'beta');
  await refresh.click();
  await expect(page.getByTestId('record-open')).toHaveCount(1);
  await expect(recordCard(page, current).getByRole('checkbox')).not.toBeChecked();
  await expect(recordCard(page, current).getByTestId('record-open')).toContainText('待登记');
  return { expiredStatus, expiredRecordCount, expiredSelection, restoredRecordId: current.id };
}
