import { esc } from '../core/format.js';
import { chipGo, screenHead } from '../render/chips.js';
import { t as tr } from '../core/i18n.js';

export async function renderArchivedWorkflow(el, ctx, ref) {
  const route = 'wf/' + encodeURIComponent(ref.name);
  el.innerHTML = '<div class="view-inner">' + screenHead(ref.name, tr('当前 Workflow 定义已移除')) +
    '<section class="card"><div class="card-h"><span class="h-title">' + esc(tr('历史版本')) +
    '</span><span class="h-right">' + chipGo(tr('查看历史运行'), route, 'acc') +
    '</span></div><div class="card-b" data-archived-workflow>' + esc(tr('读取归档中…')) + '</div></section></div>';
  const box = el.querySelector('[data-archived-workflow]');
  const captured = location.hash;
  const response = await ctx.api.docHistory(ref.kind, ref.scope, ref.name);
  if (!box.isConnected || location.hash !== captured) return;
  const history = response.data?.history || [];
  if (!history.length) {
    box.textContent = tr(response.ok || response.status === 404 ? '暂无可读的历史版本' : '历史版本暂不可用');
    return;
  }
  box.innerHTML = '<label>' + esc(tr('版本')) + ' <select aria-label="' + esc(tr('历史版本')) + '">' +
    history.map((row) => '<option value="' + esc(row.rev) + '">r' + esc(row.rev) + '</option>').join('') +
    '</select></label><pre class="mono md-raw-pre" data-archived-content></pre>';
  const select = box.querySelector('select');
  const content = box.querySelector('[data-archived-content]');
  const load = async () => {
    const rev = select.value;
    content.textContent = tr('读取归档中…');
    const result = await ctx.api.revContent(ref.kind, ref.scope, ref.name, rev);
    if (content.isConnected && location.hash === captured && select.value === rev) {
      content.textContent = result.ok ? result.data.content : tr('该版本正文暂不可读');
    }
  };
  select.addEventListener('change', load);
  await load();
}
