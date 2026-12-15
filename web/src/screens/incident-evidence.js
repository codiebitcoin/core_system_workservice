import { t as tr } from '../core/i18n.js';

const kubernetesKinds = new Set(['Deployment', 'StatefulSet', 'DaemonSet', 'CronJob', 'Job', 'Pod', 'Service']);
const dnsLabel = /^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?$/;

export function workloadRef(involved) {
  const [kind, namespace, name, extra] = String(involved || '').split('/');
  if (extra !== undefined || !kubernetesKinds.has(kind) || !dnsLabel.test(namespace || '') ||
      !name || !name.split('.').every((label) => dnsLabel.test(label))) return null;
  return { kind, namespace, name };
}

export function workloadRoute({ kind, namespace, name }) {
  return 'workload/' + [kind, namespace, name].map(encodeURIComponent).join('/');
}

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
  const ref = workloadRef(event.involved);
  const workload = ref && group.fields.workload === ref.kind + '/' + ref.name ? ref : null;
  return { message: typeof sample?.message === 'string' ? sample.message : '', context, workload };
}
