import { esc } from '../core/format.js';

export function workspaceHeading(title, actions = '', meta = '') {
  return '<header class="run-detail-heading workspace-heading"><div><h1>' + esc(title) + '</h1>' +
    (meta ? '<div class="run-detail-meta">' + esc(meta) + '</div>' : '') + '</div>' +
    (actions ? '<div class="run-detail-actions">' + actions + '</div>' : '') + '</header>';
}
