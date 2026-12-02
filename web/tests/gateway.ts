import { execFileSync, spawn, type ChildProcess } from 'node:child_process';
import { once } from 'node:events';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { request, type IncomingMessage, type ServerResponse } from 'node:http';
import { createServer } from 'node:https';
import type { AddressInfo } from 'node:net';
import { join, resolve } from 'node:path';

export const GATEWAY_PREFIX = '/app/stillecho-test';
export const TEST_SESSIONS = { alpha: '1001', beta: '1002' } as const;
const ROOT = resolve(import.meta.dirname, '../..');
const PROCESS_TIMEOUT_MS = 15_000;
const GATEWAY_UID = 'x-trim-userid';
const LISTEN_MESSAGE = 'listening unix://';
const LOOPBACK_HOST = '127.0.0.1';

async function tlsCredentials(scratch: string) {
  // 每次生成一张自签测试证书，私钥只放在私有临时目录。
  const keyPath = join(scratch, 'mock-gateway.key');
  const cert = execFileSync('openssl', ['req', '-x509', '-newkey', 'ec', '-pkeyopt',
    'ec_paramgen_curve:P-256', '-nodes', '-days', '1', '-subj', '/CN=localhost',
    '-keyout', keyPath], { stdio: ['ignore', 'pipe', 'pipe'] });
  return { key: await readFile(keyPath), cert };
}

function forward(socketPath: string, incoming: IncomingMessage, response: ServerResponse) {
  // 复现 fnOS 1.2.1102 的实测转发：Host 省略外部端口，Origin 保留完整值。
  const headers = { ...incoming.headers };
  if (headers.host) headers.host = headers.host.replace(/:\d+$/, '');
  delete headers[GATEWAY_UID];
  const session = Object.keys(TEST_SESSIONS).find(name => headers.cookie === `se_session=${name}`);
  if (session) headers[GATEWAY_UID] = TEST_SESSIONS[session as keyof typeof TEST_SESSIONS];
  delete headers.cookie;
  const outgoing = request({ socketPath, path: incoming.url, method: incoming.method, headers }, upstream => {
    response.writeHead(upstream.statusCode ?? 502, upstream.headers);
    upstream.pipe(response);
  });
  outgoing.on('error', () => {
    if (!response.headersSent) response.writeHead(502);
    response.end();
  });
  incoming.pipe(outgoing);
}

async function waitForSocket(child: ChildProcess, getLog: () => string) {
  await new Promise<void>((ready, fail) => {
    const timeout = setTimeout(() => finish(new Error(getLog() || 'Unix Socket 启动超时。')), PROCESS_TIMEOUT_MS);
    function finish(error?: Error) {
      clearTimeout(timeout);
      child.stderr?.off('data', check);
      child.off('exit', exited);
      child.off('error', finish);
      if (error) fail(error);
      else ready();
    }
    function check() { if (getLog().includes(LISTEN_MESSAGE)) finish(); }
    function exited() { finish(new Error(getLog() || 'StillEcho 进程提前退出。')); }
    child.stderr?.on('data', check);
    child.once('exit', exited);
    child.once('error', finish);
  });
}

async function stopApp(child: ChildProcess) {
  if (child.exitCode !== null || child.signalCode !== null || child.pid === undefined) return;
  const timeout = setTimeout(() => child.kill('SIGKILL'), PROCESS_TIMEOUT_MS);
  try {
    const exited = once(child, 'exit');
    child.kill('SIGTERM');
    const [code, signal] = await exited;
    if (code !== 0) throw new Error(`StillEcho 关停失败 ${code}/${signal}。`);
  } finally {
    clearTimeout(timeout);
  }
}

export async function startGateway(dataRoot: string) {
  const scratch = await mkdtemp('/tmp/se-e1-');
  const credentials = await tlsCredentials(scratch).catch(async error => {
    await rm(scratch, { force: true, recursive: true });
    throw error;
  });
  const socketPath = join(scratch, 'app.sock');
  const binary = process.env.STILLECHO_BIN || resolve(ROOT, '.local/bin/stillecho');
  let child: ChildProcess | undefined;
  let log = '';
  const gateway = createServer(credentials, (req, res) => forward(socketPath, req, res));
  async function close() {
    try {
      await Promise.all([
        gateway.listening ? new Promise<void>(done => gateway.close(() => done())) : Promise.resolve(),
        child ? stopApp(child) : Promise.resolve(),
      ]);
    } finally {
      await rm(scratch, { force: true, recursive: true });
    }
  }
  try {
    const listening = once(gateway, 'listening');
    gateway.listen(0, LOOPBACK_HOST);
    await listening;
    const origin = `https://${LOOPBACK_HOST}:${(gateway.address() as AddressInfo).port}`;
    child = spawn(binary, ['-fnos-socket', socketPath, '-fnos-origin', origin,
      '-data-dir', dataRoot, '-web-dir', process.env.STILLECHO_WEB_DIR || resolve(ROOT, 'web/dist')], {
      env: { ...process.env, TRIM_SYS_MACHINE_ID: 'stillecho-browser-test-device' },
      stdio: ['ignore', 'ignore', 'pipe'],
    });
    child.stderr?.on('data', chunk => { log += chunk; });
    await waitForSocket(child, () => log);
    return { origin, close, logs: () => log };
  } catch (error) {
    await close();
    throw error;
  }
}
