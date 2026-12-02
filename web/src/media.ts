const MAX_IMAGE_EDGE = 1024;
const MAX_COVER_BYTES = 16 * 1024 * 1024;
const MAX_VIDEO_BYTES = 128 * 1024 * 1024;
const MEDIA_TIMEOUT_MS = 20_000;

export function validatePair(cover: File | null, video: File | null): string | null {
  if (!cover || cover.type !== 'image/jpeg') return '请选择一张 JPG 照片。';
  if (cover.size > MAX_COVER_BYTES) return '照片需小于 16 MiB。';
  if (!video || video.type !== 'video/mp4') return '请选择与照片配对的 MP4 视频。';
  if (video.size > MAX_VIDEO_BYTES) return '视频需小于 128 MiB。';
  return null;
}

export function normalizeSize(width: number, height: number) {
  if (width <= 0 || height <= 0) throw new Error('照片没有有效尺寸。');
  const ratio = Math.min(1, MAX_IMAGE_EDGE / Math.max(width, height));
  return { width: Math.round(width * ratio), height: Math.round(height * ratio) };
}

export function fitVideo(imageWidth: number, imageHeight: number, videoWidth: number, videoHeight: number) {
  const photoHeight = imageHeight / imageWidth;
  const videoAspect = videoWidth / videoHeight;
  if (videoAspect >= imageWidth / imageHeight) return { width: 1, height: 1 / videoAspect };
  return { width: photoHeight * videoAspect, height: photoHeight };
}

export async function loadImage(url: string): Promise<HTMLImageElement> {
  const image = new Image();
  image.src = url;
  await image.decode();
  return image;
}

export function loadVideo(video: HTMLVideoElement, url: string, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const finish = (error?: Error) => {
      clearTimeout(timer);
      video.removeEventListener('loadedmetadata', loaded);
      video.removeEventListener('error', failed);
      signal?.removeEventListener('abort', cancelled);
      if (error) reject(error); else resolve();
    };
    const loaded = () => finish(video.videoWidth ? undefined : new Error('视频没有可播放的画面。'));
    const failed = () => finish(new Error('视频无法解码，请选择 H.264 MP4 后重试。'));
    const cancelled = () => finish(new DOMException('已停止加载视频。', 'AbortError'));
    const timer = setTimeout(() => finish(new Error('视频加载超时，请重试。')), MEDIA_TIMEOUT_MS);
    video.addEventListener('loadedmetadata', loaded, { once: true });
    video.addEventListener('error', failed, { once: true });
    signal?.addEventListener('abort', cancelled, { once: true });
    if (signal?.aborted) { cancelled(); return; }
    video.src = url;
    video.load();
  });
}
