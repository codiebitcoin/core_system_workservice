import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { htmlModal } from '../library/dialog.js';
import { diffLines, diffStats, renderDiff } from './diff.js';
import { renderMarkdown, rawDisclosure, splitFrontmatter } from './md.js';

// loadPage(offset) -> { versions: [{ sha, at, subject }], hasMore }, newest
// first. readText(version) -> exact source. The viewer has no write actions.
export function openDocumentHistory({ title, loadPage, readText, renderBody = (text) => renderMarkdown(splitFrontmatter(text).body) }) {
  const node = document.createElement('div');
  node.className = 'doc-history';
  node.innerHTML = '<section class="doc-history-view" aria-live="polite"></section>' +
    '<aside class="doc-history-list" aria-label="' + esc(tr('历史版本')) + '"></aside>';
  const view = node.querySelector('section');
  const list = node.querySelector('aside');
  const closed = htmlModal({ title, node, wide: true });
  const versions = [];
  const cache = new Map();
  let more = true, index = -1, page;
  const fail = (err) => { view.textContent = err?.message || tr('历史版本暂不可用'); };
  const stamp = (row) => {
    const date = new Date(row.at);
    return Number.isFinite(date.getTime()) ? date.toLocaleString() : row.at || '';
  };
  const text = async (row) => {
    if (!cache.has(row.sha)) {
      const body = await readText(row);
      if (typeof body !== 'string') throw new Error(tr('该版本正文暂不可读'));
      cache.set(row.sha, body);
    }
    return cache.get(row.sha);
  };
  const highlight = () => {
    list.querySelectorAll('[data-history-index]').forEach((b, i) => b.setAttribute('aria-pressed', String(i === index)));
  };
  const appendPage = () => {
    if (page) return page;
    page = loadPage(versions.length).then((data) => {
      more = data.hasMore && data.versions.length > 0;
      list.querySelector('[data-history-more]')?.remove();
      for (const row of data.versions) {
        const n = versions.push(row) - 1;
        const button = document.createElement('button');
        button.type = 'button';
        button.dataset.historyIndex = String(n);
        button.innerHTML = '<strong>' + esc(stamp(row)) + '</strong><span>' + esc(row.subject || tr('文档修订')) +
          '</span><small class="mono">' + (n === 0 ? esc(tr('当前版本')) + ' · ' : '') + esc(row.sha.slice(0, 8)) + '</small>';
        button.addEventListener('click', () => select(n));
        list.appendChild(button);
      }
      if (more) {
        const next = document.createElement('button');
        next.type = 'button';
        next.dataset.historyMore = '';
        next.textContent = tr('加载更早版本');
        next.addEventListener('click', () => appendPage().catch(fail));
        list.appendChild(next);
      }
      highlight();
    }).finally(() => { page = null; });
    return page;
  };
  async function select(n) {
    index = n;
    highlight();
    view.textContent = tr('正在读取版本…');
    try {
      if (!versions[n + 1] && more) await appendPage();
      const row = versions[n], previous = versions[n + 1];
      const [body, before] = await Promise.all([text(row), previous ? text(previous) : '']);
      if (n !== index || !node.isConnected) return;
      const lines = diffLines(before, body);
      const stats = diffStats(lines);
      const label = previous ? previous.sha.slice(0, 8) + ' → ' + row.sha.slice(0, 8) : tr('初始版本');
      view.innerHTML = '<header><strong>' + esc(tr('版本差异')) + '</strong> <span class="mono">' + esc(label) +
        '</span> <span class="doc-history-add">+' + stats.add + '</span> <span class="doc-history-del">−' + stats.del + '</span></header>' +
        '<div class="doc-history-diff">' + renderDiff(lines, lines.length, Infinity) + '</div>' +
        '<header><strong>' + esc(tr('历史正文')) + '</strong> ' + esc(stamp(row)) + '</header>' +
        '<article><div data-md-render="1">' + renderBody(body) + '</div>' + rawDisclosure(tr('原文（含 frontmatter）'), body) + '</article>';
      view.scrollTop = 0;
    } catch (err) { if (index === n) fail(err); }
  }
  view.textContent = tr('正在读取版本…');
  appendPage().then(() => {
    if (versions.length) return select(0);
    view.textContent = tr('暂无可读的历史版本');
  }).catch(fail);
  return closed;
}
