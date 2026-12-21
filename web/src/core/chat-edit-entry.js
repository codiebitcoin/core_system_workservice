import { listRoute } from './paged-list.js';

export function chatEditRoute({kind, scope, name}) {
  return listRoute('chat_edit', { kind, scope: scope || 'global', name });
}

export function wireChatEditEntry(root) {
  if (!root || root.__ccChatEditWired) return;
  root.__ccChatEditWired = true;
  root.addEventListener('click', (ev) => {
    const b = ev.target && ev.target.closest ? ev.target.closest('[data-obj-chat-edit]') : null;
    if (ev.defaultPrevented || !b || !root.contains(b)) return;
    try {
      const target = JSON.parse(b.getAttribute('data-obj-chat-edit') || 'null');
      if (target?.kind && target?.name) {
        ev.preventDefault();
        if (typeof location !== 'undefined') location.hash = '#/' + chatEditRoute(target);
      }
    } catch { /* 目标损坏=不动 */ }
  });
}
