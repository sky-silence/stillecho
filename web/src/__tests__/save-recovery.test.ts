import test from 'node:test';
import assert from 'node:assert/strict';
import { ApiError, saveRecord } from '../api.ts';
import { saveFailureRecovery } from '../save-recovery.ts';

test('保存错误保留 HTTP 状态和业务码供页面决定恢复动作', async () => {
  const prepared = {
    cover: new File(['jpg'], 'cover.jpg'), video: new File(['mp4'], 'video.mp4'),
    target: new Uint8Array([1]), width: 10, height: 10, key: 'existing-operation',
  };
  const response = async () => new Response(JSON.stringify({
    error: { code: 'IDEMPOTENCY_CONFLICT', message: '相同提交标识对应另一组素材。' },
  }), { status: 409 });
  await assert.rejects(saveRecord(prepared, 'http://localhost:8090/', response), error => {
    assert.ok(error instanceof ApiError);
    assert.equal(error.status, 409);
    assert.equal(error.code, 'IDEMPOTENCY_CONFLICT');
    assert.equal(error.message, '相同提交标识对应另一组素材。');
    return true;
  });
});

test('网络与服务器失败保留已准备字节和原幂等键', () => {
  for (const error of [new TypeError('网络中断'), new ApiError(500, 'STORAGE_ERROR', '写入结果未知')]) {
    const recovery = saveFailureRecovery(error);
    assert.equal(recovery.keepPrepared, true);
    assert.equal(recovery.requiresSelection, false);
    assert.equal(recovery.buttonLabel, '重新保存');
  }
});

test('冲突与无效目标需要用户明确重新准备', () => {
  for (const error of [new ApiError(409, 'IDEMPOTENCY_CONFLICT', '冲突'), new ApiError(422, 'INVALID_MIND', '目标无效')]) {
    const recovery = saveFailureRecovery(error);
    assert.equal(recovery.keepPrepared, false);
    assert.equal(recovery.requiresSelection, false);
    assert.equal(recovery.buttonLabel, '重新准备并保存');
    assert.match(recovery.message, /点击「重新准备并保存」/);
  }
});

test('无效封面或视频要求修正输入后再保存', () => {
  for (const code of ['INVALID_COVER', 'INVALID_VIDEO', 'UNKNOWN_VALIDATION']) {
    const recovery = saveFailureRecovery(new ApiError(422, code, '素材无效'));
    assert.equal(recovery.keepPrepared, false);
    assert.equal(recovery.requiresSelection, true);
    assert.equal(recovery.buttonLabel, '请重新选择素材');
    assert.match(recovery.message, /重新选择/);
  }
});
