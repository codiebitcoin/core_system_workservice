import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { listPagerHtml, listQuery, listRoute, listStateOf } from '../core/paged-list.js';
import { objRoute, screenHead } from '../render/chips.js';

const pages = {
  'chat-design': { kind: 'ChatMode', title: 'Chat 设计', usage: 'home', usageLabel: '打开对话' },
};

function link(route, label, primary = false) {
  return '<a class="btn ' + (primary ? 'btn-primary' : 'btn-chip') + ' sm" href="#/' + esc(route) + '">' + esc(tr(label)) + '</a>';
}

export async function render(el, ctx) {
  const route = ctx.route;
  const { kind, title, usage, usageLabel } = pages[route];
  const filters = { cursor: listStateOf().cursor };
  el.innerHTML = '<div class="view-inner workspace-page">' + screenHead(tr(title), '', link(usage, usageLabel)) +
    '<div class="workspace-stack" data-scheme-design-content role="status">' + esc(tr('读取中…')) + '</div></div>';
  const body = el.querySelector('[data-scheme-design-content]');
  const [facet, listing] = await Promise.allSettled([
    ctx.api.schemeDesignFacet(kind),
    ctx.api.request(listQuery('v1/objects/' + encodeURIComponent(kind), filters), { signal: ctx.signal }),
  ]);
  if (!body.isConnected || ctx.signal?.aborted) return;
  const design = facet.value?.data?.design?.designDoc;
  const docRoute = design?.repo && design?.path
    ? 'designdoc/' + [design.repo, design.path].map(encodeURIComponent).join('/') : '';
  const docs = docRoute ? '<div class="workspace-list-row"><div><b>' + esc(tr('设计文档')) + '</b>' +
    '<div class="small faint">' + esc(design.path) + '</div></div><div class="workspace-row-actions">' +
    link(docRoute, '查看文档') + (design.readOnly ? '' : link(docRoute + '/edit', '编辑文档', true)) + '</div></div>' :
    '<p class="workspace-document small faint">' + esc(tr('设计文档暂不可读')) + '</p>';
  const response = listing.value;
  const data = response?.data;
  const rows = (data?.items || data?.objects || []).map(({ scope, name }) => {
    const detail = objRoute(kind, scope, name);
    return '<li class="workspace-list-row"><div><b>' + esc(name) + '</b><div class="small faint">' + esc(scope) +
      '</div></div><div class="workspace-row-actions">' + link(listRoute(detail, { from: route }), '查看 Scheme') +
      link(listRoute(detail + '/edit', { from: route }), '编辑', true) + '</div></li>';
  }).join('');
  body.removeAttribute('role');
  body.innerHTML = '<section class="workspace-surface">' + docs + '</section>' +
    '<section class="workspace-surface"><div class="workspace-section-heading"><h2>Scheme</h2></div>' + (response?.ok
      ? rows ? '<ul class="workspace-list">' + rows + '</ul>' + listPagerHtml(route, filters, data) :
        '<p class="small faint">' + esc(tr('暂无 Scheme 对象')) + '</p>'
      : '<p class="small faint">' + esc(tr('Scheme 对象暂不可读')) + '</p>') + '</section>';
}
