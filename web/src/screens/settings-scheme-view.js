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

export function schemeDetailsHtml({ ref, description, fields, document, route, routeLabel = '打开完整对象', compare = false }) {
  const rows = compare ? fields.filter(({ value, next }) => JSON.stringify(value) !== JSON.stringify(next)) : fields;
  const valueHtml = (caption, value, cls = '') => '<dd' + (cls ? ' class="' + cls + '"' : '') +
    '><span class="settings-value-caption">' + esc(tr(caption)) + '</span>' + esc(schemeValue(value)) + '</dd>';
  const entries = rows.map(({ path, label, value, next, help, hotReload }) => '<div><dt>' + esc(tr(label)) +
    '<code>' + esc(path) + '</code></dt>' + valueHtml('当前值', value) +
    (compare ? valueHtml('修改值', next, 'settings-value-next') : '') +
    (help || hotReload != null ? '<dd class="settings-scheme-help">' + esc(tr(help || '')) +
      (hotReload == null ? '' : ' <span class="chip tiny ' + (hotReload ? 'ok' : 'warn') + '">' +
        esc(tr(hotReload ? '保存后自动生效' : '重启后生效')) + '</span>') + '</dd>' : '') + '</div>').join('');
  return '<div class="settings-scheme-details"><p class="settings-scheme-ref"><code>' + esc(ref) + '</code></p>' +
    (description ? '<p>' + esc(description) + '</p>' : '') +
    (entries ? '<dl class="settings-scheme-fields' + (compare ? ' settings-scheme-compare' : '') + '">' + entries + '</dl>'
      : '<p class="small faint">' + esc(tr(compare ? '当前没有待保存的变更。' : '本组暂无可展示的字段。')) + '</p>') +
    (document && entries ? '<details><summary>' + esc(tr(compare ? '查看修改后字段 YAML' : '查看本页字段 YAML')) + '</summary><pre><code>' +
      esc(dumpYaml(document)) + '</code></pre></details>' : '') +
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
