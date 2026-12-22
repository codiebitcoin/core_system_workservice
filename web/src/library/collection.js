import { esc } from '../core/format.js';
import { icon } from './icons.js';

// Only body, actions and the two layout slots contain rendered HTML.
export function collectionLayout(content, aside) {
  return '<div class="collection-layout"><div class="collection-main">' + content + '</div>' + aside + '</div>';
}

export function collectionCard({ title, count, body, actions = '', symbol = '' }) {
  return '<section class="card collection-card"><header class="card-h">' + icon(symbol) +
    '<h2>' + esc(title) + '</h2>' + (count != null ? '<span class="badge collection-count">' + esc(count) + '</span>' : '') +
    (actions ? '<div class="h-right">' + actions + '</div>' : '') + '</header>' + body + '</section>';
}

export function collectionLink(route, label, symbol, primary = false) {
  return '<a class="btn ' + (primary ? 'btn-primary' : 'btn-secondary') + '" href="#/' + esc(route) + '">' +
    icon(symbol) + esc(label) + '</a>';
}
