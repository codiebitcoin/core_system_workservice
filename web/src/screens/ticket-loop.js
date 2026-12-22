import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';

// A deployment may publish a link or an HTTPS template with a {ticket}
// placeholder in the path, query or hash. Never derive the host from user input.
export function dispatchUrl(template, ticket = '') {
  if (typeof template !== 'string' || !/^https:\/\/[^/?#{}\s]+(?:[/?#]|$)/i.test(template)) return '';
  if (ticket && (!template.includes('{ticket}') || !/^[a-z0-9][a-z0-9._-]{0,127}$/i.test(ticket))) return '';
  try {
    const url = new URL(template.replaceAll('{ticket}', encodeURIComponent(ticket)));
    return url.protocol === 'https:' && !url.username && !url.password ? url.href : '';
  } catch { return ''; }
}

export function render(el) {
  const base = typeof __FIO_TICKET_LOOP__ === 'undefined' ? '' : __FIO_TICKET_LOOP__;
  const url = dispatchUrl(base);
  if (!url) {
    el.textContent = tr('工单系统未配置');
    return;
  }
  const input = base.includes('{ticket}');
  const action = input ? '<form class="list-filters"><label>' + esc(tr('工单号')) +
    ' <input class="inp" required maxlength="128"></label><button class="btn btn-primary" type="submit">' +
    esc(tr('打开工单')) + '</button></form>' :
    '<a class="btn btn-primary" target="_blank" rel="noopener noreferrer" href="' + esc(url) + '">' +
    esc(tr('打开工单系统')) + '</a>';
  el.innerHTML = '<div class="view-inner workspace-page"><h1>' + esc(tr('工单系统')) + '</h1>' + action + '</div>';
  const form = el.querySelector('form');
  if (!form) return;
  const field = form.querySelector('input');
  field.addEventListener('input', () => field.setCustomValidity(''));
  form.addEventListener('submit', event => {
    event.preventDefault();
    const value = field.value.trim();
    const target = value && dispatchUrl(base, value);
    if (!target) {
      field.setCustomValidity(tr('工单号无效'));
      field.reportValidity();
      return;
    }
    window.open(target, '_blank', 'noopener,noreferrer');
  });
}
