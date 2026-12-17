/* run-title.js —— run 任务名展示单点（issue #339）。
 * 取名回退链：run.title（创建时落盘/人工重命名）→ workflow@target（involved/target 兜底）
 * ——裸 run id/技术词形不作主标题（追加 UE 规则 1：不展示无意义的东西）。
 * 右键「重命名」（追加 UE 规则 2）：带 data-run-title/data-run 属性的元素右键弹出重命名
 * 弹窗，改名经 POST /v1/workflows/runs/{run}/title 落盘（titleSource=manual——自动补名
 * 永不覆盖人工词），成功后快照重基全链路生效。 */

import { esc, trunc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { toast } from './modal.js';
import { promptModal } from '../library/dialog.js';

/** run 展示主标题：title 优先；缺席=workflow@target（target 缺席退 involved 再退 run 号）。 */
export function runDisplayTitle(r) {
  if (!r) return '';
  const t = String(r.title || '').trim();
  if (t) return t;
  const wf = String(r.workflow || r.wf || '');
  const at = String(r.target || r.involved || '').trim();
  return at ? (wf + '@' + at) : (wf ? wf + '@#' + String(r.run != null ? r.run : '') : '');
}

/** run 次要小字：workflow #run 号（主标题背后的技术锚——降一级展示不删）。 */
export function runTitleSecondary(r) {
  if (!r) return '';
  const wf = String(r.workflow || r.wf || '');
  const no = String(r.run != null ? r.run : '');
  return (wf ? wf : '') + (no ? (wf ? ' #' : '#') + no : '');
}

/** 人工重命名徽标（titleSource=manual——前端「已手动重命名」注记，避免被误认自动词）。 */
export function runManualBadge(r) {
  return r && String(r.titleSource || '') === 'manual'
    ? ' <span class="chip mute tiny">' + esc(tr('已手动重命名')) + '</span>' : '';
}

/** 主标题 + 次要小字 HTML（列表行/主标题共用词形；带右键重命名锚属性）。 */
export function runTitleHtml(r, maxMain = 28) {
  const main = runDisplayTitle(r);
  if (!main) return '';
  return '<b data-run-title="1" data-run="' + esc(String(r.run != null ? r.run : '')) + '" title="' +
    esc(tr('右键可重命名')) + '">' + esc(trunc(main, maxMain)) + '</b>' + runManualBadge(r) +
    ' <span class="small faint mono">' + esc(trunc(runTitleSecondary(r), 34)) + '</span>';
}

let renameBound = false;

/** 全局右键重命名（一次绑定——router 挂载后调用；事件委托免逐屏绑）。 */
export function bindRunTitleRename(ctx) {
  if (renameBound || typeof document === 'undefined') return;
  renameBound = true;
  document.addEventListener('contextmenu', async (ev) => {
    const el = ev.target && ev.target.closest ? ev.target.closest('[data-run-title]') : null;
    if (!el) return;
    const run = Number(el.getAttribute('data-run'));
    if (!(run > 0)) return;
    ev.preventDefault();
    const current = el.textContent.trim();

    // 2026-12-17 用户令：改名走标准 promptModal 组件（.inp + 标准页脚双钮 + Enter 提交）——
    // 不再手搓 input+btn-chip+inline style（不在样式体系里，脏且不一致）。
    const title = await promptModal({
      title: tr('重命名任务'),
      label: tr('任务名称'),
      value: current,
      confirmText: tr('重命名'),
      maxlength: 80,
      note: tr('run #' + run + '：改名后，运行列表、详情、审批等处都会显示新名字；系统自动起的名不会再覆盖它。'),
    });
    if (title == null || !title) return; // 取消/空值=不动
    const r = await ctx.api.workflowRunRename(run, title);
    if (r && r.ok) {
      toast(tr('已重命名：') + title, 'accent');
      // 快照重基（改名随引擎写穿透——patch 推送之前先手动重读一遍）。
      const snap = await ctx.api.snapshot();
      if (snap && snap.ok && ctx.store && typeof ctx.store.init === 'function') ctx.store.init(snap.data);
      if (ctx.router && typeof ctx.router.repaint === 'function') ctx.router.repaint();
    } else {
      toast((r && r.error) || tr('重命名失败'));
    }
  });
}
