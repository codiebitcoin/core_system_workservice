import { esc, timeHtml } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { card, chipGo, emptyBox, screenHead } from '../render/chips.js';
import { incidentEvidenceOf, workloadRef } from './incident-evidence.js';

function observedWorkload(monitor, ref) {
  const sample = monitor?.sample;
  if (monitor?.error || sample?.namespace !== ref.namespace || !Array.isArray(sample?.availability)) return '';
  const status = sample.availability.find((entry) => entry?.workload === ref.kind + '/' + ref.name);
  const at = monitor.at ? '<div class="small faint">' + timeHtml(monitor.at) + '</div>' : '';
  if (status && Number.isInteger(status.ready) && Number.isInteger(status.desired)) {
    return card(tr('最近采样'), '<p>' + esc(tr('就绪副本') + ' ' + status.ready + '/' + status.desired) + '</p>' + at);
  }
  if (/^(Deployment|StatefulSet|DaemonSet)$/.test(ref.kind)) {
    return card(tr('最近采样'), '<p>' + esc(tr('最近采样未找到该工作负载')) + '</p>' + at);
  }
  return '';
}

export function workloadHistoryHtml(ref, events, monitor, error = '') {
  const rows = events.map((event) => {
    const evidence = incidentEvidenceOf(event);
    if (!evidence?.workload || !event.eventId) return '';
    return '<div class="workload-incident">' +
      chipGo(event.type, 'event/' + encodeURIComponent(event.eventId), 'acc') +
      (event.ts ? ' <span class="small faint">' + timeHtml(event.ts) + '</span>' : '') +
      (evidence.message ? '<p>' + esc(evidence.message) + '</p>' : '') +
      (evidence.context ? '<div class="small faint">' + esc(evidence.context) + '</div>' : '') +
      '</div>';
  }).join('');
  return '<div class="view-inner workspace-page" data-workload-history>' +
    screenHead(ref.name, [tr('工作负载'), ref.kind, ref.namespace].join(' · ')) +
    observedWorkload(monitor, ref) +
    card(tr('归档事件'), rows || '<p class="small faint">' + esc(error || tr('未找到该工作负载的监控事件')) + '</p>') +
    '</div>';
}

export async function renderWorkloadHistory(el, ctx, ref) {
  const stamp = globalThis.location?.hash;
  el.innerHTML = workloadHistoryHtml(ref, [], null, tr('正在读取监控归档…'));
  const involved = [ref.kind, ref.namespace, ref.name].join('/');
  const [archive, overview] = await Promise.allSettled([
    ctx.api.events(100, { involved, showInfra: true }),
    ctx.api.request('v1/inner-devops/overview'),
  ]);
  if (!el.isConnected || globalThis.location?.hash !== stamp) return;
  const events = archive.value?.ok && Array.isArray(archive.value.data?.events)
    ? archive.value.data.events.filter((row) => row.involved === involved) : [];
  el.innerHTML = workloadHistoryHtml(ref, events, overview.value?.data?.monitor,
    archive.value?.ok ? '' : tr('监控归档暂不可读'));
}

export function render(el, ctx) {
  const { kind, namespace, name } = ctx.params || {};
  const ref = workloadRef([kind, namespace, name].join('/'));
  if (ref) return renderWorkloadHistory(el, ctx, ref);
  el.innerHTML = emptyBox(tr('工作负载地址无效'));
}
