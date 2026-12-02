import test from 'node:test';
import assert from 'node:assert/strict';
import { createManagedVideoTexture } from '../video-texture.ts';

test('视频纹理只随可用帧更新，销毁后停止更新', () => {
  const video = { currentTime: 0, readyState: 2 } as HTMLVideoElement;
  const managed = createManagedVideoTexture(video);
  const initial = managed.texture.version;
  managed.update();
  assert.ok(managed.texture.version > initial);
  const first = managed.texture.version;
  managed.update(); assert.equal(managed.texture.version, first);
  video.currentTime = 1;
  managed.update(); assert.ok(managed.texture.version > first);
  managed.dispose();
  const disposed = managed.texture.version;
  video.currentTime = 2; managed.update();
  assert.equal(managed.texture.version, disposed);
});
