/* approval-parties.js —— #454 审批/授权两闸的申请方与裁决方标注（permission.md 规则 9）。
 *
 * 用户裁定（2026-12-10）：「现在页面没有标注申请方和授权方。就让我审批。批什么授权啥？好像都没写。」
 * 规则 9：审批页/授权弹窗必须标注——申请方（subject/agent + source 来源）、授权键
 * （permissionScope/action 或审批对象 target）、justification 理由原文、裁决方（谁在批）。
 * 规则 7：授权（Grant=权限放行）与审批（Approval=内容审计）分面渲染、不得混用同一视图。
 *
 * 本模块只做三件事（纯函数零 DOM——node 机械直测）：
 * ① applicantOf：从待批项/apply_log 行回捞申请方（subject + 来源 + 理由）——不按缺席编造；
 * ② adjudicatorHtml：裁决方信息条（当前登录主体 + 岗位提示）；
 * ③ runApprovalTargetHtml：运行审批的工作流、System、Scope 和申请来源。
 *
 * 数据可得性：subject 来源=apply_log 行（denial 行必带 subject，opslog §2 契约）——
 * GET /v1/history/{kind}/{name} 现捞；理由=reasonRef/summary/digest 原文直投；裁决方=
 * localStorage.cc.subject（api.js X-Core-Subject 同源——登录回执写入，缺席=单操作员缺省）。 */

import { esc, relAge, trunc } from '../core/format.js';
import { t as tr, getLocale } from '../core/i18n.js';
import { chipGo, involvedRoute } from '../render/chips.js';

/* ── 裁决方（谁在批）── */

/** 当前登录主体（X-Core-Subject 写面头同源——cc.subject 由 login.js rememberSubject 写入）。
 * 缺席=单操作员缺省形态（与后端 controlActor 的 console-operator 缺省对齐，不编造人名）。 */
export function currentSubject() {
  let s = null;
  try { s = JSON.parse(localStorage.getItem('cc.subject') || 'null'); } catch { s = null; }
  const user = String((s && s.user) || '');
  if (user) return user;
  const roles = (s && Array.isArray(s.roles)) ? s.roles.map(String).filter(Boolean) : [];
  if (roles.length) return roles.join(',');
  return 'console-operator';
}

/** 裁决方信息条：申请方 → 裁决方（规则 9 头部信息条——谁申请、谁在批一眼分立）。 */
export function adjudicatorHtml(applicantText) {
  return '<div data-ap-parties class="kit-dashbox">' +
    '<span class="small"><span class="faint">' + esc(tr('申请方')) + '</span> <b class="mono">' +
    esc(applicantText || tr('未见账（来源缺席）')) + '</b></span>' +
    '<span class="faint">→</span>' +
    '<span class="small"><span class="faint">' + esc(tr('裁决方')) + '</span> <b class="mono">' +
    esc(currentSubject()) + '</b> <span class="faint small">' + esc(tr('（当前登录主体）')) + '</span></span>' +
    '</div>';
}

/* ── 申请方回捞（纯函数）── */

/** 申请方主体形态（apply_log subject 列：user 优先，断言次之，匿名=anonymous）。 */
export function applicantSubjectOf(row) {
  const r = row && typeof row === 'object' ? row : {};
  const s = String(r.subject || '').trim();
  if (!s || s === 'anonymous') return '';
  return s;
}

/** 申请方来源形态：draft.fieldManager（agent:editor / console:… / judge:…）→
 * 事件 source 字段 → apply_log.fieldManager——permission/core/human/proposal:auto 族形态直投。 */
export function applicantSourceOf(row) {
  const r = row && typeof row === 'object' ? row : {};
  const cands = [r.fieldManager, r.source, r.writer].map((v) => String(v == null ? '' : v).trim());
  const hit = cands.find((v) => v && v !== '-');
  return hit || '';
}

/** 申请方理由原文：justification/reasonRef/summary/digest 直投（不编造——缺席=空）。 */
export function applicantJustificationOf(row) {
  const r = row && typeof row === 'object' ? row : {};
  for (const f of ['justification', 'reason', 'reasonRef', 'summary', 'digest']) {
    const v = String(r[f] == null ? '' : r[f]).trim();
    if (v) return v;
  }
  return '';
}

/** 一行申请方描述（主体 + 来源拼接；两者皆缺=空串——调用方出「未见账」诚实形态）。 */
/** 来源词人话（2026-12-17 用户令「修复各种用词黑化」）：(apply) 这类机器形态不展示。 */
const SOURCE_HUMAN = {
  apply: '系统自动受理',
  draft: '人工起草',
  event: '事件触发',
  judge: '智能体判定',
  console: '人工操作',
  agent: '智能体',
  timer: '定时触发',
  permission: '权限申请（permission）',
};

/** 来源 → 人话（未登记词原样回退——不编造；带机器标点的词把原词附在括号里可核对）。 */
export function sourceHumanOf(src) {
  const raw = String(src || '').trim();
  if (!raw) return '';
  if (SOURCE_HUMAN[raw]) return SOURCE_HUMAN[raw];
  const head = raw.split(':')[0];
  const human = SOURCE_HUMAN[head] || raw;
  return human === raw ? raw : human + '（' + raw + '）';
}

export function applicantTextOf(row) {
  const parts = [];
  const sub = applicantSubjectOf(row);
  const src = applicantSourceOf(row);
  if (sub) parts.push(sub);
  if (src) parts.push('(' + sourceHumanOf(src) + ')');
  return parts.join(' ').trim() || (src ? sourceHumanOf(src) : '');
}

/** 待批项 → 申请方候选行（纯投影，零网络）：
 * - draft：fieldManager=来源，summary=理由；
 * - run：involved=触发锚（谁派的单），suspendWhy=挂起原因；
 * - proposal：writer/fieldManager=来源，summary=理由；
 * - event：involved + summary（ApprovalNeeded 归档行）；
 * - bind：reason=裁决请求原文。
 * 深捞（apply_log denial 行回捞）=异步 hydrateApplicant 单独走——这里只投在册字段。 */
export function applicantRowOf(it) {
  switch (it?.kind) {
    case 'draft': {
      const d = it.draft || {};
      return { subject: d.subject || '', fieldManager: d.fieldManager || d.writer || '', source: d.source || '', summary: d.summary || '', reasonRef: d.reasonRef || '' };
    }
    case 'run': {
      const r = it.run || {};
      return { subject: r.triggerActor || '', source: r.triggerSource || '', involved: r.involved || '', eventId: r.eventId || '', summary: r.suspendWhy || '' };
    }
    case 'proposal': {
      const p = it.proposal || {};
      return { subject: p.subject || p.proposer || '', fieldManager: p.fieldManager || p.writer || '', source: p.source || '', summary: p.summary || '' };
    }
    case 'event': {
      const e = it.ev || {};
      return { subject: e.actor || e.subject || '', source: e.source || '', involved: e.involved || '', eventId: e.eventId || '', summary: e.summary || e.digest || '' };
    }
    case 'bind': {
      const b = it.bind || {};
      return { subject: '', fieldManager: 'judge:bind', source: '', summary: b.reason || '' };
    }
    default: return null;
  }
}

/** 申请方一行 HTML（在册字段投影——主体/来源全缺=「未见账」不编造）。 */
export function applicantLineHtml(row) {
  const text = applicantTextOf(row);
  const event = row?.eventId;
  const target = row?.involved;
  const route = event ? 'event/' + encodeURIComponent(event) : involvedRoute(target);
  const link = route ? ' ' + chipGo(event ? tr('来源事件') : target, route, 'mute') : '';
  return '<div class="small mt-1" data-ap-applicant ><span class="faint">' +
    esc(tr('申请方')) + '</span> <b class="mono">' + esc(text || tr('未见账（申请主体未记录）')) + '</b>' + link + '</div>';
}

/** 理由原文一行（justification/reasonRef/summary——缺席=零行，不占版面）。 */
export function justificationLineHtml(row) {
  const v = applicantJustificationOf(row);
  if (!v) return '';
  return '<div class="small mt-1" data-ap-justification ><span class="faint">' +
    esc(tr('申请理由')) + '</span><div class="pre-line lh-155 mt-05">' +
    esc(trunc(v, 400)) + '</div></div>';
}

/** 对象应用史回捞申请方（#454 口径：subject 列回捞——GET /v1/history/{kind}/{name} 现读；
 * 首个带 subject 的行=最近一次判定主体）。网络/缺席=空串（调用方保留「未见账」形态）。 */
export async function fetchApplicantFromHistory(api, kind, scope, name) {
  if (!api || typeof api.request !== 'function') return null;
  try {
    const r = await api.request('v1/history/' + encodeURIComponent(String(kind || '')) + '/' +
      encodeURIComponent(String(name || '')) + '?scope=' + encodeURIComponent(String(scope || 'global')) + '&limit=5');
    if (!r || !r.ok) return null;
    const rows = (r.data && Array.isArray(r.data.entries)) ? r.data.entries : [];
    for (const row of rows) {
      const sub = applicantSubjectOf(row);
      if (sub || applicantSourceOf(row)) return { subject: sub, fieldManager: applicantSourceOf(row), source: '', summary: '', reasonRef: String(row.reasonRef || '') };
    }
    return null;
  } catch { return null; }
}

/** Resolve the event that actually opened this approval, or the history of its exact object. */
export async function resolveApprovalApplicant(api, item) {
  const recorded = applicantRowOf(item);
  if (!recorded || !api) return recorded;
  const fromEvent = (event) => ({
    subject: event.actor || event.subject || recorded.subject || '',
    source: event.source || recorded.source || '',
    involved: event.involved || recorded.involved || '',
    eventId: event.eventId || recorded.eventId || '',
    summary: recorded.summary || event.summary || '',
  });
  if (item.kind === 'run' || item.kind === 'event') {
    let id = recorded.eventId;
    let trace;
    if (!id && item.kind === 'run' && item.run?.run && api.workflowRunTrace) {
      const result = await api.workflowRunTrace(item.run.run);
      trace = result?.data;
      id = trace?.trigger?.eventId;
    }
    if (id) {
      const linked = (trace?.events || []).find((event) => event.eventId === id);
      if (linked?.source) return fromEvent(linked);
      const event = (await api.event?.(id))?.data?.event;
      if (event) return fromEvent(event);
      return { ...recorded, eventId: id };
    }
    const dedup = item.run?.dedupKey || trace?.trigger?.dedupKey || '';
    if (dedup.startsWith('manual:')) return { ...recorded, source: 'manual' };
    if (dedup.startsWith('timer:')) return { ...recorded, source: 'timer' };
    return recorded;
  }
  if (applicantSourceOf(recorded)) return recorded;
  const obj = item.kind === 'draft' ? item.draft : item.proposal;
  if (!obj?.name) return recorded;
  const history = await fetchApplicantFromHistory(api, item.kind === 'proposal' ? 'Proposal' : obj.kind, obj.scope, obj.name);
  return history ? { ...recorded, ...history, summary: recorded.summary } : recorded;
}

/* ── 授权分面（规则 7：授权弹窗独立——批的是能力不是内容）── */

/** 授权键 permissionScope/action 拆词（键形 scope/action——如 systems/develop/* / write）。 */
export function grantKeyParts(action) {
  const raw = String(action || '').trim();
  if (!raw) return { scope: '', action: '' };
  const i = raw.lastIndexOf('/');
  if (i <= 0) return { scope: '', action: raw };
  return { scope: raw.slice(0, i), action: raw.slice(i + 1) };
}

/** 运行审批按这次运行展示。普通审批闸的记忆由运行引擎按流程配置处理。 */
export function runApprovalTargetHtml(anchor, run, resume, applicant) {
  const target = grantKeyParts(String(anchor || '').replace(/^Workflow\//, ''));
  const scope = target.scope;
  const system = scope && !['global', 'builtin'].includes(scope)
    ? scope.replace(/^systems\//, '').split('/')[0] : '';
  const line = (label, value) => '<div class="small mt-1"><span class="faint">' +
    esc(tr(label)) + '</span> <span class="mono">' + esc(value || tr('未记录')) + '</span></div>';
  return '<div data-run-approval-target>' +
    line('工作流', target.action) +
    line('运行', run > 0 ? '#' + run : '') +
    line('System', system || (scope ? tr('全局') : '')) +
    line('Scope', scope) +
    applicantLineHtml(applicant) + justificationLineHtml(applicant) +
    '<p class="small mt-2">' + esc(tr(resume
      ? '本次批准后，这条运行从升级暂停点恢复。'
      : '本次批准后，这条运行从当前等待点继续。')) + '</p>' +
    '</div>';
}

/** 相对时间（relAge 直投——授权账行显示用；缺席=空）。 */
export function grantedAgeOf(row) {
  const at = String((row && row.grantedAt) || '');
  return at ? (relAge(at) || '') : '';
}

/** 授权有效期形态（permission.md 规则 6/7，#457 三态落地）：
 * -1=永久（仅人工吊销/rv 变更失效）；0=一批一效（不记忆）；>0=时长窗——按 expiresAt 出
 * 「还剩 Xh/Xm」或「已过期」。授权行字段缺席=空串（不编造有效期）。 */
export function grantExpiryText(row, nowMs) {
  const r = row && typeof row === 'object' ? row : {};
  const ttl = Number(r.grantTtl);
  if (!Number.isFinite(ttl) || !('grantTtl' in r)) return '';
  if (ttl < 0) return tr('永久（仅人工吊销或对象改版失效）');
  if (ttl === 0) return tr('一批一效（每次都审批，不记忆）');
  const expiresAt = String(r.expiresAt || '');
  if (!expiresAt) return tr('有效期 ') + Math.round(ttl) + tr(' 秒');
  const ms = Date.parse(expiresAt);
  if (!Number.isFinite(ms)) return tr('有效期 ') + Math.round(ttl) + tr(' 秒');
  const leftSec = Math.max(0, Math.round((ms - (nowMs || Date.now())) / 1000));
  if (leftSec <= 0) return tr('已过期（需重新审批）');
  const en = getLocale() === 'en';
  if (leftSec < 60) return tr('还剩 ') + leftSec + (en ? 's' : ' 秒');
  if (leftSec < 3600) return tr('还剩 ') + Math.round(leftSec / 60) + (en ? 'm' : ' 分钟');
  if (leftSec < 86400) return tr('还剩 ') + Math.round(leftSec / 3600) + (en ? 'h' : ' 小时');
  return tr('还剩 ') + Math.round(leftSec / 86400) + (en ? 'd' : ' 天');
}

/** 授权有效期一行（授权账面展示——空形态=零行，不占版面）。 */
export function grantExpiryHtml(row, nowMs) {
  const text = grantExpiryText(row, nowMs);
  if (!text) return '';
  return '<div class="small faint mt-1" data-ap-grant-expiry >' +
    '<span class="faint">' + esc(tr('有效期')) + '</span> <b>' + esc(text) + '</b></div>';
}
