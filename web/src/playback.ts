import type { PlaybackState } from './types.ts';

interface PlayableMedia {
  muted: boolean;
  ended: boolean;
  currentTime: number;
  play(): Promise<void>;
  pause(): void;
}

// 播放完成回调到达时，再次核对当前目标是否仍可见。
export function createPlaybackSession(video: PlayableMedia, onState: (state: PlaybackState) => void = () => {}) {
  let stopped = false;
  let wanted = false;
  let revision = 0;
  async function found() {
    if (stopped) return;
    wanted = true;
    const current = ++revision;
    if (video.ended) video.currentTime = 0;
    try {
      await video.play();
      if (!wanted || stopped) video.pause();
      else if (current === revision) onState('playing');
    } catch {
      if (wanted && !stopped && current === revision) onState('blocked');
    }
  }
  function lost() {
    wanted = false;
    revision += 1;
    video.pause();
    onState('lost');
  }
  function stop() {
    if (stopped) return;
    stopped = true;
    lost();
    onState('stopped');
  }
  return { found, lost, stop, setMuted(muted: boolean) { video.muted = muted; } };
}
