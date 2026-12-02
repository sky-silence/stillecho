import { WebGLRenderer, Scene, PerspectiveCamera, Group, Matrix4, Vector3, Quaternion,
  PlaneGeometry, MeshBasicMaterial, Mesh, SRGBColorSpace, DoubleSide } from 'three';
import type { Texture } from 'three';
import type { ArController } from './types.ts';
import { createManagedVideoTexture } from './video-texture.ts';
import { fitVideo } from './media.ts';

const OVERLAY_OFFSET = 0.001;
const MAX_PIXEL_RATIO = 2;
type Dimensions = { width: number; height: number };

function addPlanes(group: Group, target: Dimensions, video: HTMLVideoElement, texture: Texture) {
  const backing = new Mesh(new PlaneGeometry(1, target.height / target.width),
    new MeshBasicMaterial({ color: 0x080b10, side: DoubleSide }));
  const size = fitVideo(target.width, target.height, video.videoWidth, video.videoHeight);
  const overlay = new Mesh(new PlaneGeometry(size.width, size.height),
    new MeshBasicMaterial({ map: texture, side: DoubleSide, toneMapped: false }));
  overlay.position.z = OVERLAY_OFFSET;
  group.add(backing, overlay);
  return [backing, overlay];
}

function resizeView(container: HTMLElement, feed: HTMLVideoElement, renderer: WebGLRenderer,
  camera: PerspectiveCamera, controller: ArController) {
  const width = container.clientWidth, height = container.clientHeight;
  const scale = Math.max(width / feed.videoWidth, height / feed.videoHeight);
  const videoWidth = feed.videoWidth * scale, videoHeight = feed.videoHeight * scale;
  Object.assign(feed.style, { width: `${videoWidth}px`, height: `${videoHeight}px`,
    left: `${(width - videoWidth) / 2}px`, top: `${(height - videoHeight) / 2}px` });
  camera.projectionMatrix.fromArray(controller.getProjectionMatrix());
  camera.projectionMatrix.elements[0] *= videoWidth / width;
  camera.projectionMatrix.elements[5] *= videoHeight / height;
  camera.projectionMatrixInverse.copy(camera.projectionMatrix).invert();
  renderer.setSize(width, height);
}

function observeFrame(renderer: WebGLRenderer, video: HTMLVideoElement, visible: boolean) {
  if (!window.__stillechoObserver?.frame) return;
  const context = renderer.getContext();
  const x = Math.floor(context.drawingBufferWidth / 2);
  const y = Math.floor(context.drawingBufferHeight / 2);
  const rgba = new Uint8Array(4);
  // 同一次渲染任务中读实际画布，排除底层摄像头画面。
  context.readPixels(x, y, 1, 1, context.RGBA, context.UNSIGNED_BYTE, rgba);
  window.__stillechoObserver.frame({ time: video.currentTime, rgba: Array.from(rgba), visible, x, y });
}

export function createArView(container: HTMLElement, feed: HTMLVideoElement, target: Dimensions,
  video: HTMLVideoElement, controller: ArController) {
  const renderer = new WebGLRenderer({ alpha: true, antialias: true });
  renderer.outputColorSpace = SRGBColorSpace;
  renderer.setPixelRatio(Math.min(window.devicePixelRatio, MAX_PIXEL_RATIO));
  renderer.setClearColor(0x000000, 0);
  renderer.domElement.className = 'ar-canvas';
  container.appendChild(renderer.domElement);
  const scene = new Scene(), camera = new PerspectiveCamera(), group = new Group();
  group.matrixAutoUpdate = false; group.visible = false; scene.add(group);
  const managed = createManagedVideoTexture(video);
  const planes = addPlanes(group, target, video, managed.texture);
  const post = new Matrix4().compose(new Vector3(target.width / 2, target.height / 2, 0),
    new Quaternion(), new Vector3(target.width, target.width, target.width));
  const resize = () => resizeView(container, feed, renderer, camera, controller);
  resize(); window.addEventListener('resize', resize);
  renderer.setAnimationLoop(() => {
    managed.update(); renderer.render(scene, camera); observeFrame(renderer, video, group.visible);
  });
  return {
    update(matrix: number[] | null) {
      group.visible = Boolean(matrix);
      if (matrix) group.matrix.fromArray(matrix).multiply(post);
    },
    dispose() {
      window.removeEventListener('resize', resize);
      renderer.setAnimationLoop(null);
      planes.forEach(plane => { plane.geometry.dispose(); plane.material.dispose(); });
      managed.dispose(); renderer.dispose(); renderer.domElement.remove();
    },
  };
}
