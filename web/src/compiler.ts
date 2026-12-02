import { Compiler } from 'mind-ar/dist/mindar-image.prod.js';
import CompilerWorker from 'mind-ar/src/image-target/compiler.worker.js?worker';
import { ready } from './engine.ts';
import { normalizeSize } from './media.ts';

const COMPILE_TIMEOUT_MS = 90_000;
type Progress = (value: number) => void;

// 将上游 Worker 拒绝传给外层，确保错误和取消都能结束等待。
class LocalCompiler extends Compiler {
  worker: Worker | null = null;
  failed: (error: unknown) => void;
  constructor(failed: (error: unknown) => void) { super(); this.failed = failed; }
  dispose() { this.worker?.terminate(); this.worker = null; }
  compileTrack({ progressCallback, targetImages, basePercent }: any) {
    return new Promise(resolve => {
      const finish = (error?: unknown, list: unknown[] = []) => {
        this.dispose();
        if (error) this.failed(error);
        resolve(list);
      };
      try {
        this.worker = new CompilerWorker();
        this.worker.onerror = () => finish(new Error('图像编译失败，请换张照片重试。'));
        this.worker.onmessage = ({ data }) => {
          if (data.type === 'progress') progressCallback(basePercent + data.percent * basePercent / 100);
          else if (data.type === 'compileDone') finish(undefined, data.list);
        };
        this.worker.postMessage({ type: 'compile', targetImages });
      } catch (error) { finish(error); }
    });
  }
}

export async function prepareTarget(image: HTMLImageElement, progress: Progress, signal: AbortSignal) {
  window.__stillechoObserver?.compile?.();
  signal.throwIfAborted();
  await ready();
  signal.throwIfAborted();
  const size = normalizeSize(image.naturalWidth, image.naturalHeight);
  const canvas = document.createElement('canvas');
  canvas.width = size.width; canvas.height = size.height;
  canvas.getContext('2d')!.drawImage(image, 0, 0, size.width, size.height);
  let rejectFailure: (error: unknown) => void = () => {};
  const failure = new Promise<never>((_, reject) => { rejectFailure = reject; });
  const compiler = new LocalCompiler(rejectFailure);
  const cancel = () => rejectFailure(new DOMException('已取消准备。', 'AbortError'));
  const timeout = setTimeout(() => rejectFailure(new Error('照片准备超时，请重试。')), COMPILE_TIMEOUT_MS);
  signal.addEventListener('abort', cancel, { once: true });
  try {
    await Promise.race([compiler.compileImageTargets([canvas], progress), failure]);
    signal.throwIfAborted();
    const bytes = new Uint8Array(compiler.exportData());
    window.__stillechoObserver?.compiled?.(new Uint8Array(bytes));
    return { ...size, bytes };
  } finally {
    clearTimeout(timeout); signal.removeEventListener('abort', cancel); compiler.dispose();
  }
}
