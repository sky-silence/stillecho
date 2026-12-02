import test from 'node:test';
import assert from 'node:assert/strict';
import { createPlaybackSession } from '../playback.ts';

function media() {
  return { paused: true, muted: true, ended: false, currentTime: 0,
    async play() { this.paused = false; }, pause() { this.paused = true; } };
}

test('找到、丢失、重复停止及重试执行明确的播放策略', async () => {
  const video = media();
  const states: string[] = [];
  const session = createPlaybackSession(video, state => states.push(state));
  await session.found();
  assert.equal(video.paused, false);
  session.setMuted(false);
  assert.equal(video.muted, false);
  session.lost();
  assert.equal(video.paused, true);
  video.ended = true; video.currentTime = 5;
  await session.found();
  assert.equal(video.currentTime, 0);
  session.stop(); session.stop(); await session.found();
  assert.equal(video.paused, true);
  assert.equal(states.at(-1), 'stopped');
});

test('迟到播放不恢复已经失去的目标，播放拒绝可重试', async () => {
  const video = media();
  let finish: () => void = () => {};
  video.play = () => new Promise<void>(resolve => { finish = () => { video.paused = false; resolve(); }; });
  const session = createPlaybackSession(video);
  const pending = session.found();
  session.lost(); finish(); await pending;
  assert.equal(video.paused, true);
  const states: string[] = [];
  video.play = async () => { throw new Error('blocked'); };
  const blocked = createPlaybackSession(video, state => states.push(state));
  await blocked.found();
  assert.equal(states.at(-1), 'blocked');
  video.play = async () => { video.paused = false; };
  await blocked.found();
  assert.equal(states.at(-1), 'playing');
});
