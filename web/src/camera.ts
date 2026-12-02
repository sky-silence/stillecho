const MEDIA_TIMEOUT_MS = 20_000;
const aborted = () => new DOMException('扫描已取消', 'AbortError');

function waitForMetadata(element: HTMLVideoElement, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const finish = (error?: Error) => {
      clearTimeout(timer);
      element.removeEventListener('loadedmetadata', loaded);
      signal.removeEventListener('abort', cancelled);
      if (error) reject(error); else resolve();
    };
    const loaded = () => finish();
    const cancelled = () => finish(aborted());
    const timer = setTimeout(() => finish(new Error('摄像头未能输出画面，请停止后重试。')), MEDIA_TIMEOUT_MS);
    element.addEventListener('loadedmetadata', loaded, { once: true });
    signal.addEventListener('abort', cancelled, { once: true });
    if (signal.aborted) cancelled();
  });
}

export function createCamera(container: HTMLElement, signal: AbortSignal) {
  const element = document.createElement('video');
  element.autoplay = true; element.muted = true; element.playsInline = true;
  element.className = 'camera-feed';
  container.appendChild(element);
  let stream: MediaStream | null = null;
  let stopped = false;
  function stop() {
    stopped = true;
    stream?.getTracks().forEach(track => track.stop());
    element.pause(); element.srcObject = null; element.remove();
    signal.removeEventListener('abort', stop);
  }
  async function acquire() {
    try {
      if (!navigator.mediaDevices) throw new Error('当前入口无法使用摄像头，请使用本机或可信 HTTPS 页面。');
      stream = await navigator.mediaDevices.getUserMedia({ audio: false, video: { facingMode: 'environment' } });
      if (stopped || signal.aborted) { stop(); throw aborted(); }
      const metadata = waitForMetadata(element, signal);
      element.srcObject = stream;
      await metadata; signal.throwIfAborted();
      element.width = element.videoWidth; element.height = element.videoHeight;
      await element.play();
      return element;
    } catch (error) { stop(); throw error; }
  }
  signal.addEventListener('abort', stop, { once: true });
  return { element, stop, started: acquire() };
}
