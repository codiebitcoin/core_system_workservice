import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { listRoute } from '../core/paged-list.js';
import { objRoute } from '../render/chips.js';

const labels = {
  taskScheduler: '任务调度', scheduler: '工作流调度', runGovernance: '运行治理',
  nodeExecute: '节点执行', connectops: '连接执行', approval: '审批', innerJudge: '事件判定',
  verify: '验证', sessionWatch: '会话监控', ghIssueWatch: 'Issue 监控',
  notify: '通知', outbound: '出站策略', metrics: '指标', pageAudit: '页面巡检',
};
const route = objRoute('Scheme', 'builtin', 'default');

export async function mountCoreScheme(host, ctx, admin) {
  host.innerHTML = '<p class="workspace-document small faint" role="status">' + esc(tr('读取中…')) + '</p>';
  const [scheme, tunable] = (await Promise.allSettled([
    ctx.api.object('Scheme', 'builtin', 'default'),
    ctx.api.request('v1/scheme/tunable', { signal: ctx.signal }),
  ])).map((result) => result.value);
  if (!host.isConnected || ctx.signal?.aborted) return;
  const data = tunable?.data || {};
  const groups = Object.keys(data.values || {});
  const action = scheme?.ok ? '<a class="btn btn-secondary sm" href="#/' +
    esc(listRoute(route + (admin ? '/edit' : ''), { from: 'system/scheme' })) + '">' +
    esc(tr(admin ? '编辑 Scheme' : '查看 Scheme')) + '</a>' : '';
  host.innerHTML = '<div class="workspace-section-heading"><div><h2>' + esc(tr('运行配置')) +
    '</h2><div class="small faint"><code>Scheme/builtin/default</code></div></div>' + action + '</div>' +
    (groups.length
      ? '<nav class="settings-tabs settings-subtabs" aria-label="' + esc(tr('配置栏目')) + '">' +
        groups.map((group, index) => '<button class="btn btn-chip sm" type="button" data-core-group="' + index +
          '">' + esc(tr(labels[group] || group)) + '</button>').join('') + '</nav><div data-core-fields></div>'
      : '<p class="workspace-document small faint">' + esc(tr(tunable?.ok ? '暂无可调配置' : '可调配置暂不可读')) + '</p>');
  const buttons = Array.from(host.querySelectorAll('[data-core-group]'));
  const fields = host.querySelector('[data-core-fields]');
  if (!fields) return;
  function select(index) {
    buttons.forEach((button, i) => {
      button.classList.toggle('active', i === index);
      button.setAttribute('aria-pressed', String(i === index));
    });
    const group = groups[index];
    const values = data.values[group] || {};
    fields.innerHTML = '<ul class="workspace-list">' + (data.fields || []).filter(({ path }) => path.startsWith(group + '.'))
      .map((field) => {
        const leaf = field.path.slice(group.length + 1);
        const value = values[leaf];
        return '<li class="workspace-list-row"><div class="workspace-list-copy"><code class="workspace-row-title">' + esc(leaf) + '</code>' +
          (field.desc ? '<p>' + esc(field.desc) + '</p>' : '') + '</div><div class="workspace-row-tags"><code>' +
          esc(value == null || value === '' ? tr('缺省') : String(value)) + '</code><span class="chip tiny ' + (field.hotReload ? 'ok' : 'warn') + '">' +
          esc(tr(field.hotReload ? '热生效' : '需重启')) + '</span></div></li>';
      }).join('') + '</ul>';
  }
  buttons.forEach((button, index) => button.addEventListener('click', () => select(index)));
  select(0);
}
