import './style.css';
import { ApiError, applicationUrl, getRecord, listRecords, registerRecord, saveRecord } from './api.ts';
import { createImportSession } from './import-session.ts';
import { BatchRegistration } from './batch-registration.ts';
import { saveFailureRecovery, type SaveRecovery } from './save-recovery.ts';
import { loadImage, loadVideo, validatePair } from './media.ts';
import type { ARRecord, PreparedImport, StatusCallback } from './types.ts';
import type { startArSession } from './ar-session.ts';

const HTTP_UNAUTHORIZED = 401;
const EMPTY_LIBRARY_HINT = '保存第一张照片后，它会出现在这里。';
const base = new URL('./', document.baseURI).href;
const imports = createImportSession();
const selections = createImportSession();
const batch = new BatchRegistration();
const recordRows = new Map<string, HTMLElement>();
const state = {
  cover: null as File | null, video: null as File | null,
  prepared: null as PreparedImport | null, selected: null as ARRecord | null,
  records: [] as ARRecord[], preparing: false, saving: false, scanning: false,
  imageUrl: '', videoUrl: '', preparation: null as AbortController | null,
  scanLoad: null as AbortController | null,
  saveRecovery: null as SaveRecovery | null,
  scan: null as ReturnType<typeof startArSession> | null,
  refreshing: false, registering: false, saveRevision: 0,
};

document.querySelector<HTMLDivElement>('#app')!.innerHTML = `
  <header class="site-header"><a class="wordmark" href="./">映忆 <span>StillEcho</span></a>
    <p>让照片里的时光，再次流动。</p></header>
  <main class="workspace">
    <section class="creation panel" aria-labelledby="creation-title">
      <h1 id="creation-title">留住这一刻</h1>
      <p class="hint">选择一张 JPG 封面和它对应的 MP4 视频。</p>
      <div class="file-pair">
        <label class="file-field">照片封面<input data-testid="cover-input" id="cover-input" type="file" accept="image/jpeg,.jpg,.jpeg" /></label>
        <label class="file-field">对应视频<input data-testid="video-input" id="video-input" type="file" accept="video/mp4,.mp4" /></label>
      </div>
      <div class="pair-preview" id="pair-preview" hidden><img id="cover-preview" alt="已选择的照片封面" />
        <video id="video-preview" controls muted playsinline preload="metadata"></video></div>
      <button data-testid="prepare-save" id="prepare-save" class="primary" disabled>准备并保存</button>
      <div id="progress-row" hidden><progress data-testid="compile-progress" id="compile-progress" max="100" value="0"></progress>
        <span id="progress-label">正在准备照片</span></div>
    </section>
    <section class="viewer panel" aria-labelledby="viewer-title">
      <div class="section-heading"><h2 id="viewer-title">重温一刻</h2><span id="registration-state"></span></div>
      <div data-testid="stage" id="stage" class="stage"><div id="stage-placeholder" class="stage-placeholder">从下方选择已保存的照片</div>
        <img id="record-preview" alt="当前记录封面" hidden /></div>
      <video data-testid="content-video" id="content-video" class="source-video" muted playsinline preload="metadata"></video>
      <div class="viewer-actions"><button data-testid="start-scan" id="start-scan" class="primary" disabled>开始扫描</button>
        <button data-testid="stop-scan" id="stop-scan" disabled>停止扫描</button>
        <button id="retry-play" hidden>点击播放</button>
        <button data-testid="register-record" id="register-record" disabled>登记已打印</button></div>
      <p data-testid="status" id="status" role="status" aria-live="polite">准备好后，可以先对着屏幕上的照片试扫。</p>
    </section>
    <section class="library panel" aria-labelledby="library-title">
      <div class="section-heading"><h2 id="library-title">我的照片</h2><button id="refresh-records">刷新</button></div>
      <div id="batch-actions" class="batch-actions" hidden>
        <span id="selection-count">已选 0 张</span>
        <button id="register-batch" class="primary" disabled>登记已打印</button>
        <button id="retry-batch" hidden>重试失败项</button>
      </div>
      <p id="batch-status" role="status" aria-live="polite"></p>
      <div data-testid="records-list" id="records-list" class="record-grid"></div>
      <p id="empty-library" class="hint">${EMPTY_LIBRARY_HINT}</p>
    </section>
  </main>`;

function element<T extends HTMLElement>(id: string): T {
  return document.getElementById(id) as T;
}
function message(text: string, error = false) {
  element('status').textContent = text;
  element('status').classList.toggle('error', error);
}
function errorText(error: unknown) {
  return error instanceof Error ? error.message : '操作未完成，请重试。';
}
function updateControls() {
  element<HTMLButtonElement>('prepare-save').disabled = state.preparing || state.saving
    || !state.cover || !state.video || Boolean(state.saveRecovery?.requiresSelection);
  element('prepare-save').textContent = state.saving ? '正在保存…'
    : state.saveRecovery?.buttonLabel || (state.prepared ? '重新保存' : '准备并保存');
  element<HTMLInputElement>('cover-input').disabled = state.saving;
  element<HTMLInputElement>('video-input').disabled = state.saving;
  element<HTMLButtonElement>('start-scan').disabled = !state.selected || state.scanning;
  element<HTMLButtonElement>('stop-scan').disabled = !state.scanning;
  element<HTMLButtonElement>('register-record').disabled = !state.selected || Boolean(state.selected.registeredAt) || libraryBusy();
}

function libraryBusy() { return batch.running || state.registering || state.refreshing; }
function clearPreview() {
  if (state.imageUrl) URL.revokeObjectURL(state.imageUrl);
  if (state.videoUrl) URL.revokeObjectURL(state.videoUrl);
  state.imageUrl = ''; state.videoUrl = '';
  const preview = element<HTMLVideoElement>('video-preview');
  preview.pause(); preview.removeAttribute('src'); preview.load();
}
function selectFiles() {
  imports.select(); state.preparation?.abort(); clearPreview();
  state.preparing = false; state.prepared = null; state.saveRecovery = null;
  state.cover = element<HTMLInputElement>('cover-input').files?.[0] || null;
  state.video = element<HTMLInputElement>('video-input').files?.[0] || null;
  if (state.cover) { state.imageUrl = URL.createObjectURL(state.cover); element<HTMLImageElement>('cover-preview').src = state.imageUrl; }
  if (state.video) { state.videoUrl = URL.createObjectURL(state.video); element<HTMLVideoElement>('video-preview').src = state.videoUrl; }
  element('pair-preview').hidden = !state.cover && !state.video;
  element('progress-row').hidden = true;
  updateControls();
}
function showProgress(value: number) {
  const percent = Math.round(value);
  element<HTMLProgressElement>('compile-progress').value = percent;
  element('progress-label').textContent = `正在准备照片 ${percent}%`;
}
async function prepareImport(): Promise<PreparedImport> {
  const generation = imports.revision;
  const cover = state.cover!, video = state.video!;
  const controller = new AbortController(); state.preparation = controller;
  state.preparing = true; element('progress-row').hidden = false; updateControls();
  message('正在准备照片，请保持页面打开。'); showProgress(0);
  const image = await loadImage(state.imageUrl);
  await loadVideo(element('video-preview'), state.videoUrl, controller.signal);
  const { prepareTarget } = await import('./compiler.ts');
  const target = await prepareTarget(image, showProgress, controller.signal);
  if (!imports.isCurrent(generation)) throw new DOMException('已更换照片。', 'AbortError');
  return { cover, video, target: target.bytes, width: target.width, height: target.height, key: crypto.randomUUID() };
}
async function prepareAndSave() {
  if (state.saveRecovery?.requiresSelection) return;
  const invalid = validatePair(state.cover, state.video);
  if (invalid) { message(invalid, true); return; }
  stopScan(); state.saveRecovery = null;
  const generation = imports.revision;
  try {
    if (!state.prepared) state.prepared = await prepareImport();
    state.preparing = false; state.saving = true; updateControls();
    message('正在保存照片和视频…');
    const record = await saveRecord(state.prepared, base);
    state.saveRevision++;
    state.prepared = null;
    state.records = [record, ...state.records.filter(item => item.id !== record.id)];
    applyRecord(record);
    element<HTMLInputElement>('cover-input').value = '';
    element<HTMLInputElement>('video-input').value = '';
    state.cover = null; state.video = null; clearPreview();
    element('pair-preview').hidden = true;
    message('已保存。现在可以扫描，也可以打印后再登记。');
  } catch (error) {
    if (imports.isCurrent(generation) && !(error instanceof DOMException && error.name === 'AbortError')) {
      if (state.saving) {
        state.saveRecovery = saveFailureRecovery(error);
        if (!state.saveRecovery.keepPrepared) state.prepared = null;
      }
      message(state.saveRecovery?.message || errorText(error), true);
    }
  } finally {
    if (imports.isCurrent(generation)) { state.preparing = false; state.saving = false; element('progress-row').hidden = true; updateControls(); }
  }
}
function recordDate(value: string) {
  return new Date(value).toLocaleString('zh-CN', { month: 'long', day: 'numeric', hour: '2-digit', minute: '2-digit' });
}
function updateBatchControls() {
  let done = 0, failed = 0;
  for (const result of batch.results.values()) {
    if (result.status === 'success') done++;
    if (result.status === 'failed') failed++;
  }
  const total = batch.results.size;
  element('batch-actions').hidden = !state.records.length;
  element('selection-count').textContent = `已选 ${batch.selected.size} 张`;
  element<HTMLButtonElement>('register-batch').disabled = libraryBusy() || !batch.selected.size;
  element<HTMLButtonElement>('refresh-records').disabled = libraryBusy();
  element('retry-batch').hidden = !failed;
  element<HTMLButtonElement>('retry-batch').disabled = libraryBusy();
  element('batch-status').textContent = batch.running ? `正在登记，已处理 ${done + failed} / ${total} 张。`
    : total ? `本次登记成功 ${done} 张，未确认 ${failed} 张。` : '';
}

function updateRow(row: HTMLElement, record: ARRecord) {
  const button = row.querySelector('button')!;
  button.classList.toggle('selected', state.selected?.id === record.id);
  button.querySelector('small')!.textContent = record.registeredAt ? '已登记打印' : '待登记';
  row.querySelector('label')!.hidden = Boolean(record.registeredAt);
  const checkbox = row.querySelector('input')!;
  checkbox.checked = batch.selected.has(record.id);
  checkbox.disabled = batch.running || Boolean(record.registeredAt);
  const result = batch.results.get(record.id);
  const feedback = row.querySelector('p')!;
  feedback.hidden = !result;
  feedback.classList.toggle('error', result?.status === 'failed');
  switch (result?.status) {
    case 'waiting': feedback.textContent = '等待登记'; break;
    case 'working': feedback.textContent = '正在登记…'; break;
    case 'success': feedback.textContent = '登记成功'; break;
    case 'failed': feedback.textContent = `登记未确认 · ${result.message}`; break;
  }
}

function createRow(record: ARRecord, index: number) {
  const row = document.createElement('article');
  row.className = 'record-entry'; row.dataset.recordId = record.id;
  row.innerHTML = `<button class="record-card" data-testid="record-open">
      <img alt="已保存的照片"><span></span><small></small></button>
    <label><input type="checkbox">选择登记</label><p class="row-result" hidden></p>`;
  const button = row.querySelector('button')!;
  button.dataset.recordId = record.id;
  const date = recordDate(record.createdAt);
  button.querySelector('img')!.src = applicationUrl(record.media.cover, base);
  button.querySelector('span')!.textContent = date;
  button.addEventListener('click', () => { void selectRecord(record.id).catch(error => message(errorText(error), true)); });
  const checkbox = row.querySelector('input')!;
  checkbox.setAttribute('aria-label', `选择第 ${index + 1} 张照片登记，${date}`);
  checkbox.addEventListener('change', () => {
    batch.setSelected(record.id, checkbox.checked); updateBatchControls();
  });
  updateRow(row, record);
  return row;
}

function renderRecords() {
  const list = element('records-list');
  const rows = document.createDocumentFragment();
  recordRows.clear();
  state.records.forEach((record, index) => {
    const row = createRow(record, index); recordRows.set(record.id, row); rows.append(row);
  });
  list.replaceChildren(rows);
  element('empty-library').hidden = state.records.length > 0;
  updateBatchControls();
}

function syncViewerRegistration(record: ARRecord) {
  state.selected = record;
  element('registration-state').textContent = record.registeredAt ? `已登记 · ${recordDate(record.registeredAt)}` : '可先试扫';
}

function refreshViewer() {
  const selected = state.selected;
  if (!selected) return;
  const current = state.records.find(item => item.id === selected.id);
  if (current) { syncViewerRegistration(current); return; }
  state.selected = null; stopScan();
  const video = element<HTMLVideoElement>('content-video');
  video.removeAttribute('src'); video.load();
  element('record-preview').removeAttribute('src'); element('stage-placeholder').hidden = false;
  element('registration-state').textContent = ''; message('请选择当前账号的照片。');
}

function replaceLibrary(records: ARRecord[], emptyHint = EMPTY_LIBRARY_HINT) {
  state.records = records; batch.reconcile(records); refreshViewer(); renderRecords();
  element('empty-library').textContent = emptyHint;
}

async function refreshRecords() {
  if (libraryBusy()) return;
  state.refreshing = true; updateControls(); updateBatchControls();
  try {
    // 刷新期间如果有新照片保存完成，重读列表以免较早的快照将其覆盖。
    let savedBeforeRead: number, records: ARRecord[];
    do {
      savedBeforeRead = state.saveRevision; records = await listRecords(base);
    } while (savedBeforeRead !== state.saveRevision);
    replaceLibrary(records);
  } catch (error) {
    if (error instanceof ApiError && error.status === HTTP_UNAUTHORIZED) {
      replaceLibrary([], error.message);
    }
    throw error;
  } finally { state.refreshing = false; updateControls(); updateBatchControls(); }
}
async function selectRecord(id: string) {
  stopScan();
  const generation = selections.select();
  const record = await getRecord(id, base);
  const listed = state.records.find(item => item.id === id);
  if (selections.isCurrent(generation) && listed) {
    // 较早的详情读取可能在本页登记成功后才返回。
    if (record.registeredAt && !listed.registeredAt) rememberRegistration(record);
    applyRecord(listed.registeredAt ? listed : record);
  }
}
function applyRecord(record: ARRecord) {
  stopScan();
  selections.select();
  syncViewerRegistration(record);
  const preview = element<HTMLImageElement>('record-preview');
  preview.src = applicationUrl(record.media.cover, base); preview.hidden = false;
  element('stage-placeholder').hidden = true;
  renderRecords(); updateControls();
  message('点击开始扫描，对准这张照片。');
}
const onScanStatus: StatusCallback = (status, error) => {
  element('retry-play').hidden = status !== 'blocked';
  if (status === 'error') { stopScan(); message(errorText(error), true); }
  else if (status === 'playing') message('正在播放');
  else if (status === 'lost') message('寻找照片');
  else if (status === 'blocked') message('已找到照片，请点击播放。');
};
async function beginScan() {
  if (!state.selected || state.scanning) return;
  const record = state.selected;
  element<HTMLVideoElement>('video-preview').pause();
  state.scanning = true; state.scanLoad = new AbortController(); updateControls();
  const signal = state.scanLoad.signal;
  element('record-preview').hidden = true; message('正在开启摄像头…');
  try {
    const video = element<HTMLVideoElement>('content-video'); video.muted = true;
    await loadVideo(video, applicationUrl(record.media.video, base), signal);
    const { startArSession } = await import('./ar-session.ts'); signal.throwIfAborted();
    state.scan = startArSession(element('stage'), { ...record, url: applicationUrl(record.media.target, base) }, video, onScanStatus);
    await state.scan.started; signal.throwIfAborted(); message('寻找照片');
  } catch (error) {
    if (!signal.aborted) { stopScan(); message(errorText(error), true); }
  }
}
function stopScan() {
  state.scanLoad?.abort(); state.scanLoad = null;
  state.scan?.stop(); state.scan = null;
  state.scanning = false;
  element<HTMLVideoElement>('content-video').pause();
  element('record-preview').hidden = !state.selected;
  element('retry-play').hidden = true;
  updateControls();
}
function rememberRegistration(record: ARRecord) {
  const index = state.records.findIndex(item => item.id === record.id);
  if (index < 0) return;
  state.records[index] = record;
  if (state.selected?.id === record.id) syncViewerRegistration(record);
  if (!batch.running) batch.reconcile(state.records);
}

function onRegistrationChange(id?: string, registered?: ARRecord) {
  if (registered) {
    rememberRegistration(registered);
    if (state.selected?.id === registered.id && !state.scanning && !state.preparing && !state.saving) {
      message('打印登记已保存。');
    }
  }
  if (id) {
    const record = registered || state.records.find(item => item.id === id);
    const row = recordRows.get(id);
    if (row && record) updateRow(row, record);
  } else {
    for (const record of state.records) {
      const row = recordRows.get(record.id);
      if (row) updateRow(row, record);
    }
  }
  updateControls(); updateBatchControls();
}

async function registerBatch(retry: boolean) {
  if (!libraryBusy()) await batch.run(retry, id => registerRecord(id, base), onRegistrationChange);
}

async function registerSelected() {
  if (!state.selected || state.selected.registeredAt || libraryBusy()) return;
  const id = state.selected.id;
  state.registering = true; updateControls(); updateBatchControls();
  try {
    const record = await registerRecord(id, base);
    onRegistrationChange(id, record);
  } catch (error) { message(errorText(error), true); }
  finally { state.registering = false; updateControls(); updateBatchControls(); }
}

element('cover-input').addEventListener('change', selectFiles);
element('video-input').addEventListener('change', selectFiles);
element('prepare-save').addEventListener('click', () => { void prepareAndSave(); });
element('start-scan').addEventListener('click', () => { void beginScan(); });
element('stop-scan').addEventListener('click', () => { stopScan(); message('扫描已停止。'); });
element('retry-play').addEventListener('click', () => { void state.scan?.retry(); });
element('register-record').addEventListener('click', () => { void registerSelected(); });
element('register-batch').addEventListener('click', () => { void registerBatch(false).catch(error => message(errorText(error), true)); });
element('retry-batch').addEventListener('click', () => { void registerBatch(true).catch(error => message(errorText(error), true)); });
element('refresh-records').addEventListener('click', () => { void refreshRecords().catch(error => message(errorText(error), true)); });
document.addEventListener('visibilitychange', () => { if (document.hidden) stopScan(); });
window.addEventListener('pagehide', () => { stopScan(); state.preparation?.abort(); clearPreview(); });
void refreshRecords().catch(error => message(errorText(error), true));
