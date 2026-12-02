import { ApiError } from './api.ts';

const CONFLICT_STATUS = 409;
const VALIDATION_STATUS = 422;

export interface SaveRecovery {
  keepPrepared: boolean;
  requiresSelection: boolean;
  buttonLabel: string;
  message: string;
}

// 确定的素材错误需要用户主动处理，结果不明的保存继续使用原提交标识。
export function saveFailureRecovery(error: unknown): SaveRecovery {
  if (error instanceof ApiError && error.status === CONFLICT_STATUS) {
    return {
      keepPrepared: false, requiresSelection: false, buttonLabel: '重新准备并保存',
      message: '这次提交与已保存的内容冲突。请先检查下方记录，确认要另存时点击「重新准备并保存」。',
    };
  }
  if (error instanceof ApiError && error.status === VALIDATION_STATUS) {
    if (error.code === 'INVALID_MIND') {
      return {
        keepPrepared: false, requiresSelection: false, buttonLabel: '重新准备并保存',
        message: '识别目标未通过检查，请点击「重新准备并保存」重新生成目标。',
      };
    }
    const material = error.code === 'INVALID_COVER' ? 'JPG 封面'
      : error.code === 'INVALID_VIDEO' ? '可播放的 MP4 视频' : '有效的封面和视频';
    return {
      keepPrepared: false, requiresSelection: true, buttonLabel: '请重新选择素材',
      message: `素材未通过检查，请重新选择${material}后再保存。`,
    };
  }
  return {
    keepPrepared: true, requiresSelection: false, buttonLabel: '重新保存',
    message: error instanceof Error ? error.message : '保存结果暂时无法确认，请重新保存。',
  };
}
