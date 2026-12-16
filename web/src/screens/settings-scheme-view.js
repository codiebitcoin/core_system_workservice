import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { dumpYaml } from '../render/md.js';
import { htmlModal } from './modal.js';

export const CORE_SCHEME_REF = 'Scheme/builtin/default';

export function schemeButton(label = '查看 Scheme') {
  return '<button class="btn btn-secondary sm" type="button" data-settings-scheme>' + esc(tr(label)) + '</button>';
}

export function schemeValue(value) {
  if (value === undefined || value === null) return tr('未设置');
  if (value === true) return tr('开启');
  if (value === false) return tr('关闭');
  if (value === '') return tr('空字符串');
  if (Array.isArray(value)) return value.length ? value.join('、') : tr('空列表');
  return String(value);
}

export function schemeDetailsHtml({ ref, description, fields, document, route, routeLabel = '打开完整对象' }) {
  return '<div class="settings-scheme-details"><p class="settings-scheme-ref"><code>' + esc(ref) + '</code></p>' +
    (description ? '<p>' + esc(description) + '</p>' : '') +
    '<dl class="settings-scheme-fields">' + fields.map(({ path, label, value, help }) => '<div><dt>' + esc(tr(label)) +
      '<code>' + esc(path) + '</code></dt><dd>' + esc(schemeValue(value)) + '</dd>' +
      (help ? '<dd class="settings-scheme-help">' + esc(tr(help)) + '</dd>' : '') + '</div>').join('') + '</dl>' +
    (document ? '<details><summary>' + esc(tr('查看本页字段 YAML')) + '</summary><pre><code>' +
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
  return htmlModal({ title: tr(options.title || '配置 Scheme'), node, wide: true });
}
