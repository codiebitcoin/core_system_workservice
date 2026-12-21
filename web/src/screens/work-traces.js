import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { listPagerHtml, listQuery, listRoute, listStateOf } from '../core/paged-list.js';
import { objRoute, screenHead } from '../render/chips.js';
import { confirmModal } from './modal.js';

const route = 'work-traces';

function rowHtml(row, index, from) {
  const open = row.draft
    ? '<button type="button" class="btn btn-chip sm" data-trace-draft="' + index + '">' + esc(tr('查看草稿')) + '</button>'
    : '<a class="btn btn-chip sm" href="#/' + esc(listRoute(objRoute(row.kind, row.scope, row.name), { from })) + '">' + esc(tr('查看')) + '</a>';
  const cleanable = row.draft ? !!row.updatedAt : row.resourceVersion > 0;
  return '<li class="workspace-list-row"><div><b>' + esc(row.name) + '</b><div class="small faint">' +
    esc([row.kind, row.scope, row.draft ? tr('草稿') : 'r' + row.resourceVersion].join(' · ')) +
    '</div></div><div class="workspace-row-actions">' + open +
    (cleanable ? '<button type="button" class="btn btn-ghost btn-danger sm" data-trace-clean="' + index + '">' + esc(tr('清理')) + '</button>' : '') +
    '</div></li>';
}

export async function render(el, ctx) {
  const { kind = '', cursor = '' } = listStateOf();
  const filters = { kind, cursor };
  const from = listRoute(route, filters);
  el.innerHTML = '<div class="view-inner workspace-page">' + screenHead(tr('工作留痕')) +
    '<div data-work-traces><p role="status">' + esc(tr('读取中…')) + '</p></div></div>';
  const host = el.querySelector('[data-work-traces]');
  const current = () => host.isConnected && !ctx.signal?.aborted;
  const path = listQuery('v1/object-refs', { ...filters, view: 'traces', fields: 'refs', category: 'design,runtime' });
  let generation = 0;

  async function load(message = '') {
    const request = ++generation;
    const [objects, drafts] = await Promise.allSettled([
      ctx.api.request(path, { signal: ctx.signal }),
      !cursor && (!kind || kind === 'DesignDoc') && ctx.api.drafts(),
    ]);
    if (!current() || request !== generation) return;
    const catalog = objects.value;
    const draftResponse = drafts.value;
    const data = catalog?.data || {};
    const rows = [...(data.items || []), ...(draftResponse?.data?.drafts || [])
      .filter((d) => d.kind === 'DesignDoc').map((d) => ({ ...d, draft: true }))];
    const incomplete = !catalog?.ok || (draftResponse !== false && !draftResponse?.ok);
    const types = [...new Set(['DesignDoc', ...Object.keys(data.kindCounts || {}), kind].filter(Boolean))].sort();
    host.innerHTML = '<label class="settings-field">' + esc(tr('类型')) + '<select class="inp" data-trace-kind>' +
      '<option value="">' + esc(tr('全部类型')) + '</option>' + types.map((type) => '<option value="' + esc(type) + '"' +
        (type === kind ? ' selected' : '') + '>' + esc(type) + '</option>').join('') + '</select></label>' +
      '<p class="small faint" data-trace-note role="status">' + esc(message) + '</p>' +
      '<section class="workspace-surface">' + (rows.length
        ? '<ul class="workspace-list">' + rows.map((row, index) => rowHtml(row, index, from)).join('') + '</ul>' + listPagerHtml(route, filters, data)
        : incomplete ? '' : '<p class="workspace-document small faint">' + esc(tr('暂无工作留痕')) + '</p>') +
      (incomplete ? '<p role="alert" class="small faint">' + esc(tr('部分工作留痕暂不可读')) +
        ' <button type="button" class="btn btn-secondary sm" data-trace-retry>' + esc(tr('重试')) + '</button></p>' : '') + '</section>';
    host.querySelector('[data-trace-retry]')?.addEventListener('click', (ev) => {
      ev.currentTarget.disabled = true;
      void load();
    });
    const picker = host.querySelector('[data-trace-kind]');
    picker.addEventListener('change', () => ctx.go(listRoute(route, { kind: picker.value })));
    for (const button of host.querySelectorAll('[data-trace-draft]')) {
      button.addEventListener('click', async () => {
        const { openDraftFullModal } = await import('./approvals.js');
        if (current()) void openDraftFullModal(ctx, rows[Number(button.dataset.traceDraft)]);
      });
    }
    for (const button of host.querySelectorAll('[data-trace-clean]')) {
      button.addEventListener('click', () => void clean(rows[Number(button.dataset.traceClean)], button));
    }
  }

  async function clean(row, button) {
    button.disabled = true;
    const ok = await confirmModal({ title: tr('清理工作留痕'), confirmText: tr('清理'), danger: true,
      body: esc(tr('将清理以下记录')) + '<p><code>' + esc([row.kind, row.scope, row.name].join('/')) + '</code></p>' });
    if (!current() || !ok) {
      button.disabled = false;
      if (current()) button.focus({ preventScroll: true });
      return;
    }
    let response;
    try {
      if (row.draft) {
        const target = [row.scope, ...row.name.split('/')].map(encodeURIComponent).join('/');
        const query = new URLSearchParams({ expectedUpdatedAt: row.updatedAt });
        response = await ctx.api.request('v1/design-docs/draft/' + target + '?' + query, { method: 'DELETE' });
      } else {
        response = await ctx.api.deleteObject(row.kind, row.scope, row.name, row.resourceVersion,
          { fieldManager: 'console:work-traces', reasonRef: 'work-traces:cleanup' });
      }
    } catch { /* Keep the selected row available for retry. */ }
    if (!current()) return;
    if (response?.ok) {
      await load(tr('已清理'));
    } else if (response?.status === 404) {
      await load(tr('记录已不存在或无法清理'));
    } else if (response?.status === 409) {
      await load(tr('记录已更新，请核对后重新清理'));
    } else {
      button.disabled = false;
      host.querySelector('[data-trace-note]').textContent = tr('清理失败') + (response?.status ? ' · HTTP ' + response.status : '');
    }
  }

  await load();
}
