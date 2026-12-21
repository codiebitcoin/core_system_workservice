/* DevOps 工作台：首页展示运行概况，Chat 单独建会话并使用 devops-core-agent。 */

import { canSendFiles, attachmentSubmission, fileComposerHtml, lockAttachmentComposer, mountFileComposer } from './chat-files.js';
import { esc } from '../core/format.js';
import { chip, screenHead, skeletonRows } from '../render/chips.js';
import { t as tr } from '../core/i18n.js';
import { devopsTabsHtml } from './devops-tabs.js';
import { chatFaces } from '../core/core-faces.js';
import { sessionRoute } from './home.js';
import { buildHealthModel, workflowRunRoute } from './devops-sre-health.js';
import { bindDevopsRecovery, recoveryGroups, recoveryGroupsHtml, workflowPauseHtml } from './devops-recovery.js';
import { runStatusWord } from './run-identity.js';
import { DEVOPS_CHAT_ROUTE, DEVOPS_HOME_ROUTE } from './devops-sre-status.js';
import { wfEnabledOf } from './workflow-manage.js';
import { verdictBarHtml, RUNS_SUMMARY_URL, RUNS_WINDOW_URL, ERROR_EVENTS_URL } from './devops-sre.js';

/** 本页身份（路由词 + agent + scope 三处同名同源）。路由常量真源在 devops-sre-status.js
 * （main.js 只静态依赖那份纯常量，不静态拉页面模块）。 */
export { DEVOPS_HOME_ROUTE } from './devops-sre-status.js';
export const DEVOPS_AGENT = 'devops-core-agent';
export const DEVOPS_SCOPE = 'devops';

export const DEVOPS_QUESTIONS = Object.freeze([
  '检查磁盘和内存用量',
  '分析最近失败的工作流',
  '磁盘空间不足时如何处理？',
]);

/* ---------- 工作流运行：域内内嵌展示（不跳 #/workflows） ---------- */

/** devops 域内置流程兜底名单（只在 workflow 对象缺席/未声明域时兜底，不作为唯一判据）。 */
export const DEVOPS_WORKFLOW_FALLBACK = Object.freeze([
  'devops-patrol', 'devops-respond', 'inspection-hang', 'builtin-devops-core',
]);

const wfObjName = (w) => String((w && (w.name || (w.metadata && w.metadata.name))) || '');

/** workflow 名是否 devops 域（纯函数）：优先按 workflow 对象声明判——
 * metadata.scope=devops 或 labels.domain=devops 算 devops；显式声明了别的域=不算；
 * 对象缺席/未声明域才落到内置名单。不硬编码死名单做唯一判据。 */
export function isDevopsWorkflowName(name, wfObjects) {
  const n = String(name || '').trim();
  if (!n) return false;
  const objs = Array.isArray(wfObjects) ? wfObjects : [];
  const obj = objs.find((w) => wfObjName(w) === n);
  if (obj) {
    const meta = obj.metadata || {};
    const labels = obj.labels || meta.labels || (obj.spec && obj.spec.labels) || {};
    const scope = String(obj.scope || meta.scope || (obj.spec && obj.spec.scope) || '');
    const domain = String(labels.domain || '');
    if (scope === 'devops' || domain === 'devops') return true;
    if (scope && scope !== 'devops') return false;
    if (domain && domain !== 'devops') return false;
  }
  return DEVOPS_WORKFLOW_FALLBACK.includes(n);
}

/** run 列表 → devops 域 run（纯函数）。 */
export function devopsRunsOf(runs, wfObjects) {
  return (Array.isArray(runs) ? runs : []).filter((r) =>
    isDevopsWorkflowName(r && (r.workflow || r.name), wfObjects));
}

/** devops run 按 workflow 归组：workflow 名 + 全部 run + 失败计数（纯函数）。 */
export function devopsRunsGroups(runs, wfObjects) {
  const map = new Map();
  for (const r of devopsRunsOf(runs, wfObjects)) {
    const wf = String((r && (r.workflow || r.name)) || '') || '(未命名)';
    if (!map.has(wf)) map.set(wf, { workflow: wf, runs: [], failed: 0 });
    const g = map.get(wf);
    g.runs.push(r);
    const st = String((r && (r.status || r.state)) || '');
    if (st === 'failed' || st === 'error') g.failed += 1;
  }
  return [...map.values()];
}

const runNo = (r) => r?.run ?? r?.no ?? '';
const runLabel = (r) => '#' + (String(runNo(r)) || '—');

function runBadge(run) {
  const status = run.status || run.state;
  const tone = ['error', 'failed', 'suspended'].includes(status) ? 'warn'
    : ['done', 'converged', 'success', 'ok'].includes(status) ? 'ok'
    : status === 'running' ? 'acc' : 'mute';
  return chip(runStatusWord({ ...run, status }), tone);
}

/** 一行一个工作流。最新状态与窗口内的失败总数分开展示。 */
export function devopsRunsHtml(runs, wfObjects, unavailable = false) {
  const groups = devopsRunsGroups(runs, wfObjects);
  const workflows = Array.isArray(wfObjects) ? wfObjects : [];
  const details = (g, pausedWorkflow) => '<div class="dv-run-detail" data-dv-wf-detail="' + esc(g.workflow) + '" hidden>' +
    g.runs.map((r) => '<div class="mini-row"><div class="mr-main"><div>' +
      '<b class="mono">run ' + esc(runLabel(r)) + '</b> ' +
      runBadge(r) + ' ' +
      (r && r.phase ? '<span class="small faint">' + esc(tr('相位 ') + String(r.phase)) + '</span> ' : '') +
      (r && r.involved ? '<span class="small faint">' + esc(tr('涉及 ') + String(r.involved)) + '</span> ' : '') +
      '<a class="lk" href="#/' + esc(workflowRunRoute(g.workflow, runNo(r))) + '">' + esc(tr('查看详情')) + '</a>' +
      '</div></div></div>').join('') +
    (pausedWorkflow
      ? '<details><summary>' + esc(tr('停用与恢复')) + '</summary>' + workflowPauseHtml(pausedWorkflow) + '</details>' : '') +
    recoveryGroupsHtml(g.workflow, recoveryGroups(g.runs, 'failed'), 'failed') +
    recoveryGroupsHtml(g.workflow, recoveryGroups(g.runs, 'suspended'), 'suspended') + '</div>';
  const rows = groups.map((g) => {
    const latest = g.runs.reduce((a, b) => Number(runNo(a)) > Number(runNo(b)) ? a : b);
    const workflow = workflows.find((item) => wfObjName(item) === g.workflow);
    const paused = workflow && !wfEnabledOf(workflow);
    return '<button type="button" class="dv-run-row" data-dv-wf-row="' + esc(g.workflow) + '" aria-expanded="false">' +
      '<span class="dv-run-name"><b>' + esc(g.workflow) + '</b>' + (paused ? chip(tr('已挂起'), 'warn') : '') + '</span>' +
      '<span class="dv-run-meta small faint"><span class="mono">' + esc(runLabel(latest)) + '</span>' +
      (latest.phase ? '<span>' + esc(latest.phase) + '</span>' : '') + '</span>' +
      '<span class="dv-run-state">' + runBadge(latest) + '</span>' +
      '<span class="dv-run-failures small">' + (g.failed ? esc(tr('近期失败')) + ' ×' + g.failed : '') + '</span>' +
      '</button>' + details(g, paused ? workflow : null);
  }).join('');
  const empty = unavailable ? tr('暂时无法读取运行记录') : tr('暂无 DevOps 工作流运行记录');
  return '<section class="workspace-surface dv-runs" data-dv-runs-block>' +
    '<header><h2>' + esc(tr('工作流运行')) + '</h2>' +
    '<a class="lk small" href="#/workflows" data-dv-runs-all>' + esc(tr('查看全部')) + ' →</a></header>' +
    (rows || '<div class="small faint" data-dv-runs-empty>' + esc(empty) + '</div>') + '</section>';
}

export function bindDevopsRuns(el) {
  el.addEventListener('click', (ev) => {
    const row = ev.target.closest('[data-dv-wf-row]');
    if (!row || !el.contains(row)) return;
    const detail = row.nextElementSibling;
    detail.hidden = !detail.hidden;
    row.setAttribute('aria-expanded', String(!detail.hidden));
  });
}

/** 知识内核条：Agent 声明里注入了什么（规则/流程/文档/事件各几个），缺席=显式提示。 */
export function knowledgeChipHtml(agentRes, spec = parseAgentSpec(agentRes?.data)) {
  if (!agentRes?.ok) {
    return '<div class="dv-kb" data-dv-kb="absent">' + chip(tr('知识内核未接入'), 'warn') +
      '<span>' + esc(tr('将按普通模式回答')) + '</span></div>';
  }
  const { rules, workflows, docs, events } = spec;
  if (!rules.length && !workflows.length && !docs.length && !events.length) {
    return '<div class="dv-kb" data-dv-kb="empty">' + chip(tr('知识内核为空'), 'warn') +
      '<span>' + esc(tr('尚未配置流程、规则、文档或事件域')) + '</span></div>';
  }
  const counts = [tr('流程') + ' ' + workflows.length, tr('规则') + ' ' + rules.length,
    tr('文档') + ' ' + docs.length, tr('事件域') + ' ' + events.length];
  return '<div class="dv-kb" data-dv-kb="ok">' + chip(DEVOPS_AGENT, 'acc') +
    '<span>' + esc(counts.join(' · ')) + '</span>' +
    (workflows.length ? '<span>' + esc(workflows.join('、')) + '</span>' : '') + '</div>';
}

/** Agent content 的最小投影（与后端 composeKnowledge 同口径；解析失败=全空）。 */
export function parseAgentSpec(data) {
  const out = { rules: [], workflows: [], docs: [], events: [], tasks: [] };
  const content = String((data && (data.content || (data.raw && data.raw.content))) || '');
  if (!content) return out;
  const block = (key) => {
    const re = new RegExp('^\\s*' + key + ':\\s*\\[([^\\]]*)\\]', 'm');
    const m = re.exec(content);
    if (!m) {
      // 块式列表：key:\n  - a\n  - b
      const blockRe = new RegExp('^\\s*' + key + ':\\s*\\n((?:\\s*-\\s*.+\\n)+)', 'm');
      const bm = blockRe.exec(content);
      if (!bm) return [];
      return bm[1].split('\n').map((l) => l.replace(/^\s*-\s*/, '').replace(/^["']|["']$/g, '').trim()).filter(Boolean);
    }
    return m[1].split(',').map((x) => x.trim().replace(/^["']|["']$/g, '')).filter(Boolean);
  };
  const refs = block('refs');
  out.workflows = refs.filter((r) => r.startsWith('Workflow/'));
  out.docs = refs.filter((r) => !r.startsWith('Workflow/'));
  /* docsPolicy.read 也是可读文档模式（与后端 composeKnowledge 同口径，两处计数一致）。 */
  out.docs = out.docs.concat(block('read'));
  out.rules = block('globalRuleRefs');
  out.events = block('eventScopes');
  out.tasks = block('defaultTasks');
  return out;
}

function sampleButtons(tasks) {
  const list = tasks?.length ? tasks : DEVOPS_QUESTIONS;
  return [...new Set(list)].slice(0, 6).map((task) =>
    '<button type="button" data-dv-sample="' + esc(tr(task)) + '">' + esc(tr(task)) + '</button>').join('');
}

export function composerHtml(tasks) {
  return '<div class="workspace-surface dv-box" data-dv-box>' +
    '<textarea data-dv-text rows="2" placeholder="' + esc(tr('描述要排查的服务、告警或工作流…')) +
    '" aria-label="' + esc(tr('对话输入')) + '"></textarea>' +
    '<div class="dv-tools">' + fileComposerHtml() +
    '<button type="button" class="btn btn-primary sm" data-dv-send>' + esc(tr('发送')) +
    ' <span aria-hidden="true">↑</span></button></div></div>' +
    '<div class="small" data-dv-note role="status"></div>' +
    '<div class="dv-samples" data-dv-samples>' + sampleButtons(tasks) + '</div>';
}

function note(el, msg) {
  const n = el.querySelector && el.querySelector('[data-dv-note]');
  if (n) { n.textContent = String(msg || ''); n.classList?.toggle('cc-working', !!el.querySelector('[data-dv-send]')?.hasAttribute?.('aria-busy')); }
}

/** 发送：建会话（带 agent+scope）→ 发送 → 进会话屏。与主首页同一条通路，零第二套实现。 */
const devopsSessions = new WeakMap();
export async function submitDevopsHome(el, ctx) {
  const ta = el.querySelector('[data-dv-text]');
  const btn = el.querySelector('[data-dv-send]');
  const text = String((ta && ta.value) || '').trim();
  const f = chatFaces();
  const upload = typeof f?.sendFiles === 'function' ? attachmentSubmission(el, text) : null;
  if ((!text && !upload) || btn?.hasAttribute?.('aria-busy') || ctx.signal?.aborted) return false;
  if (!f || typeof f.create !== 'function' || typeof f.send !== 'function') {
    note(el, tr('对话通路未注入，消息未发送'));
    return false;
  }
  if (btn) { btn.disabled = true; btn.setAttribute?.('aria-busy', 'true'); }
  lockAttachmentComposer(el, true);
  let sid = upload?.sessionId || devopsSessions.get(ta) || '';
  if (!sid) note(el, tr('正在创建 devops 会话…'));
  let crStatus = 0;
  if (!sid) {
    try {
      const cr = await f.create({ agent: DEVOPS_AGENT, scope: DEVOPS_SCOPE });
      crStatus = Number((cr && cr.status) || 0);
      if (crStatus === 200 && cr.data && cr.data.sessionId) sid = String(cr.data.sessionId);
    } catch { /* 下方显式失败形态 */ }
  }
  if (ctx.signal?.aborted) return false;
  if (!sid) {
    if (btn) { btn.removeAttribute?.('aria-busy'); btn.disabled = !ta?.value?.trim() && !upload; }
    lockAttachmentComposer(el, false);
    note(el, tr('新会话创建失败') + '（' + (crStatus || '—') + '）');
    return false;
  }
  if (ta) devopsSessions.set(ta, sid);
  if (upload) upload.sessionId = sid;
  note(el, tr('正在发送…'));
  let r;
  try {
    r = upload ? await f.sendFiles(sid, text, upload.files, upload.key) : await f.send(sid, text);
  } catch (e) {
    r = { status: 0, data: { error: String((e && e.message) || e) } };
  }
  const accepted = r?.status === 200 || (r?.status === 202 && !!r.data?.accepted && !!r.data.requestId);
  if (ctx.signal?.aborted) return accepted;
  if (accepted) {
    if (ta) devopsSessions.delete(ta);
    lockAttachmentComposer(el, false, upload);
    if (ta) ta.value = '';
    note(el, tr('已送达，正在打开会话…'));
    if (!ctx.signal?.aborted) ctx.go(sessionRoute(sid));
    return true;
  }
  if (btn) { btn.removeAttribute?.('aria-busy'); btn.disabled = !ta?.value?.trim() && !upload; }
  lockAttachmentComposer(el, false);
  note(el, tr('发送失败') + '（' + String((r && r.status) || 0) +
    ((r && r.data && r.data.error) ? ' · ' + String(r.data.error) : '') + '）');
  return false;
}

/** 绑定 composer（Enter 发送 / 点发送 / 示例 chip 回填）。 */
export function bindComposer(el, ctx) {
  const ta = el.querySelector && el.querySelector('[data-dv-text]');
  const btn = el.querySelector && el.querySelector('[data-dv-send]');
  if (!ta || !btn) return;
  const sync = () => {
    btn.disabled = btn.hasAttribute?.('aria-busy') || (!ta.value.trim() && !canSendFiles(el));
  };
  mountFileComposer(el, ta, {
    changed: sync,
    enabled: () => typeof chatFaces()?.sendFiles === 'function',
    dropTarget: el.querySelector('[data-dv-box]'),
  });
  sync();
  ta.addEventListener('input', sync);
  ta.addEventListener('keydown', (ev) => {
    if (ev.key === 'Enter' && !ev.shiftKey && !ev.isComposing && ev.keyCode !== 229) { ev.preventDefault(); submitDevopsHome(el, ctx); }
  });
  btn.addEventListener('click', () => submitDevopsHome(el, ctx));
  el.addEventListener('click', (ev) => {
    const b = ev.target.closest && ev.target.closest('[data-dv-sample]');
    if (!b || !el.contains(b)) return;
    ta.value = String(b.getAttribute('data-dv-sample') || '');
    sync();
    ta.focus();
  });
}

function workbenchHead(route) {
  const delivery = route === DEVOPS_HOME_ROUTE
    ? '<a class="lk small" href="#/dev-overview">' + esc(tr('内部交付')) + ' ↗</a>' : '';
  return screenHead(tr('DevOps 工作台'), '', delivery) + devopsTabsHtml(route);
}

export function shellHtml() {
  return '<div class="view-inner workspace-page dv-home">' + workbenchHead(DEVOPS_HOME_ROUTE) +
    '<div data-dv-facts>' + skeletonRows(1) + '</div>' +
    '<div data-dv-runs>' + skeletonRows(1) + '</div></div>';
}

export function chatShellHtml() {
  return '<div class="view-inner workspace-page dv-chat">' + workbenchHead(DEVOPS_CHAT_ROUTE) +
    composerHtml() + '<div data-dv-kb-slot>' + skeletonRows(1) + '</div></div>';
}

async function request(ctx, path) {
  try {
    return await ctx.api.request(path);
  } catch (err) {
    return { ok: false, status: 0, error: String(err?.message || err) };
  }
}

export async function render(el, ctx) {
  el.innerHTML = shellHtml();
  const home = el.querySelector('.dv-home');
  const metrics = home.querySelector('[data-devops-tab="metrics/workflows"]');
  const prefetch = () => {
    if (!ctx.signal?.aborted) void import('./workflow-metrics.js')
      .then(mod => { if (!ctx.signal?.aborted) mod.warmMetrics(ctx.api); }).catch(() => {});
  };
  // Start the default 7-day read on entry. A click joins this request, even on touch.
  if (metrics && !globalThis.navigator?.connection?.saveData) prefetch();
  metrics?.addEventListener('pointerenter', prefetch, { once: true });
  metrics?.addEventListener('focus', prefetch, { once: true });
  const [host, summary, runs, events, version, workflows] = await Promise.all([
    'v1/host-metrics', RUNS_SUMMARY_URL, RUNS_WINDOW_URL, ERROR_EVENTS_URL, 'v1/version', 'v1/workflows',
  ].map((path) => request(ctx, path)));
  if (ctx.signal?.aborted || !el.contains(home)) return;
  const model = buildHealthModel({ host, summary, runs, events, version, workflows });
  home.querySelector('[data-dv-facts]').innerHTML = verdictBarHtml(model);
  const slot = home.querySelector('[data-dv-runs]');
  const wfs = workflows?.ok && (workflows.data?.workflows || workflows.data?.items);
  const records = runs?.ok && (runs.data?.runs || runs.data?.items);
  slot.innerHTML = devopsRunsHtml(records, wfs || [], !runs?.ok);
  bindDevopsRuns(slot);
  bindDevopsRecovery(slot, ctx);
}

export async function renderChat(el, ctx) {
  el.innerHTML = chatShellHtml();
  const chat = el.querySelector('.dv-chat');
  bindComposer(chat, ctx);
  const agent = await request(ctx, 'v1/objects/Agent/' + DEVOPS_AGENT + '?scope=global');
  if (ctx.signal?.aborted || !el.contains(chat)) return;
  // 只替换提示与示例，保留用户在加载期间输入的内容和附件。
  const spec = parseAgentSpec(agent?.ok ? agent.data : null);
  chat.querySelector('[data-dv-kb-slot]').innerHTML = knowledgeChipHtml(agent, spec);
  if (spec.tasks.length) chat.querySelector('[data-dv-samples]').innerHTML = sampleButtons(spec.tasks);
}
