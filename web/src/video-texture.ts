import { Texture, LinearFilter, SRGBColorSpace } from 'three';

// 渲染循环主动更新纹理，销毁后不会继续注册视频逐帧回调。
export function createManagedVideoTexture(video: HTMLVideoElement) {
  const texture = new Texture(video) as Texture & { isVideoTexture: boolean; update(): void };
  texture.isVideoTexture = true;
  texture.colorSpace = SRGBColorSpace;
  texture.generateMipmaps = false;
  texture.minFilter = LinearFilter; texture.magFilter = LinearFilter;
  let previousTime: number | null = null;
  let disposed = false;
  function update() {
    if (disposed || video.readyState < 2 || video.currentTime === previousTime) return;
    previousTime = video.currentTime;
    texture.needsUpdate = true;
  }
  texture.update = update;
  return { texture, update, dispose() { disposed = true; texture.dispose(); } };
}
