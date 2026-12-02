import { Controller, ready } from './engine.ts';
import { createCamera } from './camera.ts';
import { createArView } from './ar-view.ts';
import { createPlaybackSession } from './playback.ts';
import { validateTargetBytes } from './target.ts';
import type { ArController, StatusCallback, TargetUpdate } from './types.ts';

const TARGET_INDEX = 0;
const MAX_TARGET_BYTES = 4 * 1024 * 1024;
const TRACKING_OPTIONS = { maxTrack: 1, warmupTolerance: 3, missTolerance: 5 };
type Target = { url: string; width: number; height: number };

async function readTarget(target: Target, signal: AbortSignal): Promise<ArrayBuffer> {
  const response = await fetch(target.url, { signal, cache: 'no-store' });
  if (!response.ok || response.headers.get('Content-Type')?.split(';')[0] !== 'application/octet-stream') {
    throw new Error('识别目标读取失败，请重新打开这条记录。');
  }
  if (Number(response.headers.get('Content-Length')) > MAX_TARGET_BYTES) throw new Error('识别目标超出大小限制。');
  const bytes = await response.arrayBuffer();
  signal.throwIfAborted();
  validateTargetBytes(new Uint8Array(bytes), target);
  return bytes;
}

function warmUp(controller: ArController, feed: HTMLVideoElement, signal: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    const cancelled = () => reject(new DOMException('扫描已取消', 'AbortError'));
    signal.addEventListener('abort', cancelled, { once: true });
    if (signal.aborted) cancelled();
    Promise.resolve().then(() => controller.dummyRun(feed)).then(resolve, reject)
      .finally(() => signal.removeEventListener('abort', cancelled));
  });
}

function configureController(feed: HTMLVideoElement, target: Target, bytes: ArrayBuffer,
  update: (event: TargetUpdate) => void, failure: () => void): ArController {
  const controller: ArController = new Controller({ inputWidth: feed.videoWidth, inputHeight: feed.videoHeight, onUpdate: update, ...TRACKING_OPTIONS });
  try {
    controller.worker?.addEventListener('error', failure);
    controller.worker?.addEventListener('messageerror', failure);
    const dimensions = controller.addImageTargetsFromBuffer(bytes).dimensions;
    if (dimensions.length !== 1 || dimensions[0][0] !== target.width || dimensions[0][1] !== target.height) throw new Error('识别目标尺寸不一致。');
    return controller;
  } catch (error) {
    controller.dispose(); controller.worker?.terminate(); throw error;
  }
}

export function startArSession(container: HTMLElement, target: Target, video: HTMLVideoElement, onStatus: StatusCallback) {
  const cancellation = new AbortController();
  const playback = createPlaybackSession(video, onStatus);
  const camera = createCamera(container, cancellation.signal);
  let controller: ArController | null = null;
  let view: ReturnType<typeof createArView> | null = null;
  let visible = false, stopped = false;
  const handleRuntimeFailure = (event: PromiseRejectionEvent) => {
    if (!stopped) { stop(); onStatus('error', event.reason); }
  };
  const handleWorkerFailure = () => {
    if (!stopped) { stop(); onStatus('error', new Error('照片识别运行失败，请停止后重试。')); }
  };
  window.addEventListener('unhandledrejection', handleRuntimeFailure);
  function stop() {
    if (stopped) return;
    stopped = true; window.removeEventListener('unhandledrejection', handleRuntimeFailure);
    cancellation.abort(); playback.stop(); camera.stop();
    controller?.worker?.removeEventListener('error', handleWorkerFailure);
    controller?.worker?.removeEventListener('messageerror', handleWorkerFailure);
    controller?.stopProcessVideo(); controller?.dispose(); controller?.worker?.terminate();
    view?.dispose();
  }
  function update({ type, targetIndex, worldMatrix }: TargetUpdate) {
    if (stopped || type !== 'updateMatrix' || targetIndex !== TARGET_INDEX) return;
    view?.update(worldMatrix);
    const found = Boolean(worldMatrix);
    window.__stillechoObserver?.match?.({ targetIndex, visible: found, worldMatrix });
    if (found && !visible) void playback.found();
    if (!found && visible) playback.lost();
    visible = found;
  }
  async function initialize() {
    try {
      const feed = await camera.started;
      await ready(); cancellation.signal.throwIfAborted();
      const bytes = await readTarget(target, cancellation.signal);
      controller = configureController(feed, target, bytes, update, handleWorkerFailure);
      view = createArView(container, feed, target, video, controller);
      await warmUp(controller, feed, cancellation.signal); cancellation.signal.throwIfAborted();
      controller.processVideo(feed);
    } catch (error) { stop(); throw error; }
  }
  return { started: initialize(), stop, setMuted: playback.setMuted, retry: playback.found };
}
