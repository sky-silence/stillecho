import { createServer, request, type IncomingMessage, type Server, type ServerResponse } from 'node:http';
import type { AddressInfo } from 'node:net';

type BackendReply = { status: number; body: string };
const RECORDS_PATH = '/api/v1/records';

// 逐字节转发真实 multipart，在上游提交成功后截断第一笔 JSON 响应。
export class DropCreateResponse {
  private server?: Server;
  private creates = 0;
  firstReply?: BackendReply;
  url = '';

  constructor(private readonly upstream: string) {}

  async start(): Promise<void> {
    this.server = createServer((incoming, outgoing) => this.forward(incoming, outgoing));
    await new Promise<void>((resolveStarted, reject) => {
      this.server!.once('error', reject);
      this.server!.listen(0, '127.0.0.1', resolveStarted);
    });
    this.url = `http://127.0.0.1:${(this.server.address() as AddressInfo).port}`;
  }

  async close(): Promise<void> {
    const server = this.server;
    if (!server) return;
    await new Promise<void>((resolveClosed, reject) => {
      server.close(error => error ? reject(error) : resolveClosed());
      server.closeIdleConnections();
    });
  }

  private forward(incoming: IncomingMessage, outgoing: ServerResponse): void {
    const rawPath = incoming.url || '';
    if (!rawPath.startsWith('/') || rawPath.startsWith('//')) {
      outgoing.writeHead(403); outgoing.end('Invalid upstream path'); return;
    }
    let target: URL;
    try { target = new URL(rawPath, this.upstream); }
    catch { outgoing.writeHead(403); outgoing.end('Invalid upstream path'); return; }
    if (target.origin !== new URL(this.upstream).origin) {
      outgoing.writeHead(403); outgoing.end('Invalid upstream path'); return;
    }
    const headers = { ...incoming.headers, host: target.host };
    // 测试反代提供同源页面，转换到已验证的 Go 回环入口。
    if (headers.origin === this.url) headers.origin = target.origin;
    const discard = incoming.method === 'POST' && target.pathname === RECORDS_PATH && this.creates++ === 0;
    const forwarded = request(target, { method: incoming.method, headers }, response => {
      if (discard) {
        const chunks: Buffer[] = [];
        response.on('data', chunk => chunks.push(Buffer.from(chunk)));
        response.once('end', () => {
          const body = Buffer.concat(chunks);
          this.firstReply = { status: response.statusCode!, body: body.toString('utf8') };
          // 已交付响应头及部分内容后断开，排除 Chrome 的透明网络重传。
          outgoing.writeHead(response.statusCode!, {
            'Content-Type': 'application/json', 'Content-Length': body.length,
            'Cache-Control': 'private, no-store', Connection: 'close',
          });
          outgoing.end(body.subarray(0, 1));
        });
      } else {
        outgoing.writeHead(response.statusCode!, response.headers);
        response.pipe(outgoing);
      }
      response.once('error', error => outgoing.destroy(error));
    });
    forwarded.once('error', error => outgoing.destroy(error));
    incoming.once('error', error => forwarded.destroy(error));
    incoming.pipe(forwarded);
  }
}
