/* magpie-metric.js —— #255 LLM 指标页（llm-metric-system / magpie-metric-system-instance）。
 *
 * 页面做三件事：
 *   ① 读声明（GET /v1/metric-system）：docker 部署形态、标准安装步骤、指标示例；
 *   ② 建/更新 magpie-metric-system-instance（走唯一 apply 通路，rv 乐观锁）；
 *   ③ 一键安装（POST /v1/connectops/magpie/install）与指标查询
 *      （GET /v1/connectops/magpie/metric-query）——失败显式展示 steps/rollback 与 403 形态。
 * 写面开关由 ConnectorOps config.writeEnabled 决定，本页不绕过（关闭=403 是验收形态）。 */

import { esc } from '../core/format.js';
import { chip, emptyBox, kv, screenHead } from '../render/chips.js';
import { t as tr } from '../core/i18n.js';
import { confirmModal } from './modal.js';
import { devopsTabsHtml } from './devops-tabs.js';
import {
  METRIC_ROUTE, WINDOWS, GROUP_BYS, WRITE_DISABLED_REASON,
  normalizeSystem, normalizeMetric, normalizeInstall,
} from './magpie-metric-status.js';

export { METRIC_ROUTE };

function num(v) { const n = Number(v); return Number.isFinite(n) ? n : 0; }
function humanMs(ms) {
  const v = num(ms);
  if (v < 1000) return v + ' ms';
  if (v < 60000) return (v / 1000).toFixed(1) + ' s';
  return (v / 60000).toFixed(1) + ' min';
}

function chipsOf(view) {
  return chip(tr('指标只读'), 'mute') + ' ' +
    chip(view.deployment.hostPort ? view.deployment.hostPort + '→' + view.deployment.containerPort : '—', 'mute') + ' ' +
    chip(view.scope || '—', 'mute');
}

/** 部署形态卡（声明投影；镜像/端口/卷/env/凭据引用逐项可见）。 */
export function deploymentHtml(view) {
  const d = view.deployment || {};
  const rows = [
    [tr('镜像'), '<span class="mono">' + esc(d.image || '—') + '</span>'],
    [tr('容器'), '<span class="mono">' + esc(d.containerName || '—') + '</span>'],
    [tr('端口'), '<span class="mono">' + esc(String(d.hostPort || 0)) + ' → ' + esc(String(d.containerPort || 0)) + '</span>'],
    [tr('卷'), '<span class="mono">' + esc((d.volumes || []).join('  ') || '—') + '</span>'],
    [tr('env'), '<span class="mono">' + esc((d.env || []).join('  ') || '—') + '</span>'],
    [tr('凭据引用'), '<span class="mono">' + esc((d.secretRefs || []).join('  ') || '—') + '</span>'],
    [tr('健康/指标路径'), '<span class="mono">' + esc(d.healthPath || '—') + ' · ' + esc(d.metricsPath || '—') + '</span>'],
  ];
  return '<section class="card" data-mm-deployment="1"><div class="card-h"><span class="h-title">' +
    esc(tr('Docker 部署配置')) + '</span></div><div class="card-b">' + kv(rows) + '</div></section>';
}

/** 标准安装步骤（pull → up → health → metric；phase 原样展示）。 */
export function planHtml(plan) {
  const rows = (plan || []).map((s) => '<div class="mini-row" data-mm-plan-step="' + esc(s.id) + '">' +
    '<span class="mr-main"><b>' + esc(s.title || s.id) + '</b> ' + chip(s.phase || '—', 'mute') + '</span></div>').join('');
  return '<section class="card" data-mm-plan="1"><div class="card-h"><span class="h-title">' +
    esc(tr('标准安装流程')) + '</span></div><div class="card-b">' +
    (rows || emptyBox(tr('安装步骤未声明'), tr('声明里没有安装步骤'))) + '</div></section>';
}

/** 指标回执卡：totals + 维度分组 + units（单位显式）。 */
export function metricHtml(metric, state, reason) {
  if (state === 'error') {
    const auth = reason === '指标服务鉴权失败，请检查连接配置后刷新';
    return '<section class="card" data-mm-metric="error"><div class="card-h"><span class="h-title">' +
      esc(tr('查询结果')) + '</span></div><div class="card-b"><div class="usage-card err">' +
      chip(tr('读取失败'), 'esc') + ' ' + esc(tr(auth ? reason : '指标服务暂不可用，请稍后重试。')) + '</div>' +
      (reason && !auth ? '<details class="read-error-details"><summary>' + esc(tr('技术详情')) +
        '</summary><p>' + esc(reason) + '</p></details>' : '') + '</div></section>';
  }
  if (!metric) {
    return '<section class="card" data-mm-metric="idle"><div class="card-h"><span class="h-title">' +
      esc(tr('查询结果')) + '</span></div><div class="card-b">' +
      emptyBox(tr('尚未查询'), tr('点「查询指标」按窗口/维度聚合 token 与耗时')) + '</div></section>';
  }
  const t = metric.totals || {};
  const units = metric.units || {};
  const totals = '<div class="usage-card">' +
    '<span class="usage-metric"><b>' + esc(units.requests || 'count') + '</b> <span class="mono" data-mm-total-requests>' + esc(String(t.requests || 0)) + '</span></span>' +
    '<span class="usage-metric"><b>token</b> <span class="mono" data-mm-total-tokens>' + esc(String(t.totalTokens || 0)) + '</span>' +
    '<span class="small faint"> (' + esc(String(t.promptTokens || 0)) + '/' + esc(String(t.completionTokens || 0)) + ')</span></span>' +
    '<span class="usage-metric"><b>' + esc(units.elapsedMs || 'milliseconds') + '</b> <span class="mono" data-mm-total-elapsed>' + esc(humanMs(t.elapsedMs)) + '</span></span>' +
    '<span class="usage-metric"><b>avg</b> <span class="mono">' + esc(humanMs(t.avgElapsedMs)) + '</span></span>' +
    '</div>';
  const groupRows = (metric.groups || []).slice(0, 12).map((g) => '<div class="mini-row" data-mm-group="' + esc(g.key) + '">' +
    '<span class="mr-main"><b>' + esc(g.key || 'unknown') + '</b> ' +
    '<span class="small faint">requests ' + esc(String(g.requests || 0)) + ' · tokens ' +
    esc(String(g.totalTokens || 0)) + ' · ' + esc(humanMs(g.elapsedMs)) + '</span></span></div>').join('');
  const groups = groupRows || '<div class="small faint" data-mm-metric-empty>' + esc(tr('窗口内无可解析样本（state=') + metricStateWord(metric) + '）') + '</div>';
  return '<section class="card" data-mm-metric="' + esc(metricStateWord(metric)) + '"><div class="card-h">' +
    '<span class="h-title">' + esc(tr('指标查询')) + '</span><span class="h-right">' +
    chip(metric.window || '—', 'mute') + ' ' + chip(metric.groupBy || '—', 'mute') + ' ' +
    chip('samples=' + String(metric.samples || 0), 'mute') + '</span></div><div class="card-b">' +
    totals + '<div class="small faint mt-2">' + esc(metric.since || '') + ' → ' + esc(metric.until || '') + '</div>' +
    groups + '</div></section>';
}

function metricStateWord(metric) {
  if (!metric) return 'idle';
  if (metric.samples === 0 || (metric.totals && metric.totals.requests === 0)) return 'empty';
  return 'ok';
}

/** install 结果卡：steps + rollback（失败步保持 failed，回滚动作逐条可见）。 */
export function installResultHtml(norm) {
  if (!norm || norm.state === 'idle') return '';
  const head = norm.state === 'ok' ? chip(tr('安装完成'), 'ok')
    : (norm.state === 'write-disabled' ? chip(tr('写面关闭'), 'warn') : chip(tr('安装失败'), 'esc'));
  const steps = (norm.steps || []).map((s) => '<div class="mini-row" data-mm-step="' + esc(s.id) + '" data-mm-step-status="' + esc(s.status) + '">' +
    '<span class="mr-main"><b>' + esc(s.title || s.id) + '</b> ' + chip(s.status || '—', s.status === 'done' ? 'ok' : (s.status === 'failed' ? 'esc' : 'mute')) +
    (s.detail ? '<div class="mr-sub small mono">' + esc(s.detail) + '</div>' : '') + '</span></div>').join('');
  const rollback = (norm.rollback || []).length
    ? '<div class="small faint">' + esc(tr('回滚')) + '</div>' + norm.rollback.map((s) => '<div class="mini-row" data-mm-rollback="' + esc(s.id) + '">' +
      '<span class="mr-main"><b>' + esc(s.title || s.id) + '</b> ' + chip(s.status || '—', s.status === 'done' ? 'ok' : 'mute') +
      (s.detail ? '<div class="mr-sub small mono">' + esc(s.detail) + '</div>' : '') + '</span></div>').join('')
    : '';
  const reason = norm.state === 'ok' ? '' : '<div class="usage-card err" data-mm-install-reason>' + esc(norm.reason || WRITE_DISABLED_REASON) + '</div>';
  return '<section class="card" data-mm-install="' + esc(norm.state) + '"><div class="card-h"><span class="h-title">' +
    esc(tr('安装结果')) + '</span><span class="h-right">' + head + '</span></div><div class="card-b">' +
    reason + steps + rollback + '</div></section>';
}

/** 页面内容（纯函数；render 注入数据并绑定动作）。 */
export function magpieMetricBodyHtml(system) {
  if (!system || system.state === 'error') {
    return screenHead(tr('LLM 指标'), tr('llm-metric-system · magpie-metric-system-instance')) +
      devopsTabsHtml(METRIC_ROUTE) +
      emptyBox(tr('声明读取失败'), (system && system.reason) || '');
  }
  const v = system.view;
  const actions = '<button type="button" class="btn btn-secondary sm" data-mm-refresh>' + esc(tr('刷新')) + '</button>' +
    '<button type="button" class="btn btn-secondary sm" data-mm-create>' + esc(tr('建 / 更新实例')) + '</button>' +
    '<button type="button" class="btn btn-secondary sm" data-mm-install>' + esc(tr('一键安装 magpie')) + '</button>';
  return screenHead(tr('LLM 指标'), tr('token / 耗时 / 模型分布 · magpie 网关部署与指标自检'), actions) +
    devopsTabsHtml(METRIC_ROUTE) +
    '<div class="small faint mb-2">' + chipsOf(v) + ' · <span class="mono">' + esc(v.system) + '</span> → <span class="mono">' + esc(v.instanceName) + '</span></div>' +
    deployCardActions(v) +
    metricHtml(null, 'idle', '') +
    '<details class="metric-deployment"><summary>' + esc(tr('部署配置与安装步骤')) + '</summary>' +
    deploymentHtml(v) + planHtml(v.installPlan) + '</details>' +
    '<div data-mm-install-slot></div>' +
    '<div data-mm-msg class="small faint mt-2"></div>';
}

export function magpieMetricHtml(system) {
  return '<div class="view-inner workspace-page" data-cc-magpie-metric="1">' + magpieMetricBodyHtml(system) + '</div>';
}

function deployCardActions(v) {
  const opts = WINDOWS.map((w) => '<option value="' + esc(w) + '">' + esc(w) + '</option>').join('');
  const groups = GROUP_BYS.map((g) => '<option value="' + esc(g) + '">' + esc(g) + '</option>').join('');
  return '<section class="card" data-mm-query="1"><div class="card-h"><span class="h-title">' + esc(tr('指标查询')) + '</span></div>' +
    '<div class="card-b"><div class="d-flex align-items-center gap-2 flex-wrap">' +
    '<label class="small faint">' + esc(tr('时间范围')) + '<select class="inp" data-mm-window>' + opts + '</select></label>' +
    '<label class="small faint">' + esc(tr('分组方式')) + '<select class="inp" data-mm-group>' + groups + '</select></label>' +
    '<button type="button" class="btn btn-primary" data-mm-query-btn>' + esc(tr('查询指标')) + '</button>' +
    '</div></div></section>';
}

function showMetric(el, norm) {
  const slot = el.querySelector('[data-mm-metric]');
  if (!slot) return;
  const holder = document.createElement('div');
  holder.innerHTML = metricHtml(norm.metric, norm.state, norm.reason);
  slot.replaceWith(holder.firstElementChild);
}

function showInstall(el, norm) {
  const slot = el.querySelector('[data-mm-install-slot]');
  if (!slot) return;
  slot.innerHTML = installResultHtml(norm);
}

/** 页面入口（screenOf 包装调用）：读声明 → 首轮查一次指标；动作全部走既有 API 面。 */
export function render(el, ctx) {
  el.innerHTML = '<div class="view-inner workspace-page" data-cc-magpie-metric="1"><div data-mm-body>' +
    screenHead(tr('LLM 指标'), tr('正在加载…'), '') + devopsTabsHtml(METRIC_ROUTE) +
    emptyBox(tr('正在读取 llm-metric-system 声明'), '') + '</div></div>';
  const body = el.querySelector('[data-mm-body]');
  const stamp = ctx.router.current ? ctx.router.current.route : '';
  const alive = () => !ctx.signal?.aborted && body?.isConnected !== false &&
    (!ctx.router.current || ctx.router.current.route === stamp);

  const draw = (system) => {
    body.innerHTML = magpieMetricBodyHtml(system);
    bind(system);
  };

  const bind = (system) => {
    if (!system || system.state !== 'ok') return;
    const v = system.view;
    const q = (sel) => body.querySelector(sel);
    const msg = (text) => { const n = q('[data-mm-msg]'); if (n) n.textContent = text; };
    const windowOf = () => (q('[data-mm-window]') || {}).value || '1h';
    const groupOf = () => (q('[data-mm-group]') || {}).value || 'model';

    const query = async () => {
      const submit = q('[data-mm-query-btn]');
      if (!submit || submit.disabled) return;
      const controls = [submit, q('[data-mm-window]'), q('[data-mm-group]')].filter(Boolean);
      controls.forEach(control => { control.disabled = true; });
      submit.textContent = tr('查询中…');
      try {
        const r = await ctx.api.magpieMetric(windowOf(), groupOf());
        if (alive()) showMetric(body, normalizeMetric(r));
      } catch {
        if (alive()) showMetric(body, { state: 'error', reason: tr('暂时无法读取数据') });
      } finally {
        controls.forEach(control => { control.disabled = false; });
        submit.textContent = tr('查询指标');
      }
    };
    q('[data-mm-query-btn]')?.addEventListener('click', query);
    q('[data-mm-refresh]')?.addEventListener('click', () => render(el, ctx));

    q('[data-mm-create]')?.addEventListener('click', async () => {
      msg(tr('正在建/更新实例 ') + v.instanceName + '…');
      let rv = 0;
      const cur = await ctx.api.object('ServiceInstance', v.scope, v.instanceName);
      if (cur.ok && cur.data && cur.data.resourceVersion != null) rv = Number(cur.data.resourceVersion) || 0;
      const r = await ctx.api.apply({
        kind: 'ServiceInstance', scope: v.scope, name: v.instanceName, resourceVersion: rv,
        content: v.instance, fieldManager: 'console:magpie-metric', reasonRef: 'magpie-metric:instance',
      });
      if (!alive()) return;
      if (r.ok) {
        msg(tr('实例已建/更新：') + v.scope + '/' + v.instanceName + tr('（rv=') + String((r.data && r.data.rv) != null ? r.data.rv : '?') + tr('）'));
      } else {
        msg(tr('建实例失败：') + String(r.error || r.status));
      }
    });

    q('[data-mm-install]')?.addEventListener('click', async (event) => {
      const button = event.currentTarget;
      const ask = await confirmModal({
        title: tr('安装 Magpie'),
        initialFocus: '[data-cc-modal-cancel]',
        body: esc(tr('安装会拉取镜像、启动容器并检查健康和指标。检查失败时会回滚。')),
        confirmText: tr('确认安装'),
      });
      if (!ask || !alive() || !button.isConnected) return;
      button.disabled = true;
      msg(tr('正在安装 Magpie…'));
      try {
        const r = await ctx.api.magpieInstall({ window: windowOf() });
        if (!alive() || !button.isConnected) return;
        const norm = normalizeInstall(r);
        showInstall(body, norm);
        msg(norm.state === 'ok' ? tr('安装完成') : (norm.state === 'write-disabled' ? tr(WRITE_DISABLED_REASON) : tr('安装失败：') + norm.reason));
        if (norm.state === 'ok') await query();
      } catch {
        if (alive()) msg(tr('暂时无法确认安装结果，请刷新后核对。'));
      } finally {
        if (button.isConnected) button.disabled = false;
      }
    });

    query();
  };

  (async () => {
    const system = normalizeSystem(await ctx.api.metricSystem());
    if (!alive()) return;
    draw(system);
  })().catch((err) => {
    if (alive()) body.innerHTML = emptyBox(tr('LLM 指标读取失败'), String((err && err.message) || err));
  });
}
