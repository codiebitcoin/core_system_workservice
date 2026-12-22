import { esc } from '../core/format.js';

// attrs is for static screen hooks only. All data, including option values, is escaped here.
export function filterBar({ attrs = '', className = '', submit = '', form = !!submit, actions = '' }, ...fields) {
  const tag = form ? 'form' : 'div';
  const button = submit ? '<button type="submit" class="btn btn-secondary">' + esc(submit) + '</button>' : '';
  return '<' + tag + ' class="' + esc(className || 'list-filters') + '" ' + attrs + ' data-list-filters>' +
    fields.join('') + button + actions + '</' + tag + '>';
}

// Options are strings or [value, label] pairs. Keep a deep-linked choice visible when its count drops to zero.
export function filterSelect({ name, label, value = '', options = [], all, attrs = '', className = '', labelClass = '' }) {
  const pairs = options.map(item => Array.isArray(item) ? item : [item, item]);
  if (all != null) pairs.unshift(['', all]);
  if (value && !pairs.some(([key]) => key === value)) pairs.push([value, value]);
  const choices = pairs.map(([key, text]) => '<option value="' + esc(key) + '"' +
    (key === value ? ' selected' : '') + '>' + esc(text) + '</option>').join('');
  return '<label class="list-filter-select"><span class="' + esc(labelClass || 'list-filter-label') + '">' + esc(label) +
    '</span><select class="inp' + (className ? ' ' + esc(className) : '') + '" ' + attrs +
    (name ? ' name="' + esc(name) + '"' : '') + ' aria-label="' + esc(label) + '">' + choices + '</select></label>';
}

export function filterSearch({ label, placeholder = label, value = '', name = 'q', attrs = '', className = '' }) {
  return '<label class="list-filter-search"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" ' +
    'stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="10" cy="10" r="7"/>' +
    '<path d="m15 15 6 6"/></svg><input type="search" class="inp' + (className ? ' ' + esc(className) : '') +
    '" ' + attrs + ' value="' + esc(value) + '" name="' + esc(name) + '" placeholder="' + esc(placeholder) +
    '" aria-label="' + esc(label) + '"></label>';
}

// The same choices become a native select on narrow screens.
export function filterRail({ name, label, all, total, options, value, route }) {
  const entries = all == null ? options : [['', all, total], ...options];
  const links = entries.map(([key, text, count]) =>
    '<a href="#/' + esc(route(key)) + '"' + (key === value ? ' aria-current="page"' : '') +
    ' title="' + esc(text) + '"><span>' + esc(text) + '</span><small>' + esc(count) + '</small></a>').join('');
  return '<aside class="list-filter-rail workspace-surface"><h2>' + esc(label) + '</h2>' +
    '<nav aria-label="' + esc(label) + '">' + links + '</nav>' +
    filterSelect({ name, label, value, options: entries.map(([key, text, n]) => [key, text + ' (' + n + ')']) }) + '</aside>';
}

// Apply all fields together, including a pending search when a select changes.
export function bindListFilters(container, onChange) {
  const form = container.querySelector('form[data-list-filters]');
  if (!form) return;
  const read = () => Object.fromEntries([...new FormData(form)].map(([key, value]) => [key, value.trim()]));
  form.addEventListener('submit', event => { event.preventDefault(); onChange(read()); });
  container.querySelectorAll('[data-list-filters] select, .list-filter-rail select').forEach(select => {
    select.addEventListener('change', () => onChange({ ...read(), [select.name]: select.value }));
  });
}
