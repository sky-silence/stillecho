export interface TargetMetadata {
  width: number;
  height: number;
  engineVersion: string;
  targetFormatVersion: number;
}

export interface ARRecord extends TargetMetadata {
  id: string;
  createdAt: string;
  registeredAt: string | null;
  media: { cover: string; video: string; target: string };
}

export interface PreparedImport {
  cover: File;
  video: File;
  target: Uint8Array;
  width: number;
  height: number;
  key: string;
}

export type PlaybackState = 'playing' | 'blocked' | 'lost' | 'stopped';
export type StatusCallback = (state: PlaybackState | 'error', error?: unknown) => void;

export interface ArController {
  worker?: Worker;
  addImageTargetsFromBuffer(bytes: ArrayBuffer): { dimensions: number[][] };
  getProjectionMatrix(): number[];
  dummyRun(video: HTMLVideoElement): void | Promise<void>;
  processVideo(video: HTMLVideoElement): void;
  stopProcessVideo(): void;
  dispose(): void;
}

export interface TargetUpdate {
  type: string;
  targetIndex: number;
  worldMatrix: number[] | null;
}

declare global {
  interface Window {
    MINDAR: { IMAGE: { tf: { setBackend(name: string): Promise<boolean>; ready(): Promise<void> } } };
    __stillechoObserver?: {
      compile?(): void;
      compiled?(bytes: Uint8Array): void;
      match?(event: { targetIndex: number; visible: boolean; worldMatrix: number[] | null }): void;
      frame?(event: { time: number; rgba: number[]; visible: boolean; x: number; y: number }): void;
    };
  }
}
