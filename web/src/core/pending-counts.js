/* pending-counts.js —— 待处理计数单一事实源（T-UI-01，2026-12-04；#543 消费面收口，2026-12-20）。
 *
 * 同一个「待处理」此前在 5 处有 5 个数（首页胶囊 / 总览 KPI / 审批页侧栏徽标 /
 * corectl inbox / 审批页计数）——各页自算口径（草稿数+事件数+挂起 run 各拼各的）。
 * 修法：唯一口径 = GET /v1/inbox 的 approvals.items.length/pending（服务端已做终态
 * 死账出队与 reports 拆桶，是最接近「人现在要批几件」的投影；notification.md §6 规则 7——
 * approvals.count=判定账全集、classes.NeedsHuman/reports=观测报告，不进待办）。
 *
 * 模块内 30s 缓存共享：首页/总览/侧栏徽标读同一份响应，不每页各自拉数；
 * 拉取失败/读面缺席 = 回退 0 或调用方自己的 store 口径。
 *
 * #543 代次闸：缓存账带 asOf（收件时间）。两类回写——snapshot 回写（rememberPendingInbox）
 * 与 HTTP 响应（fetchPendingInbox 内部）——只接受「不早于当前缓存账」的载荷；判定动作后的
 * 强刷（invalidate→fetch force）先取服务端新账。旧 snapshot/晚到请求不得复活旧数
 * （core_design concepts/notification.md §6 规则 7 第三判定句）。 */

const TTL_MS = 30000;

let cache = { inbox: null, at: 0 };
let inflight = null;

/** 载荷时间戳（#543 代次闸时钟）：inbox.asOf 优先（服务端显式账时），缺席回退本地收件
 * 时刻 nowMs。两者都缺席 = 0（绝不判旧——无时间证据的载荷按「新」放行，保守不吞）。 */
export function inboxAsOfOf(inbox, nowMs = 0) {
  if (!inbox || typeof inbox !== 'object') return 0;
  const t = Date.parse(inbox.asOf);
  return Number.isFinite(t) ? t : (Number(nowMs) || 0);
}

/** #543 recency 判别（纯函数）：candidate 是否不早于 cache.inbox 的账时。
 * asOf 可比时用 asOf（服务端同一时钟，跨钟漂移免疫）；候选无 asOf 时回退本地收件
 * 时刻——同刻并列（>=）放行，早于=旧（拒绝）。无当前缓存=放行（首帧必进）。 */
export function inboxNotOlderThan(candidate, current) {
  if (!candidate || typeof candidate !== 'object') return false;
  if (!current || typeof current !== 'object') return true;
  const ct = inboxAsOfOf(current, current.__at);
  const pt = inboxAsOfOf(candidate, candidate.__at);
  if (ct > 0 && pt > 0) return pt >= ct;
  if (ct === 0 && pt === 0) return true; // 双方都无时间证据——不吞（保守放行）
  return pt >= ct;
}

/** 待审数（纯函数）：唯一权威=服务端投影行数 approvals.items.length；
 * items 缺席回退 approvals.pending（同一次投影的计数面）；两者都缺席=0（不编造）。
 * #543 明示：approvals.count=判定账全集、classes.NeedsHuman/reports=观测报告——不进待办。 */
export function pendingCountOf(inbox) {
  if (!inbox || typeof inbox !== 'object') return 0;
  const ap = inbox.approvals;
  if (Array.isArray(ap?.items)) return ap.items.length;
  if (ap && typeof ap === 'object' && Number.isFinite(Number(ap.pending))) {
    return Math.max(0, Number(ap.pending));
  }
  return 0;
}

/** 收件箱总数（纯函数）：inbox.count（reports/NeedsHuman 已由服务端剥离，不计入）。 */
export function inboxTotalOf(inbox) {
  if (!inbox || typeof inbox !== 'object') return 0;
  const n = Number(inbox.count);
  return Number.isFinite(n) && n > 0 ? n : 0;
}

/** 一次拉取的两个数（首页胶囊/总览 KPI/徽标共用）。 */
export function pendingCountsOf(inbox) {
  return { pending: pendingCountOf(inbox), total: inboxTotalOf(inbox) };
}

/** 最近一次成功拉取的 inbox（缺席=null——调用方回退自身口径）。 */
export function cachedPendingInbox() { return cache.inbox; }

export function invalidatePendingCounts() { cache = { inbox: null, at: 0 }; inflight = null; }

// A page snapshot includes the same inbox as GET /v1/inbox. Older requests
// must not restore a badge after a decision or a fresh snapshot (#543: the
// gate is real now — an asOf older than the cached ledger is dropped).
export function rememberPendingInbox(inbox) {
  if (!inbox || typeof inbox !== 'object') return;
  if (!inboxNotOlderThan(inbox, cache.inbox)) return; // #543 代次闸：晚到旧账不覆盖
  cache = { inbox, at: Date.now() };
  inflight = null;
}

/** 拉取 GET /v1/inbox（30s 缓存；并发去重——同窗多次调用共用同一在途请求）。
 * force=true 跳过缓存（审批动作后立刷）。失败返回 null（缓存保留旧值不吞）。 */
export async function fetchPendingInbox(api, opts = {}) {
  const force = !!(opts && opts.force);
  if (!force && cache.inbox && Date.now() - cache.at < TTL_MS) return cache.inbox;
  if (!force && inflight) return inflight;
  if (!api || typeof api.inbox !== 'function') return cache.inbox;
  const request = (async () => {
    try {
      const r = await api.inbox();
      const data = r && r.ok ? r.data : null;
      // #543：响应入账走 rememberPendingInbox 同一 recency 闸——晚到旧响应不再
      // 无条件覆盖缓存（判定后强刷 vs 旧 snapshot 并发时，旧值不得复活）。
      if (inflight === request) rememberPendingInbox(data);
    } catch { /* 读面失败=保留旧缓存 */ }
    return cache.inbox;
  })();
  inflight = request;
  try { return await request; }
  finally { if (inflight === request) inflight = null; }
}

/** 火后不理刷新（侧栏徽标/快照钩子用；尊重 30s 缓存——不每帧打接口）；解析为 inbox 或 null。 */
export function refreshPendingInbox(api) {
  return Promise.resolve(fetchPendingInbox(api)).catch(() => null);
}

// An inbox notification can outlive the run or draft. Its detail page is read-only
// unless the existing approval model can independently resolve an actionable item.
export function inboxDetailRoute(item) {
  const route = String(item?.link || '').replace(/^#!?\/?/, '');
  if (item?.eventId && (!route || /^(approvals|inbox)$/.test(route))) {
    return 'approval/' + encodeURIComponent(item.eventId);
  }
  return route;
}
