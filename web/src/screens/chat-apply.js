/* chat-apply.js —— #68 ③④ 编辑会话文档 / 确认视图 / 会话文档修改清单（R-ENG-7 #84 零语义拆分）。
 * 依赖单向：只依赖 chat-state.js 叶子 + 既有公用模块；不 import chat.js / chat-dock.js / chat-stream.js。
 * 所有函数体逐字保留 HEAD，仅补 export 关键字。 */

import { esc, trunc, relAge } from '../core/format.js';
import { chip } from '../render/chips.js';
import { t as tr } from '../core/i18n.js';
import { diffLines, renderDiff, diffStats } from '../render/diff.js';
import { renderMarkdown, splitFrontmatter, rawDisclosure } from '../render/md.js';
import { metaHeaderHtml, frontMetaOf } from '../render/meta-header.js';
import { approveDesign } from './design-apply-policy.js';
import { htmlModal, toast } from './modal.js';
import { enter } from '../library/motion.js';
import { CHAT } from './chat-state.js';

/** ③ 文档编辑会话目标归一：宿主只给真 ref 才认；缺席=普通会话（零编造）。 */
export function editTargetOf(signal) {
  const s = signal && typeof signal === 'object' ? signal : null;
  if (!s) return null;
  const name = String(s.name || '');
  const path = String(s.path || '');
  if (!name && !path) return null;
  const kind = String(s.kind || '');
  const scope = String(s.scope || 'global');
  const key = name || path.split('/').pop() || '';
  return {
    kind: kind || 'DesignDoc',
    scope,
    name: key,
    repo: String(s.repo || ''),
    path: path || name,
    label: String(s.label || (kind ? kind + '/' + scope + '/' + key : (path || name))),
    content: s.content != null ? String(s.content) : undefined,
  };
}

/** 终端界面跳转（agent-terminal overlay）：会话 id 含 run-N:name（service 会话）才可跳；
 * 返回 location.search 查询词（?agent-terminal=N/name），普通会话=空串（按钮不出现）。 */
export function agentTerminalQueryOf(sessionId) {
  const m = String(sessionId || '').match(/run-(\d+):([a-z0-9][a-z0-9_-]*)/i);
  return m ? 'agent-terminal=' + m[1] + '/' + m[2] : '';
}

export function terminalButtonHtml(sessionId) {
  const q = agentTerminalQueryOf(sessionId);
  return q ? '<button type="button" class="btn btn-secondary sm" data-cc-terminal-jump="' + esc(q) +
    '" title="' + esc(tr('在终端界面打开')) + '">' + esc(tr('终端')) + '</button>' : '';
}

export function wireTerminalJump(el) {
  el.querySelector('[data-cc-terminal-jump]')?.addEventListener('click', (ev) => {
    const q = (ev.currentTarget && ev.currentTarget.getAttribute('data-cc-terminal-jump')) || '';
    if (q && typeof location !== 'undefined') location.search = '?' + q;
  });
}

/** install 引导预填（workflow-management「连接 GitHub」→ chat install 会话）：
 * 前段=从 session hash query 摘 mode=install&prompt；后段=预填 composer 首条引导词即清。 */
export function installPromptFromSession(rawId) {
  try {
    const q = String(globalThis.location?.hash || '').split('?')[1] || '';
    const qp = new URLSearchParams(q);
    if (qp.get('mode') === 'install' && qp.get('prompt')) {
      history.replaceState(null, '', location.pathname + location.search + '#/session/' + rawId);
      return qp.get('prompt');
    }
  } catch { /* query 解析失败=无引导 */ }
  return '';
}

export function prefillInstallPrompt(el, promptText) {
  if (!promptText) return;
  const pre = el.querySelector('[data-cc-text]');
  if (pre) pre.value = String(promptText);
}

/* The shared context toggle also handles editing sessions. */
export function editPaneButtonsHtml() {
  return '<button type="button" class="btn btn-secondary sm" data-cc-doc-toggle aria-pressed="true" title="' + esc(tr('展开/收起左侧文档')) + '">' + esc(tr('文档')) + '</button>';
}

export function wireEditPanes(el) {
  const main = el.querySelector('[data-cc-main]');
  const button = el.querySelector('[data-cc-doc-toggle]');
  if (!main || !button) return;
  button.addEventListener('click', () => {
    button.setAttribute('aria-pressed', String(!main.classList.toggle('doc-hidden')));
  });
}

/** Scheme 组件「在会话中编辑」一次性投递：sessionStorage 读完即清（零编造，损坏=普通会话）。 */
export function stagedEditTargetOf() {
  if (typeof sessionStorage === 'undefined') return null;
  try {
    const staged = JSON.parse(sessionStorage.getItem('__CC_CHAT_EDIT_TARGET__') || 'null');
    sessionStorage.removeItem('__CC_CHAT_EDIT_TARGET__');
    return editTargetOf(staged);
  } catch { return null; }
}

/** 宿主注入位（多别名兼容）；只接受对象形态，空值一律降级普通会话。 */export function editTargetFromWindow(w) {
  const host = w && typeof w === 'object' ? w : null;
  if (!host) return null;
  return editTargetOf(host.__CC_CHAT_EDIT_TARGET__ || host.__CC_EDIT_TARGET__ || host.__CC_CHAT_EDIT__);
}

/** ③ 文档本体（中间栏）：frontmatter 不入正文，元数据走公用 header，原文字折叠。 */
export function editDocBodyHtml(content, target) {
  const s = String(content == null ? '' : content);
  if (!s.trim()) {
    return '<div class="chat-edit-empty">' + esc(tr('文档正文暂不可读——恢复后重进本会话即现读。')) + '</div>';
  }
  const t = target || {};
  const meta = frontMetaOf(s, t.kind, t.scope, t.name);
  return '<div class="chat-edit-doc">' +
    metaHeaderHtml(meta, {}) +
    '<div class="chat-md" data-cc-edit-md>' + renderMarkdown(splitFrontmatter(s).body) + '</div>' +
    rawDisclosure(tr('原文'), s) + '</div>';
}

/** ④ scheme 文件判别（路径形态保守判据；非 scheme 不画 scheme 差异块）。 */
export function schemePathOf(path) {
  const p = String(path || '').toLowerCase();
  return /(^|\/)schemes?(\/|$)|scheme\.ya?ml$/.test(p);
}

/** ④ 会话文档修改清单 → 确认视图模型。 */
export function applyModelOf(data, sessionId) {
  const base = normalizeDocEdits(data, sessionId, Infinity);
  return {
    present: base.present,
    sessionId: base.sessionId,
    count: base.count,
    files: Array.from(new Map(base.items.map(x => {
      const key = x.repo + '::' + x.path;
      return [key, { ...x, key, scheme: schemePathOf(x.path) }];
    })).values()),
  };
}

/** ④ YAML 标量字段抽取（只认 `缩进 key: 值` 且值非容器/注释；人工可改的就是这些真字段）。 */
export function schemeFieldsOf(content, cap = 40) {
  const out = [];
  String(content == null ? '' : content).split('\n').forEach((line) => {
    if (out.length >= (Number(cap) || 40)) return;
    if (/^\s*(#|-|>|\|)/.test(line)) return;
    const m = /^(\s*)([A-Za-z_][\w.-]*)\s*:\s*([^#\n]*?)(\s*)$/.exec(line);
    if (!m) return;
    const value = m[3].trim();
    if (!value || /^[\[{]/.test(value)) return;
    out.push({ key: m[2], value, indent: m[1].length });
  });
  return out;
}

/** ④ 人工改值 → 新正文（逐行替换同名字段标量；键不存在=原样，零编造字段）。 */
export function applySchemeValues(content, edits) {
  const e = edits && typeof edits === 'object' ? edits : {};
  return String(content == null ? '' : content).split('\n').map((line) => {
    const m = /^(\s*)([A-Za-z_][\w.-]*)\s*:\s*([^#\n]*?)(\s*)$/.exec(line);
    if (!m || !Object.prototype.hasOwnProperty.call(e, m[2])) return line;
    const v = String(e[m[2]] == null ? '' : e[m[2]]).replace(/[\r\n]+/g, ' ').trim();
    return m[1] + m[2] + ': ' + v;
  }).join('\n');
}

/** ④ scheme 差异块（复用 diff.renderDiff 红绿形态；可展开手调）。 */
export function schemeDiffHtml(diff) {
  const d = diff || {};
  const lines = Array.isArray(d.schemeLines) ? d.schemeLines : [];
  const st = diffStats(lines);
  return '<details class="chat-scheme" open><summary class="chat-scheme-sum">' +
    '<span class="ex-chev">▶</span>' + esc(tr('scheme 变更')) + ' ' +
    chip('+' + st.add + ' / -' + st.del, 'llm') +
    '<button type="button" class="btn btn-ghost sm" data-cc-scheme-expand>' + esc(tr('展开手调')) + '</button></summary>' +
    '<div class="chat-scheme-body">' + renderDiff(lines) + '</div></details>';
}

/** ④ 确认视图：文件列表 + 当前文件 diff + scheme 差异 + 确认/返回；右侧 expand 由 dock 接管。 */
export function applyProgress(a) {
  const all = a.model.files.filter(f => f.draftPresent);
  const pending = all.filter(f => !a.diffs[f.key]?.saved);
  const missing = pending.filter(f => !a.diffs[f.key]);
  const unreadable = pending.filter(f => a.diffs[f.key]?.error);
  const done = all.length - pending.length;
  const failed = pending.find(f => a.diffs[f.key]?.failure);
  return { pending, unreadable, failed, done, total: all.length,
    ready: !a.busy && !!pending.length && !missing.length && !unreadable.length &&
      pending.every(f => !!(f.repo && f.path && a.diffs[f.key].next)),
    loading: missing.length };
}

export function applyViewHtml(model, diffs, activeKey, busy = false) {
  const m = model || { present: false, files: [] };
  const files = (Array.isArray(m.files) ? m.files : []).filter(Boolean);
  const key = activeKey || (files[0] && files[0].key) || '';
  const chosen = files.find((f) => f.key === key) || files[0] || null;
  const d = chosen ? ((diffs || {})[chosen.key] || null) : null;
  const status = applyProgress({ model: m, diffs: diffs || {}, busy });
  const { total, loading, done, unreadable, failed } = status;
  const progress = loading ? tr('正在读取差异') + ' ' + (total - loading) + '/' + total
    : busy ? tr('正在应用…') + ' ' + done + '/' + total
    : unreadable.length ? tr('部分差异无法读取')
    : total ? tr('已应用') + ' ' + done + '/' + total : tr('没有待应用的草稿');
  const rows = files.length ? files.map((f) => {
    const state = diffs?.[f.key];
    const st = f.draftPresent && !state ? chip(tr('读取中'), 'mute')
      : state?.saving ? chip(tr('正在应用…'), 'warn')
      : state?.error || state?.failure ? chip(tr('失败'), 'err')
      : state?.saved || f.status === 'applied' ? chip(tr('已生效'), 'ok')
      : f.status === 'review' ? chip(tr('草稿待审'), 'warn') : chip(tr('仅留痕'), 'mute');
    return '<button type="button" class="chat-apply-file' + (chosen && f.key === chosen.key ? ' on' : '') +
      '" data-cc-apply-file="' + esc(f.key) + '"><span class="chat-apply-file-n">' + esc(trunc(f.path, 42)) + '</span>' +
      '<span class="chat-apply-file-s">' + st + (f.scheme ? chip('scheme', 'llm') : '') + '</span></button>';
  }).join('') : '<div class="small faint">' + esc(tr('本次会话没有文档修改记录——确认视图无文件可显示。')) + '</div>';
  const body = d
    ? (d.error ? '<div class="small faint">' + esc(d.error) + '</div>' : renderDiff(d.lines))
    : '<div class="small faint">' + esc(chosen?.draftPresent ? tr('正在读取差异') : tr('这份文件没有可对比的草稿正文（草稿不可用或读取失败）。')) + '</div>';
  const scheme = chosen && chosen.scheme && d && !d.error && !d.saved && !busy ? schemeDiffHtml(d) : '';
  return '<div class="chat-apply" data-cc-apply-view>' +
    '<div class="chat-apply-head"><span class="h-title">' + esc(tr('确认修改')) + '</span>' +
    '<span role="status" class="' + (busy || loading ? 'cc-working' : '') + '">' + esc(progress) + '</span>' +
    '<span class="chat-apply-acts">' +
    (unreadable.length && !loading ? '<button type="button" class="btn btn-secondary sm" data-cc-apply-reload>' + esc(tr('重新读取')) + '</button>' : '') +
    '<button type="button" class="btn btn-primary sm" data-cc-apply-ok aria-busy="' + busy + '"' +
    (status.ready ? '' : ' disabled') + '>' + esc(busy ? tr('处理中') : failed ? tr('重试失败项') : tr('确认')) + '</button>' +
    '<button type="button" class="btn btn-secondary sm" data-cc-apply-back' + (busy ? ' disabled' : '') + '>' + esc(tr('返回')) + '</button>' +
    '</span></div>' +
    '<div class="chat-apply-cols"><div class="chat-apply-files" data-cc-apply-files>' + rows + '</div>' +
    '<div class="chat-apply-main" data-cc-apply-main>' +
    (chosen ? '<div class="chat-apply-path mono">' + esc(chosen.path) +
      '<button type="button" class="btn btn-ghost sm" data-cc-apply-expand>' + esc(tr('在右侧展开完整文档')) + '</button></div>' : '') +
    (d?.failure && !d.error ? '<div role="alert">' + esc(d.failure) + '</div>' : '') + body + scheme + '</div></div></div>';
}
/* ---------- 会话文档修改清单（issue #35；纯函数零 DOM 直测） ---------- */

/** GET /v1/sessions/{sessionId}/doc-edits 载荷 → 视图模型。 */
export function normalizeDocEdits(data, sessionId, limit = 20) {
  const d = data && typeof data === 'object' ? data : {};
  const rows = Array.isArray(d.items) ? d.items : [];
  return {
    present: Array.isArray(d.items),
    sessionId: String(d.sessionId || sessionId || ''),
    count: Number(d.count) || 0,
    items: rows.slice(0, limit).map((r) => {
      const x = r && typeof r === 'object' ? r : {};
      const draft = x.draft && typeof x.draft === 'object' ? x.draft : null;
      return {
        ts: String(x.ts || ''), eventId: String(x.eventId || ''),
        repo: String(x.repo || ''), path: String(x.path || ''),
        action: String(x.action || ''),
        delta: String(Number(x.oldLines) || 0) + '→' + String(Number(x.newLines) || 0),
        status: String(x.status || 'untracked'),
        summary: String(x.summary || ''),
        draftPresent: !!(draft && draft.present),
        appliedAt: String(x.appliedAt || ''),
      };
    }),
  };
}

/** 清单卡渲染（用户视角：改了哪些文件 + 行数变化 + 何时 + 审批/生效状态）。 */
export function docEditsHtml(m) {
  const model = m && typeof m === 'object' ? m : { present: false, items: [] };
  const head = '<div class="card-h"><span class="h-title">' + esc(tr('文档修改')) + '</span>' +
    '<span class="h-right">' + (model.present ? chip(String(model.count || 0), 'mute') : chip(tr('面缺席'), 'warn')) + '</span></div>';
  const review = model.present ? model.items.filter((x) => x.status === 'review').length : 0;
  const banner = review
    ? '<div class="small esc mb-15">' + esc(tr('工作树有改动未回填：') + review + tr(' 份草稿待审——批准并 Apply 后才生效。')) + '</div>'
    : '';
  const body = !model.present
    ? '<div class="small faint">' + esc(tr('文档修改暂不可读（恢复后重进即现读）。')) + '</div>'
    : !model.items.length
      ? '<div class="small faint">' + esc(tr('无文档修改记录。')) + '</div>'
      : model.items.map((it) => {
        const go = it.repo ? '#/designdoc/' + encodeURIComponent(it.repo) + '/' + it.path.split('/').map(encodeURIComponent).join('/') : '';
        const name = go
          ? '<span class="lk mono" data-go="' + esc(go) + '">' + esc(trunc(it.path, 56)) + '</span>'
          : '<b class="mono">' + esc(trunc(it.path, 56)) + '</b>';
        const st = it.status === 'applied' ? chip(tr('已生效'), 'ok')
          : it.status === 'review' ? chip(tr('草稿待审'), 'warn')
            : chip(tr('仅留痕'), 'mute');
        const when = it.ts ? esc(relAge(it.ts) || it.ts.slice(0, 19).replace('T', ' ')) : '';
        const note = esc(tr('行数 ') + it.delta + (it.summary ? ' · ' + trunc(it.summary, 72) : ''));
        return '<div class="mini-row"' + (go ? ' data-go="' + esc(go) + '"' : '') + '><div class="mr-main"><div>' +
          name + ' ' + st + '</div><div class="mr-sub small">' + when + (when ? ' · ' : '') + note + '</div></div></div>';
      }).join('');
  return '<div class="card">' + head + '<div class="card-b">' + banner + body + '</div></div>';
}

/** 会话详情页右栏「文档修改」卡（数据面=GET /v1/sessions/{id}/doc-edits；读失败显式降级）。 */
export async function mountDocEdits(el, ctx, sessionId) {
  if (!el?.querySelector || !sessionId) return;
  const box = el.querySelector('[data-doc-edits-panel]');
  const review = el.querySelector('[data-cc-review-drafts]');
  if (!box && !review) return;
  if (box) box.hidden = false;
  // The standalone session has a composer but no document history panel.
  const stamp = globalThis.location?.hash;
  const revision = [sessionId, CHAT.lastSeq, !!CHAT.state?.running, CHAT.readOnly].join(':');
  if (!ctx && !box && review.dataset.checked === revision) return;
  const api = ctx?.api || globalThis.window?.__CC_CONSOLE_CTX__?.api || CHAT.ctx?.api;
  if (review && review.dataset.session !== sessionId) {
    review.dataset.session = sessionId;
    review.hidden = true;
  }
  let r;
  try { r = await api?.request?.('v1/sessions/' + encodeURIComponent(sessionId) + '/doc-edits'); }
  catch { r = null; }
  if (globalThis.location?.hash !== stamp || (review && review.dataset.session !== sessionId)) return;
  const model = normalizeDocEdits(r?.ok ? r.data : null, sessionId);
  if (review) {
    review.dataset.checked = r?.ok ? revision : '';
    review.hidden = CHAT.readOnly || !model.items.some(item => item.draftPresent && item.repo && item.path);
  }
  if (!box) return;
  box.innerHTML = '<div class="card">' + docEditsHtml(model) + '</div>' +
    '<div data-chat-m3-chain></div>';
  if (r?.ok) void mountChainAnchor(box, api, sessionId, stamp || '');
}

/** #451 chat M3 下游链进展锚（CodeDiffReport→builtin-devops-core）——现读 /v1/events 与
 * /v1/runs，只投影已发生事实；读失败=卡槽空（不谎称结论）。与 doc-edits 同挂载点，不新增
 * 右栏槽位。hash 变化即放弃过期回执（与 mountDocEdits 同 stamp 口径）。 */
export async function mountChainAnchor(box, api, sessionId, stamp) {
  const slot = box && box.querySelector ? box.querySelector('[data-chat-m3-chain]') : null;
  if (!slot || !api || typeof api.request !== 'function') return;
  const [evRes, runRes] = await Promise.all([
    api.request('v1/events?limit=100').catch(() => ({ ok: false })),
    api.request('v1/workflows/runs?limit=100').catch(() => ({ ok: false })),
  ]);
  if ((typeof location !== 'undefined' ? location.hash : '') !== stamp) return;
  const events = evRes && evRes.ok && evRes.data ? (evRes.data.events || evRes.data.items || []) : [];
  const runs = runRes && runRes.ok && runRes.data ? (runRes.data.runs || runRes.data.items || []) : [];
  if (!events.length && !runs.length) { slot.innerHTML = ''; return; }
  const { normalizeChainAnchor, chainAnchorHtml } = await import('./chat-m3-chain.js');
  slot.innerHTML = chainAnchorHtml(normalizeChainAnchor(events, runs, ''));
}
/** ④ 用户明确说「确认修改」→ 切确认视图（按 seq 销账，轮询不重复触发）。 */
export function detectApplyIntent(nodes) {
  for (const n of (Array.isArray(nodes) ? nodes : [])) {
    if (!n || n.kind !== 'user' || typeof n.text !== 'string') continue;
    const words = ['确认修改', tr('确认修改')];
    if (!words.some((w) => n.text.includes(w))) continue;
    const seq = Number(n.seq) || 0;
    if (seq > CHAT.applySeq) { CHAT.applySeq = seq; return true; }
  }
  return false;
}
/** ③ 编辑会话文档正文现读（宿主直接给正文优先；否则对象面/设计仓现读）。 */
export async function loadEditDoc(el, ctx, target) {
  const box = el && el.querySelector ? el.querySelector('[data-cc-docbody-box]') : null;
  if (!box || !target) return;
  const name = el.querySelector('[data-cc-docbody-name]');
  if (name) name.textContent = target.label;
  if (target.content) { box.innerHTML = editDocBodyHtml(target.content, target); return; }
  const api = (ctx && ctx.api) || null;
  if (!api) { box.innerHTML = editDocBodyHtml('', target); return; }
  const stamp = typeof location !== 'undefined' ? location.hash : '';
  try {
    const r = target.repo ? await api.designDoc(target.repo, target.path)
      : await api.object(target.kind, target.scope, target.name);
    if ((typeof location !== 'undefined' ? location.hash : '') !== stamp) return;
    const ok = r && (r.ok || r.status === 200);
    box.innerHTML = editDocBodyHtml(ok && r.data && r.data.content != null ? String(r.data.content) : '', target);
  } catch {
    box.innerHTML = editDocBodyHtml('', target);
  }
}
/* ---------- ④ 确认视图数据面 ---------- */

export function setChatView(el, view) {
  CHAT.view = view === 'apply' ? 'apply' : 'chat';
  const main = el && el.querySelector ? el.querySelector('[data-cc-main]') : null;
  const slot = el && el.querySelector ? el.querySelector('[data-cc-apply-slot]') : null;
  if (main) main.classList.toggle('w4chat-view-apply', CHAT.view === 'apply');
  if (slot) slot.hidden = CHAT.view !== 'apply';
}

export async function fileDiffOf(api, f) {
  const out = { old: '', next: '', lines: [], schemeLines: [], head: null, error: '' };
  if (!api || typeof api.designDoc !== 'function' || typeof api.draft !== 'function') {
    out.error = tr('文档暂不可读，无法显示差异。');
    return out;
  }
  try {
    const [head, draft] = await Promise.all([
      api.designDoc(f.repo, f.path),
      api.draft('DesignDoc', f.path, f.repo),
    ]);
    if (!head || (!head.ok && head.status !== 200)) {
      out.error = tr('HEAD 正文暂不可读（') + String((head && (head.error || head.status)) || tr('网络')) + tr('）。');
      return out;
    }
    if (!draft || (!draft.ok && draft.status !== 200)) {
      out.error = tr('草稿面暂不可读（') + String((draft && (draft.error || draft.status)) || tr('网络')) + tr('）。');
      return out;
    }
    out.updatedAt = draft.data?.updatedAt;
    out.head = head.data || null;
    out.old = head.data && head.data.content != null ? String(head.data.content) : '';
    out.next = draft.data && draft.data.content != null ? String(draft.data.content) : '';
    if (!out.next) out.error = tr('草稿内容为空，请重新读取');
    out.lines = diffLines(out.old, out.next);
    out.schemeLines = f.scheme ? diffLines(out.old, out.next) : [];
    return out;
  } catch (e) {
    out.error = tr('差异现读失败（') + String((e && e.message) || e) + tr('）');
    return out;
  }
}

export function paintApply(el) {
  const slot = el && el.querySelector ? el.querySelector('[data-cc-apply-slot]') : null;
  const a = CHAT.apply;
  if (!slot || !a) return;
  const diffs = {};
  Object.keys(a.diffs || {}).forEach((k) => {
    const d = a.diffs[k];
    const next = { ...d };
    if (d.schemeLines) {
      next.schemeLines = diffLines(d.old, applySchemeValues(d.next, (a.edits || {})[k] || {}));
    }
    diffs[k] = next;
  });
  const pos = slot.querySelector?.('[data-cc-apply-main]')?.scrollTop;
  const focused = slot.ownerDocument?.activeElement;
  const focusKey = slot.contains?.(focused) && focused?.dataset?.ccApplyFile;
  slot.innerHTML = applyViewHtml(a.model, diffs, a.activeKey, !!a.busy);
  if (pos && slot.querySelector('[data-cc-apply-main]')) slot.querySelector('[data-cc-apply-main]').scrollTop = pos;
  if (focusKey) Array.from(slot.querySelectorAll('[data-cc-apply-file]')).find(b => b.dataset.ccApplyFile === focusKey)?.focus({ preventScroll: true });
}

export async function readApplyFiles(el, ctx, a, files) {
  for (const f of files) delete a.diffs[f.key];
  paintApply(el);
  await Promise.all(files.map(async f => {
    const diff = await fileDiffOf(ctx?.api, f);
    if (CHAT.apply !== a || el !== CHAT.el || ctx?.signal?.aborted) return;
    a.diffs[f.key] = diff;
    paintApply(el);
  }));
}

let reviewRequest = 0;
export async function openApplyView(el, ctx, payload) {
  if (CHAT.apply?.busy) return;
  const token = ++reviewRequest;
  CHAT.apply = null;
  setChatView(el, 'apply');
  const slot = el && el.querySelector ? el.querySelector('[data-cc-apply-slot]') : null;
  if (!slot) return;
  enter(slot);
  slot.innerHTML = '<div role="status" class="small faint cc-working">' + esc(tr('修改清单现读中…')) + '</div>';
  const api = (ctx && ctx.api) || null;
  const session = CHAT.sessionId;
  let data = payload || null;
  if (!data && api && session) {
    try {
      const r = await api.request('v1/sessions/' + encodeURIComponent(CHAT.sessionId) + '/doc-edits');
      if (r && r.ok) data = r.data;
    } catch { /* 读失败=面缺席形态 */ }
  }
  if (token !== reviewRequest || ctx?.signal?.aborted || CHAT.sessionId !== session || el.querySelector('[data-cc-apply-slot]') !== slot) return;
  if (!data) {
    slot.innerHTML = '<div role="alert">' + esc(tr('草稿暂不可读')) + '</div>' +
      '<button type="button" class="btn btn-secondary sm" data-cc-apply-reload>' + esc(tr('重试')) + '</button> ' +
      '<button type="button" class="btn btn-secondary sm" data-cc-apply-back>' + esc(tr('返回')) + '</button>';
    return;
  }
  const model = applyModelOf(data, session);
  const wanted = model.files.filter(f => f.draftPresent);
  const review = { model, diffs: {}, activeKey: (wanted[0] || model.files[0])?.key || '', edits: {} };
  CHAT.apply = review;
  await readApplyFiles(el, ctx, review, wanted);
}

export async function confirmApply(el, ctx, refresh) {
  const a = CHAT.apply;
  if (!a || !ctx.api?.request || a.busy) return;
  const progress = applyProgress(a);
  if (!progress.ready) return;
  const sessionId = CHAT.sessionId;
  const current = () => !ctx.signal?.aborted && CHAT.apply === a && CHAT.sessionId === sessionId;
  // Lock before policy lookup or the asynchronous confirmation dialog.
  a.busy = true;
  const batch = progress.pending.map(f => {
    const d = a.diffs[f.key];
    return { f, d, change: { path: f.repo + '/' + f.path, old: d.old,
      next: applySchemeValues(d.next, a.edits?.[f.key] || {}) } };
  });
  paintApply(el);
  try {
    const confirmation = await approveDesign(ctx, batch.map(x => x.change), CHAT.state?.policy);
    if (!confirmation || !current()) return;
    for (const { f, d, change } of batch) {
      if (!current()) return;
      d.saving = true;
      d.failure = '';
      paintApply(el);
      try {
        const r = await ctx.api.request('v1/design-docs/apply', {
          method: 'POST',
          body: {
            repo: f.repo, path: f.path, sessionId, ...confirmation, expectedDraftAt: d.updatedAt,
            baseSha: String(d.head?.sha ?? ''), content: change.next,
            fieldManager: 'console:chat', reasonRef: 'chat:' + sessionId,
          },
        });
        if (r?.ok) d.saved = true;
        else if (r?.status === 409) {
          d.error = tr('版本冲突，请重新读取并核对差异后确认');
          d.failure = d.error;
        } else d.failure = String(r?.error || r?.status || tr('网络'));
      } catch (e) {
        d.failure = String(e?.message || tr('网络'));
      } finally {
        d.saving = false;
      }
    }
    if (!current()) return;
    const failed = applyProgress(a).failed;
    if (failed) {
      a.activeKey = failed.key;
      toast(esc(tr('部分文件保存失败：') + failed.path), 'error');
      return;
    }
    toast(esc(tr('已确认 ') + progress.total + tr(' 份文件修改')), 'accent');
  } catch (e) {
    if (current()) toast(esc(e?.message || tr('无法确认修改')), 'error');
    return;
  } finally {
    a.busy = false;
    if (current()) paintApply(el);
  }
  const review = el.querySelector('[data-cc-review-drafts]');
  if (review) review.hidden = true;
  CHAT.apply = null;
  setChatView(el, 'chat');
  refresh?.();
  if (CHAT.editTarget) void loadEditDoc(el, ctx, CHAT.editTarget);
}

export function openSchemeModal(el) {
  const a = CHAT.apply;
  if (!a) return;
  const f = a.model.files.find((x) => x.key === a.activeKey) || a.model.files[0];
  const d = f && a.diffs[f.key];
  if (!f || !d || d.error || d.saved || a.busy) return;
  const edits = a.edits[f.key] || (a.edits[f.key] = {});
  const fields = schemeFieldsOf(d.next).map((x) => ({ ...x, value: edits[x.key] != null ? edits[x.key] : x.value }));
  const node = document.createElement('div');
  node.className = 'chat-scheme-form';
  node.innerHTML = (fields.length ? fields.map((x) =>
    '<label class="chat-scheme-field"><span>' + esc(x.key) + '</span>' +
    '<input class="inp" data-cc-scheme-field="' + esc(x.key) + '" value="' + esc(x.value) + '"></label>').join('')
    : '<div class="small faint">' + esc(tr('正文没有可手调的标量字段。')) + '</div>') +
    '<div class="chat-scheme-acts"><button type="button" class="btn btn-primary sm" data-cc-scheme-save>' +
    esc(tr('保存并重算差异')) + '</button></div>';
  const holder = document.createElement('div');
  htmlModal({ title: tr('手调 scheme 值'), wide: true, node, holder });
  const save = node.querySelector('[data-cc-scheme-save]');
  if (save) save.addEventListener('click', () => {
    node.querySelectorAll('[data-cc-scheme-field]').forEach((inp) => {
      edits[inp.getAttribute('data-cc-scheme-field') || ''] = inp.value;
    });
    paintApply(el);
    const modal = node.closest('.chat-modal');
    const x = modal && modal.querySelector('[data-cc-modal-x]');
    if (x) x.click();
  });
}

export async function applyCommand(el, state, ta, note) {
  const id = state.sessionId;
  if (!id || !state.ctx?.api?.request) return false;
  state.sending = true;
  try {
    const r = await state.ctx.api.request('v1/sessions/' + encodeURIComponent(id) + '/doc-edits');
    if (id !== state.sessionId || el !== state.el) return true;
    if (!r.ok) {
      if (note) note.textContent = tr('草稿暂不可读');
      return true;
    }
    if (!applyModelOf(r.data, id).files.some((file) => file.draftPresent)) return false;
    await openApplyView(el, state.ctx, r.data);
    if (id === state.sessionId && el === state.el && state.apply && applyProgress(state.apply).ready) {
      if (ta) ta.value = '';
      el.querySelector('[data-cc-apply-ok]')?.click();
    }
    return true;
  } catch {
    if (note) note.textContent = tr('草稿暂不可读');
    return true;
  } finally {
    state.sending = false;
  }
}
