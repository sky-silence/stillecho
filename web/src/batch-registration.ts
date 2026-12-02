import type { ARRecord } from './types.ts';

export interface RegistrationResult {
  status: 'waiting' | 'working' | 'success' | 'failed';
  message?: string;
}

type Register = (id: string) => Promise<ARRecord>;
type OnChange = (id?: string, record?: ARRecord) => void;

export class BatchRegistration {
  private readonly selection = new Set<string>();
  private readonly outcomes = new Map<string, RegistrationResult>();
  private inProgress = false;

  get selected(): ReadonlySet<string> { return this.selection; }
  get results(): ReadonlyMap<string, Readonly<RegistrationResult>> { return this.outcomes; }
  get running(): boolean { return this.inProgress; }

  setSelected(id: string, checked: boolean): void {
    if (this.inProgress) return;
    if (checked) this.selection.add(id);
    else this.selection.delete(id);
  }

  // 完整列表按当前成员对账，已落库但响应丢失的登记也可恢复成功状态。
  reconcile(records: readonly ARRecord[]): void {
    if (this.inProgress) return;
    const visible = new Map(records.map(record => [record.id, record]));
    for (const id of this.selection) {
      const record = visible.get(id);
      if (!record || record.registeredAt) this.selection.delete(id);
    }
    for (const id of this.outcomes.keys()) {
      const record = visible.get(id);
      if (!record) this.outcomes.delete(id);
      else if (record.registeredAt) this.outcomes.set(id, { status: 'success' });
    }
  }

  async run(retry: boolean, register: Register, onChange: OnChange): Promise<void> {
    if (this.inProgress) return;
    const ids = retry
      ? [...this.outcomes].filter(([, result]) => result.status === 'failed').map(([id]) => id)
      : [...this.selection];
    if (!ids.length) return;
    if (!retry) this.outcomes.clear();
    for (const id of ids) {
      this.selection.delete(id);
      this.outcomes.set(id, { status: 'waiting' });
    }
    this.inProgress = true;
    let notificationFailure: { error: unknown } | undefined;
    const notify: OnChange = (id, record) => {
      try { onChange(id, record); } catch (error) { notificationFailure ??= { error }; }
    };
    try {
      notify();
      for (const id of ids) {
        this.outcomes.set(id, { status: 'working' }); notify(id);
        let record: ARRecord;
        try {
          record = await register(id);
          if (!record || record.id !== id || typeof record.registeredAt !== 'string'
            || !Number.isFinite(Date.parse(record.registeredAt))) {
            throw new Error('登记结果暂时无法确认，请重试。');
          }
        } catch (error) {
          const message = error instanceof Error && error.message ? error.message : '登记未完成，请重试。';
          this.outcomes.set(id, { status: 'failed', message }); notify(id);
          continue;
        }
        this.outcomes.set(id, { status: 'success' });
        notify(id, record);
      }
    } finally {
      this.inProgress = false; notify();
    }
    // 显示失败交给调用方处理，已经完成的登记结果继续保留。
    if (notificationFailure) throw notificationFailure.error;
  }
}
