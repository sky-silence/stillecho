import { spawn, type ChildProcessWithoutNullStreams } from 'node:child_process';
import { access } from 'node:fs/promises';
import { resolve } from 'node:path';

const START_TIMEOUT = 15_000;
const STOP_TIMEOUT = 15_000;
const ROOT = resolve(import.meta.dirname, '../..');

// 每次启动使用真实可执行文件和相同数据目录，保留日志作失败诊断。
export class LocalServer {
  private child?: ChildProcessWithoutNullStreams;
  private output = '';
  url = '';

  constructor(readonly dataRoot: string) {}

  get pid(): number | undefined { return this.child?.pid; }
  get logs(): string { return this.output; }

  async start(): Promise<void> {
    const binary = process.env.STILLECHO_BIN || resolve(ROOT, '.local/bin/stillecho');
    await access(binary);
    this.output = '';
    this.child = spawn(binary, [
      '-listen', '127.0.0.1:0', '-data-dir', this.dataRoot,
      '-web-dir', process.env.STILLECHO_WEB_DIR || resolve(ROOT, 'web/dist'),
    ], { stdio: 'pipe', cwd: ROOT });
    await new Promise<void>((resolveStarted, reject) => {
      const timeout = setTimeout(() => reject(new Error(this.output || '服务启动超时')), START_TIMEOUT);
      const receive = (chunk: Buffer) => {
        this.output += chunk.toString();
        const match = this.output.match(/listening (http:\/\/127\.0\.0\.1:\d+)/);
        if (match) {
          this.url = match[1];
          clearTimeout(timeout);
          resolveStarted();
        }
      };
      this.child!.stdout.on('data', receive);
      this.child!.stderr.on('data', receive);
      this.child!.once('error', error => { clearTimeout(timeout); reject(error); });
      this.child!.once('exit', code => {
        clearTimeout(timeout);
        reject(new Error(`服务提前退出 ${code}\n${this.output}`));
      });
    });
  }

  async stop(): Promise<void> {
    const child = this.child;
    if (!child || child.exitCode !== null || child.signalCode !== null) return;
    await new Promise<void>((resolveStopped, reject) => {
      const timeout = setTimeout(() => {
        child.kill('SIGKILL');
        reject(new Error(`服务关停超时\n${this.output}`));
      }, STOP_TIMEOUT);
      child.once('exit', (code, signal) => {
        clearTimeout(timeout);
        if (code === 0 || signal === 'SIGTERM') resolveStopped();
        else reject(new Error(`服务关停失败 ${code}/${signal}\n${this.output}`));
      });
      child.kill('SIGTERM');
    });
  }
}
