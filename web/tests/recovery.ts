import { expect, type Page } from '@playwright/test';
import { observe, tracksEnded } from './camera';

export async function verifyCameraRecovery(page: Page): Promise<void> {
  await page.evaluate(() => {
    (window as any).__originalCamera = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices);
    navigator.mediaDevices.getUserMedia = async () => {
      throw new DOMException('测试拒绝相机', 'NotAllowedError');
    };
  });
  await page.getByTestId('start-scan').click();
  await expect(page.getByTestId('status')).toContainText('测试拒绝相机');
  await expect(page.getByTestId('start-scan')).toBeEnabled();
  await expect.poll(() => tracksEnded(page)).toBe(true);
  await verifyLateGrant(page);
  await page.evaluate(() => {
    navigator.mediaDevices.getUserMedia = (window as any).__originalCamera;
  });
  const previousMatches = (await observe(page)).visibleMatches;
  await page.getByTestId('start-scan').click();
  await expect.poll(async () => (await observe(page)).visibleMatches).toBeGreaterThan(previousMatches);
  await verifyWorkerFailure(page);
  await page.evaluate(() => {
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => true });
    document.dispatchEvent(new Event('visibilitychange'));
  });
  await expect.poll(() => tracksEnded(page)).toBe(true);
  await expect(page.getByTestId('start-scan')).toBeEnabled();
}

async function verifyWorkerFailure(page: Page): Promise<void> {
  await page.evaluate(() => {
    const workers = (window as any).__arWorkers as Worker[];
    workers[workers.length - 1].dispatchEvent(new ErrorEvent('error', { message: '测试识别故障' }));
  });
  await expect(page.getByTestId('status')).toContainText('识别运行失败');
  await expect.poll(() => tracksEnded(page)).toBe(true);
  await expect(page.getByTestId('start-scan')).toBeEnabled();
  const previousMatches = (await observe(page)).visibleMatches;
  await page.getByTestId('start-scan').click();
  await expect.poll(async () => (await observe(page)).visibleMatches).toBeGreaterThan(previousMatches);
}

async function verifyLateGrant(page: Page): Promise<void> {
  const previousStreams = await page.evaluate(() => (window as any).__cameraTest.streams.length);
  await page.evaluate(() => {
    navigator.mediaDevices.getUserMedia = () => new Promise(resolve => {
      (window as any).__releaseCamera = async () => resolve(await (window as any).__originalCamera());
    });
  });
  await page.getByTestId('start-scan').click();
  await expect.poll(() => page.evaluate(() => typeof (window as any).__releaseCamera)).toBe('function');
  await page.getByTestId('stop-scan').click();
  await page.evaluate(() => (window as any).__releaseCamera());
  await expect.poll(() => page.evaluate(() => (window as any).__cameraTest.streams.length)).toBeGreaterThan(previousStreams);
  await expect.poll(() => tracksEnded(page)).toBe(true);
  await expect(page.getByTestId('start-scan')).toBeEnabled();
}
