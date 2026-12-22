import { createDialog, showDialog } from '../library/dialog.js';
import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { diffStats, renderDiff } from '../render/diff.js';

// Keep the actions outside the scrollable region. Review every changed line,
// including long Markdown paragraphs that the compact diff normally truncates.
export async function reviewDocument({ path, lines, hunks, signal }) {
  if (signal?.aborted) return false;
  const { add, del } = diffStats(lines);
  const dialog = createDialog({
    title: tr('修改预览（') + hunks + tr(' 处变更）'),
    wide: true,
    headerActions: '<span class="dc-stats"><span>+' + add + '</span><span>−' + del + '</span></span>',
    body: '<div class="dc-review-path">' + esc(path) + '</div>' +
      (hunks ? renderDiff(lines, Infinity, Infinity) : esc(tr('差异为空——无变更可应用'))),
    footer: '<button type="button" class="btn btn-secondary" data-dc-dismiss>' + esc(tr('取消')) + '</button>' +
      '<button type="button" class="btn btn-primary" data-dc-apply' + (hunks ? '' : ' disabled') + '>' +
      esc(tr('批准（Apply）')) + '</button>',
  });
  dialog.classList.add('dc-review');
  let approved = false;
  let finish;
  const result = new Promise(resolve => { finish = resolve; });
  const close = await showDialog(dialog, {
    initialFocus: '[data-dc-dismiss]',
    onClose: () => {
      signal?.removeEventListener('abort', close);
      finish(approved && !signal?.aborted);
    },
  });
  if (!close) return false;
  signal?.addEventListener('abort', close, { once: true });
  dialog.querySelector('[data-dc-dismiss]').addEventListener('click', close);
  dialog.querySelector('[data-dc-apply]').addEventListener('click', () => {
    approved = hunks > 0;
    close();
  });
  if (signal?.aborted) close();
  return result;
}
