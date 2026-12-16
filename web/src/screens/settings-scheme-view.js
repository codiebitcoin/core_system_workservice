import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { dumpYaml } from '../render/md.js';
import { htmlModal } from './modal.js';

export const CORE_SCHEME_REF = 'Scheme/builtin/default';

export function schemeButton(label = '查看 Scheme') {
  return '<button class="btn btn-secondary sm" type="button" data-settings-scheme>' + esc(tr(label)) + '</button>';
}

export function schemePreviewButton() {
  return '<button class="btn btn-secondary sm" type="button" data-settings-preview disabled>' + esc(tr('预览变更')) + '</button>';
}

export function settingsNotes(rows) {
  return '<details class="settings-notes"><summary>' + esc(tr('配置说明')) + '</summary><dl>' +
    rows.map(([title, text]) => '<div><dt>' + esc(tr(title)) + '</dt><dd>' + esc(tr(text)) + '</dd></div>').join('') + '</dl></details>';
}

export function schemeValue(value) {
  if (value === undefined || value === null) return tr('未设置');
  if (value === true) return tr('开启');
  if (value === false) return tr('关闭');
  if (value === '') return tr('空字符串');
  if (Array.isArray(value)) return value.length ? value.join('、') : tr('空列表');
  return String(value);
}

// 字段按路径首段（group）分层：一层组 summary，二层字段值。空组不渲染。
function groupFields(rows) {
  const groups = new Map();
  for (const row of rows) {
    const head = String(row.path || '').split('.')[0] || tr('其他');
    if (!groups.has(head)) groups.set(head, []);
    groups.get(head).push(row);
  }
  return groups;
}

export function schemeDetailsHtml({ ref, description, fields, document, route, routeLabel = '打开完整对象', compare = false }) {
  const rows = compare ? fields.filter(({ value, next }) => JSON.stringify(value) !== JSON.stringify(next)) : fields;
  const valueHtml = (caption, value, cls = '') => '<dd' + (cls ? ' class="' + cls + '"' : '') +
    '><span class="settings-value-caption">' + esc(tr(caption)) + '</span>' + esc(schemeValue(value)) + '</dd>';
  const rowHtml = ({ path, label, value, next, help, hotReload }) => '<div><dt>' + esc(tr(label)) +
    '<code>' + esc(path) + '</code></dt>' + valueHtml('当前值', value) +
    (compare ? valueHtml('修改值', next, 'settings-value-next') : '') +
    (help || hotReload != null ? '<dd class="settings-scheme-help">' + esc(tr(help || '')) +
      (hotReload == null ? '' : ' <span class="chip tiny ' + (hotReload ? 'ok' : 'warn') + '">' +
        esc(tr(hotReload ? '保存后自动生效' : '重启后生效')) + '</span>') + '</dd>' : '') + '</div>';
  // 文字版 scheme 默认置顶展开：先给人读全文，再按需钻取分组字段（低密度卡片改为分层 expand）。
  const textTop = document
    ? '<details class="settings-scheme-text" open><summary>' + esc(tr(compare ? '修改后 Scheme 全文' : 'Scheme 文字版')) + '</summary>' +
      '<pre class="md-pre"><code>' + esc(dumpYaml(document)) + '</code></pre></details>'
    : '';
  const groups = groupFields(rows);
  const layers = Array.from(groups, ([name, items]) => '<details class="settings-scheme-group"><summary>' +
    esc(name) + ' <span class="faint">(' + items.length + ')</span></summary>' +
    '<dl class="settings-scheme-fields' + (compare ? ' settings-scheme-compare' : '') + '">' +
    items.map(rowHtml).join('') + '</dl></details>').join('');
  return '<div class="settings-scheme-details"><p class="settings-scheme-ref"><code>' + esc(ref) + '</code></p>' +
    (description ? '<p>' + esc(description) + '</p>' : '') +
    textTop +
    (layers ? '<div class="settings-scheme-layers">' + layers + '</div>'
      : '<p class="small faint">' + esc(tr(compare ? '当前没有待保存的变更。' : '本组暂无可展示的字段。')) + '</p>') +
    (route ? '<a class="btn btn-secondary sm" data-settings-object-link href="#/' + esc(route) + '">' +
      esc(tr(routeLabel)) + '</a>' : '') + '</div>';
}

export function showSettingsScheme(options) {
  const node = document.createElement('div');
  node.innerHTML = schemeDetailsHtml(options);
  node.querySelector('[data-settings-object-link]')?.addEventListener('click', () => {
    node.closest('[data-cc-modal]')?.querySelector('[data-cc-modal-x]')?.click();
  });
  return htmlModal({ title: tr(options.title || (options.compare ? '预览变更' : '配置 Scheme')), node, wide: true });
}
