import type { BrowserContext, Page } from '@playwright/test';

export type Observation = {
  compileCalls: number;
  compiledBytes: number[] | null;
  workerCount: number;
  visibleMatches: number;
  magentaFrames: number;
  cyanFrames: number;
  transparentFrames: number;
  lastFrame: { time: number; rgba: number[]; visible: boolean } | null;
};

async function installObserver(context: BrowserContext, forbidCompile: boolean): Promise<void> {
  await context.addInitScript(forbidCompile => {
    const state = {
      compileCalls: 0, compiledBytes: null, workerCount: 0, visibleMatches: 0,
      magentaFrames: 0, cyanFrames: 0, transparentFrames: 0, lastFrame: null,
    } as any;
    const workers: Worker[] = [];
    Object.assign(window, { __arObservation: state, __arWorkers: workers });
    (window as any).__stillechoObserver = {
      compile() {
        state.compileCalls += 1;
        if (forbidCompile) throw new Error('重开后的扫码路径调用了编译');
      },
      compiled(bytes: Uint8Array) { state.compiledBytes = Array.from(bytes); },
      match(event: any) {
        if (event.visible && event.targetIndex === 0 && event.worldMatrix?.length === 16) state.visibleMatches += 1;
      },
      frame(event: any) {
        state.lastFrame = event;
        const [r, g, b, a] = event.rgba;
        if (a < 10) state.transparentFrames += 1;
        if (a > 200 && r > 170 && b > 170 && g < 100) state.magentaFrames += 1;
        if (a > 200 && g > 170 && b > 170 && r < 100) state.cyanFrames += 1;
      },
    };
    const NativeWorker = window.Worker;
    window.Worker = class extends NativeWorker {
      constructor(url: string | URL, options?: WorkerOptions) {
        super(url, options); state.workerCount += 1; workers.push(this);
      }
    };
  }, forbidCompile);
}

// 只有摄像头画面来自夹具。识别、视频解码和实际 framebuffer 使用应用逻辑。
export async function installCamera(context: BrowserContext, reference: string, forbidCompile: boolean): Promise<void> {
  await installObserver(context, forbidCompile);
  await context.addInitScript(reference => {
    const camera = { visible: false, streams: [] as MediaStream[] };
    Object.assign(window, { __cameraTest: camera });
    navigator.mediaDevices.getUserMedia = async () => {
      const image = new Image(); image.src = reference; await image.decode();
      const canvas = document.createElement('canvas'); canvas.width = 640; canvas.height = 480;
      const context = canvas.getContext('2d')!;
      const draw = () => {
        context.fillStyle = '#ddd'; context.fillRect(0, 0, canvas.width, canvas.height);
        if (camera.visible) {
          const scale = Math.min(256 / image.naturalWidth, 192 / image.naturalHeight);
          const width = image.naturalWidth * scale, height = image.naturalHeight * scale;
          context.drawImage(image, (640 - width) / 2, (480 - height) / 2, width, height);
        }
        requestAnimationFrame(draw);
      };
      draw(); const stream = canvas.captureStream(20); camera.streams.push(stream); return stream;
    };
  }, reference);
}

export async function observe(page: Page): Promise<Observation> {
  return page.evaluate(() => (window as any).__arObservation);
}

export async function showTarget(page: Page, visible: boolean): Promise<void> {
  await page.evaluate(visible => { (window as any).__cameraTest.visible = visible; }, visible);
}

export async function tracksEnded(page: Page): Promise<boolean> {
  return page.evaluate(() => (window as any).__cameraTest.streams.every(
    (stream: MediaStream) => stream.getTracks().every(track => track.readyState === 'ended'),
  ));
}
