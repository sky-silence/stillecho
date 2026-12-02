import type { ARRecord, PreparedImport } from './types.ts';

type RequestFunction = (url: string, init?: RequestInit) => Promise<Response>;
const ENGINE_VERSION = '1.2.5';
const TARGET_FORMAT_VERSION = 2;

// 保留接口错误信息，页面据此选择继续重试或修正输入。
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

export function applicationUrl(path: string, base: string): string {
  const entry = new URL(base);
  const url = new URL(path, entry);
  if (path.startsWith('/') || url.origin !== entry.origin || !url.pathname.startsWith(entry.pathname)) {
    throw new Error('素材地址超出了当前应用。');
  }
  return url.href;
}

async function readResponse<T>(response: Response): Promise<T> {
  const payload = await response.json().catch(() => null);
  if (!response.ok) {
    const code = typeof payload?.error?.code === 'string' ? payload.error.code : 'UNKNOWN_ERROR';
    const message = typeof payload?.error?.message === 'string' ? payload.error.message : '请求未完成，请重试。';
    throw new ApiError(response.status, code, message);
  }
  if (!payload) throw new Error('服务器返回了无法读取的内容。');
  return payload as T;
}

export async function listRecords(base: string): Promise<ARRecord[]> {
  const response = await fetch(applicationUrl('api/v1/records', base), { cache: 'no-store' });
  const payload = await readResponse<{ items: ARRecord[] }>(response);
  return payload.items;
}

export async function getRecord(id: string, base: string): Promise<ARRecord> {
  return readResponse(await fetch(applicationUrl(`api/v1/records/${encodeURIComponent(id)}`, base), { cache: 'no-store' }));
}

export async function registerRecord(id: string, base: string): Promise<ARRecord> {
  return readResponse(await fetch(applicationUrl(`api/v1/records/${encodeURIComponent(id)}/registration`, base), { method: 'PUT' }));
}

export async function saveRecord(prepared: PreparedImport, base: string, request: RequestFunction = fetch): Promise<ARRecord> {
  const form = new FormData();
  form.set('cover', prepared.cover);
  form.set('video', prepared.video);
  form.set('target', new Blob([new Uint8Array(prepared.target)], { type: 'application/octet-stream' }), 'target.mind');
  form.set('metadata', JSON.stringify({ width: prepared.width, height: prepared.height,
    engineVersion: ENGINE_VERSION, targetFormatVersion: TARGET_FORMAT_VERSION }));
  return readResponse(await request(applicationUrl('api/v1/records', base), {
    method: 'POST', headers: { 'Idempotency-Key': prepared.key }, body: form,
  }));
}
