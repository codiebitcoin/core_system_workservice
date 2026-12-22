import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';

export function noticeHtml(item) {
  const title = esc(item.title);
  let link = '';
  try {
    const url = new URL(item.url);
    if (url.protocol === 'https:' && !url.username && !url.password) link = url.href;
  } catch { /* Text-only notice. */ }
  return '<article class="card"><div class="card-b">' +
    (link ? '<a target="_blank" rel="noopener noreferrer" href="' + esc(link) + '">' + title + ' ↗</a>' : title) +
    '<p>' + esc(item.text) + '</p><small>' + esc(new Date(item.at).toLocaleString()) + '</small></div></article>';
}

export function mountNotices(slot, user) {
  if (!slot.ownerDocument || !slot.isConnected) return;
  const box = slot.ownerDocument.createElement('span');
  const key = 'console.notice.read.' + user;
  let latest = '', seen = '';
  try { seen = localStorage.getItem(key) || ''; } catch { /* private browsing */ }
  box.innerHTML = '<button type="button" class="topbar-link" hidden></button>' +
    '<dialog class="chat-inbox" aria-label="' + esc(tr('站内通知')) + '"><form method="dialog">' +
    '<button class="btn btn-secondary sm">' + esc(tr('关闭')) + '</button></form><h2>' + esc(tr('站内通知')) +
    '</h2><div></div></dialog>';
  slot.prepend(box);
  const button = box.querySelector('button');
  const dialog = box.querySelector('dialog');
  button.onclick = () => {
    dialog.showModal();
    seen = latest;
    button.textContent = tr('通知');
    try { localStorage.setItem(key, seen); } catch { /* keep tab state */ }
  };
  const poll = async () => {
    if (!box.isConnected) return;
    try {
      const res = await fetch('/v1/inbox/notices', { credentials: 'same-origin', cache: 'no-store' });
      if (!res.ok) { if ([401,403].includes(res.status)) box.remove(); return; }
      const { items } = await res.json();
      if (!box.isConnected) return;
      const list = items.filter(item => item.user === user);
      button.hidden = !list.length;
      if (!list.length) { dialog.close(); return; }
      if (latest === list[0].id) return;
      latest = list[0].id;
      const unread = list.findIndex(item => item.id === seen);
      button.textContent = tr('通知') + (unread ? ' ' + (unread < 0 ? list.length : unread) : '');
      dialog.querySelector('div').innerHTML = list.map(noticeHtml).join('');
    } catch { /* A temporary disconnect should not close an open notice. */ }
    finally { if (box.isConnected) setTimeout(poll, 60000); }
  };
  void poll();
}
