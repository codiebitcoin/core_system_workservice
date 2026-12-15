import { t as tr } from '../core/i18n.js';

const sourceLabels = {
  'pod-log': '容器日志',
  'kubernetes-event': 'Kubernetes 事件',
  'kubernetes-availability': '就绪状态采样',
};

export function incidentEvidenceOf(event, payload) {
  if (event?.source !== 'connector' || !String(event.dedupKey || '').startsWith('inner-devops:')) return null;
  if (payload === undefined) {
    try { payload = JSON.parse(event.note); } catch { return null; }
  }
  const group = payload?.group;
  if (!group?.fields) return null;
  const sample = group.evidence;
  const source = sample?.source || group.fields.source;
  const context = [
    sourceLabels[source] && tr(sourceLabels[source]), sample?.object, sample?.container,
    sample?.at || group.lastSeen,
  ].filter(Boolean).join(' · ');
  return { message: typeof sample?.message === 'string' ? sample.message : '', context };
}
