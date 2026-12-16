import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { listRoute } from '../core/paged-list.js';
import { objRoute } from '../render/chips.js';
import { CORE_SCHEME_REF, schemeButton, schemeValue, showSettingsScheme } from './settings-scheme-view.js';

const groupsOfSettings = {
  taskScheduler: ['任务调度', '配置任务调度器是否运行、可以同时执行多少任务，以及失败重试的上限。'],
  scheduler: ['工作流调度', '控制定时巡检、工作流推进和巡检发现转议题的频率与门槛。'],
  runGovernance: ['运行治理', '控制工作流运行的受理速度、节点超时和历史归档。'],
  nodeExecute: ['节点执行', '控制工作流能否使用 NodeExecute 执行单元。'],
  connectops: ['连接执行', '控制工作流能否调用连接层执行交付操作。'],
  approval: ['审批', '设置审批等待时间，以及哪些低风险提案允许自动通过。'],
  innerJudge: ['事件判定', '选择负责判定的 Agent，并限制单次调用时间。'],
  verify: ['验证产物', '选择页面审计产生的验收报告和工作流计划是否入库，以及如何命名。'],
  sessionWatch: ['会话监控', '设置会话的心跳、停滞判定和自愈升级条件。'],
  ghIssueWatch: ['议题监控', '设置议题变化是否转成事件，以及扫描时每页取多少条。'],
  notify: ['通知', '设置通知的等级、去重、推送范围和事件唤醒。'],
  outbound: ['出站请求', '限制每次出站请求可以等待多久。'],
  metrics: ['指标', '设置指标采样窗口，以及阈值命中时是否发出事件。'],
  pageAudit: ['页面巡检', '设置巡检证据保存位置。'],
};

const fieldNames = {
  'taskScheduler.enabled': '启用任务调度',
  'taskScheduler.maxConcurrent': '全局并行任务上限',
  'taskScheduler.perService': '同一服务的并行上限',
  'taskScheduler.perRepo': '同一仓库的并行上限',
  'taskScheduler.maxAttempts': '任务尝试次数上限',
  'scheduler.reconcileInterval': '定时巡检间隔',
  'scheduler.advanceInterval': '工作流推进间隔',
  'scheduler.autoAudit.interval': '问题巡检间隔',
  'scheduler.autoAudit.max': '单轮巡检可提交的议题数',
  'scheduler.autoAudit.minCount': '合并成议题的最少样本数',
  'scheduler.autoAudit.dedup': '重复问题的合并窗口',
  'scheduler.autoAudit.repo': '接收议题的仓库',
  'scheduler.autoAudit.owner': '议题仓库的所有者',
  'scheduler.autoAudit.publish': '提交议题后发出事件',
  'scheduler.autoAudit.dryRun': '仅生成议题草稿',
  'scheduler.autoAudit.state': '议题去重记录位置',
  'runGovernance.sweep.apply': '自动处理超时运行',
  'runGovernance.sweep.archiveDays': '终态运行归档天数',
  'runGovernance.sweep.stuckTTL': '运行无进展判定时间',
  'runGovernance.runRate.max': '每个限速窗口受理的运行数',
  'runGovernance.runRate.window': '运行限速窗口',
  'runGovernance.nodeExecute.timeout': '单个节点执行超时',
  'runGovernance.ingest.semanticDedup': '相似升级事件去重',
  'nodeExecute.run': '启用节点执行单元',
  'connectops.run': '启用连接交付执行',
  'approval.timeout': '审批等待上限',
  'approval.proposalAutoApprove': '可自动通过的提案优先级',
  'innerJudge.agent': '负责事件判定的 Agent',
  'innerJudge.timeout': '单次事件判定超时',
  'verify.report.write': '保存验收报告',
  'verify.report.name': '验收报告命名模板',
  'verify.plan.write': '保存工作流计划',
  'verify.plan.name': '工作流计划命名模板',
  'sessionWatch.interval': '会话扫描间隔',
  'sessionWatch.heartbeat': '心跳发出间隔',
  'sessionWatch.stallThreshold': '会话无进展判定时间',
  'sessionWatch.healRetryLimit': '触发升级前的自愈次数',
  'sessionWatch.healWord': '首次自愈指令',
  'ghIssueWatch.watchSource': '将议题变化转为事件',
  'ghIssueWatch.perPage': '每页扫描议题数',
  'notify.dedupWindow': '通知合并时间',
  'notify.minLevel': '最低通知等级',
  'notify.pushEvents': '允许推送的事件',
  'notify.wake.cooldown': '事件唤醒冷却时间',
  'notify.wake.types': '允许唤醒任务的事件',
  'outbound.timeout': '单次出站请求超时',
  'metrics.source': '将指标阈值命中转为事件',
  'metrics.window': '指标采样窗口',
  'pageAudit.evidenceDir': '巡检证据目录',
};

export function coreFieldsOf(data, group) {
  return (data.fields || []).filter(({ path }) => path.startsWith(group + '.')).map((field) => ({
    path: 'spec.runtime.' + field.path,
    label: fieldNames[field.path] || field.path.split('.').at(-1),
    help: String(field.desc || '').replace(/（兼容 (?:flag|env) [^）]+）/g, ''),
    value: data.values?.[group]?.[field.path.slice(group.length + 1)],
    hotReload: field.hotReload,
  }));
}

function runtimeProjection(fields) {
  const runtime = Object.create(null);
  for (const field of fields) {
    const parts = field.path.split('.').slice(2);
    const leaf = parts.pop();
    const target = parts.reduce((item, part) => item[part] ??= Object.create(null), runtime);
    target[leaf] = field.value ?? null;
  }
  return { spec: { runtime } };
}

const route = objRoute('Scheme', 'builtin', 'default');

export async function mountCoreScheme(host, ctx, admin) {
  host.innerHTML = '<p class="workspace-document small faint" role="status">' + esc(tr('读取中…')) + '</p>';
  const [scheme, tunable] = (await Promise.allSettled([
    ctx.api.object('Scheme', 'builtin', 'default', { editor: true, signal: ctx.signal }),
    ctx.api.request('v1/scheme/tunable', { signal: ctx.signal }),
  ])).map((result) => result.value);
  if (!host.isConnected || ctx.signal?.aborted) return;
  const data = tunable?.ok ? tunable.data || {} : {};
  const values = data.values || {};
  const groups = [...Object.keys(groupsOfSettings).filter((group) => Object.hasOwn(values, group)),
    ...Object.keys(values).filter((group) => !Object.hasOwn(groupsOfSettings, group))];
  const editable = admin && scheme?.data?.editable !== false;
  const objectRoute = scheme?.ok ? listRoute(route, { from: 'system/scheme' }) : '';
  const editRoute = editable && objectRoute ? listRoute(route + '/edit', { from: 'system/scheme' }) : '';
  const action = editRoute ? '<a class="btn btn-primary sm" href="#/' + esc(editRoute) + '">' + esc(tr('编辑核心 Scheme')) + '</a>' : '';
  host.innerHTML = '<div class="workspace-section-heading"><div><h2>' + esc(tr('运行配置')) +
    '</h2><code class="settings-ref small faint">' + esc(CORE_SCHEME_REF) + '</code></div>' +
    '<div class="settings-core-actions">' + (groups.length ? schemeButton('查看本组 Scheme') : '') + action + '</div></div>' +
    (groups.length
      ? '<nav class="settings-tabs settings-subtabs" aria-label="' + esc(tr('运行模块')) + '">' +
        groups.map((group, index) => '<button class="btn btn-chip sm" type="button" data-core-group="' + index +
          '">' + esc(tr(groupsOfSettings[group]?.[0] || group)) + '</button>').join('') + '</nav><div data-core-fields></div>'
      : '<p class="workspace-document small faint">' + esc(tr(tunable?.ok ? '暂无可调配置' : '运行配置暂不可读')) + '</p>');
  const buttons = Array.from(host.querySelectorAll('[data-core-group]'));
  const fields = host.querySelector('[data-core-fields]');
  if (!fields) return;
  let active = 0;
  function select(index) {
    active = index;
    buttons.forEach((button, i) => {
      button.classList.toggle('active', i === index);
      button.setAttribute('aria-pressed', String(i === index));
    });
    const group = groups[index];
    const [label, description] = groupsOfSettings[group] || [group, ''];
    fields.innerHTML = '<div class="settings-group-heading"><h3>' + esc(tr(label)) + '</h3>' +
      (description ? '<p>' + esc(tr(description)) + '</p>' : '') + '</div><ul class="workspace-list">' +
      coreFieldsOf(data, group).map((field) => '<li class="workspace-list-row"><div class="workspace-list-copy">' +
        '<div class="workspace-row-title">' + esc(tr(field.label)) + '</div><code class="settings-ref small faint">' + esc(field.path) + '</code>' +
        (field.help ? '<p>' + esc(field.help) + '</p>' : '') + '</div><div class="workspace-row-tags"><span>' +
        esc(schemeValue(field.value)) + '</span><span class="chip tiny ' + (field.hotReload ? 'ok' : 'warn') + '">' +
        esc(tr(field.hotReload ? '保存后自动生效' : '重启后生效')) + '</span></div></li>').join('') + '</ul>';
  }
  host.querySelector('[data-settings-scheme]').addEventListener('click', () => {
    const group = groups[active];
    const [label, description] = groupsOfSettings[group] || [group, ''];
    const settings = coreFieldsOf(data, group);
    void showSettingsScheme({
      title: tr(label) + ' Scheme', description: tr(description), ref: CORE_SCHEME_REF,
      fields: settings, document: runtimeProjection(settings), route: objectRoute,
    });
  });
  buttons.forEach((button, index) => button.addEventListener('click', () => select(index)));
  select(Math.max(0, groups.indexOf(ctx.query?.group || new URLSearchParams(globalThis.location?.hash.split('?')[1]).get('group'))));
}
