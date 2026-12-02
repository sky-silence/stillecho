import { Controller } from 'mind-ar/dist/mindar-image.prod.js';
import 'mind-ar/dist/mindar-image-three.prod.js';

export { Controller };

// 官方适配器暴露同一份 TensorFlow 实例，避免两个后端注册表混用。
export async function ready(): Promise<void> {
  await window.MINDAR.IMAGE.tf.setBackend('webgl');
  await window.MINDAR.IMAGE.tf.ready();
}
