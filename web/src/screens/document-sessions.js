import { promptModal } from '../library/dialog.js';
import { t as tr } from '../core/i18n.js';

// Session storage contains only a hint. Always intersect it with the current
// actor's visible sessions for this exact primary document before reading.
export function documentSessions({ root, doc, faces, current, change, canSwitch, base, report }) {
  const key = 'doc-session:' + JSON.stringify([doc.repo, doc.path]);
  const select = root.querySelector('[data-dc-sessions]');
  const create = root.querySelector('[data-dc-new]');
  const items = new Map();
  let busy = true;
  const draw = () => {
    const active = current();
    select.replaceChildren();
    const add = (id, title) => {
      const option = document.createElement('option');
      option.value = id;
      option.textContent = title;
      select.append(option);
    };
    if (!active) add('', tr('尚未开始对话'));
    for (const row of items.values()) {
      let label = row.title || tr('文档会话');
      if (row.updatedAt) label += ' · ' + new Date(row.updatedAt).toLocaleString();
      add(row.sessionId, label);
    }
    select.value = active;
    select.title = doc.repo + '/' + doc.path;
    select.disabled = busy || !items.size;
    create.disabled = busy;
  };
  const remember = (id) => {
    try { window.sessionStorage.setItem(key, id); } catch { /* optional tab state */ }
  };
  const track = (row) => {
    if (!row.sessionId) return;
    items.set(row.sessionId, row);
    remember(row.sessionId);
    draw();
  };
  const switchTo = async (row) => {
    if (busy || !row || row.sessionId === current() || !canSwitch()) { draw(); return; }
    busy = true;
    draw();
    try {
      await change(row);
      remember(row.sessionId);
    } catch { report(tr('会话读取失败，请稍后重试')); }
    finally { busy = false; draw(); }
  };
  select.addEventListener('change', () => switchTo(items.get(select.value)));
  create.addEventListener('click', async () => {
    if (busy || !canSwitch()) return;
    const title = await promptModal({
      title: tr('新建文档会话'), label: tr('会话名称'), maxlength: 80,
      placeholder: tr('例如，发行规则评审'), confirmText: tr('新建'),
      note: tr('只关联当前主文档，保留之前的对话。'),
    });
    if (!title || !root.isConnected || busy || !canSwitch()) return;
    busy = true;
    draw();
    let row;
    try {
      const baseSha = base();
      const r = await faces.create({ editor: { ...doc, baseSha, title } });
      if (r.status !== 200 || !r.data?.sessionId) throw new Error(r.data?.error || tr('会话创建失败'));
      row = { sessionId:String(r.data.sessionId), title, baseSha };
      items.set(row.sessionId, row);
    } catch (e) { report(e.message || tr('会话创建失败')); }
    finally { busy = false; draw(); }
    if (row && root.isConnected) await switchTo(row);
  });
  draw();
  return {
    track,
    async restore() {
      try {
        const result = await faces.documentSession(doc);
        if (result.status !== 200) throw new Error();
        const data = result.data || {};
        for (const item of data.items || []) items.set(item.sessionId, item);
        if (data.sessionId && !items.has(data.sessionId)) items.set(data.sessionId, data);
        let id;
        try { id = window.sessionStorage.getItem(key); } catch { /* storage disabled */ }
        const row = items.get(id) || items.get(data.sessionId);
        if (row && root.isConnected) await change(row);
      } catch { report(tr('会话列表读取失败，请刷新后重试')); }
      finally { busy = false; draw(); }
    },
    forget(id) {
      items.delete(id);
      draw();
    },
    busy: () => busy,
  };
}
