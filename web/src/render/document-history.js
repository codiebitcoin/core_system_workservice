import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { htmlModal } from '../library/dialog.js';
import { diffLines, diffStats, renderDiff } from './diff.js';
import { renderMarkdown, rawDisclosure, splitFrontmatter } from './md.js';

export function showDesignDocumentHistory(ctx, repo, path) {
  const route = 'v1/design-docs/history/' + encodeURIComponent(repo) + '/' + encodeURIComponent(path);
  const get = async (query) => {
    const response = await ctx.api.request(route + '?' + query);
    if (!response.ok) throw new Error(response.error || tr('历史版本暂不可用'));
    return response.data;
  };
  return openDocumentHistory({
    title: tr('文档历史') + ' · ' + path,
    loadPage: (offset) => get('versions=1&offset=' + offset),
    readText: async (row) => (await get('version=' + encodeURIComponent(row.sha))).content,
  });
}

// loadPage(offset) -> { versions: [{ sha, at, subject }], hasMore }, newest
// first. readText(version) -> exact source. The viewer has no write actions.
export function openDocumentHistory({ title, loadPage, readText, renderBody = (text) => renderMarkdown(splitFrontmatter(text).body) }) {
  const node = document.createElement('div');
  node.className = 'doc-history';
  const panes = [
    ['list', tr('版本历史'), '<aside class="doc-history-list"></aside>'],
    ['diff', tr('版本差异'), '<div class="doc-history-diff" aria-live="polite"></div>'],
    ['body', tr('历史原文'), '<article></article>'],
  ];
  node.innerHTML = '<div class="doc-history-controls">' +
    panes.map(([id, label]) => '<button type="button" data-history-toggle="' + id +
      '" aria-pressed="true">' + esc(label) + '</button>').join('') +
    '<button type="button" data-history-reset hidden>' + esc(tr('还原布局')) + '</button></div>' +
    '<div class="doc-history-view">' + panes.map(([id, label, content]) =>
      '<section data-history-pane="' + id + '" aria-label="' + esc(label) + '">' +
      '<header><strong>' + esc(label) + '</strong><span data-history-meta></span>' +
      '<button type="button" data-history-expand="' + id + '"></button></header>' + content + '</section>'
    ).join('') + '</div>';
  const view = node.querySelector('.doc-history-diff');
  const list = node.querySelector('aside');
  const article = node.querySelector('article');
  const meta = id => node.querySelector('[data-history-pane="' + id + '"] [data-history-meta]');
  const reset = node.querySelector('[data-history-reset]');
  const all = panes.map(([id]) => id);
  let visible = new Set(all), restore = null;
  function layout() {
    for (const [id, label] of panes) {
      const shown = visible.has(id);
      node.querySelector('[data-history-pane="' + id + '"]').hidden = !shown;
      const toggle = node.querySelector('[data-history-toggle="' + id + '"]');
      toggle.setAttribute('aria-pressed', String(shown));
      toggle.title = (shown ? tr('隐藏') : tr('显示')) + ' ' + label;
      toggle.disabled = shown && visible.size === 1;
      const expand = node.querySelector('[data-history-expand="' + id + '"]');
      const solo = visible.size === 1;
      const corners = solo ? 'M3 8h5V3m8 0v5h5M3 16h5v5m8 0v-5h5' : 'M3 8V3h5m8 0h5v5M3 16v5h5m8 0h5v-5';
      expand.innerHTML = '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" ' +
        'stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" aria-hidden="true"><path d="' + corners + '"/></svg>';
      expand.title = solo ? tr('还原布局') : tr('展开') + ' ' + label;
      expand.setAttribute('aria-label', expand.title);
      expand.setAttribute('aria-pressed', String(shown && solo));
    }
    reset.hidden = visible.size === all.length;
  }
  for (const [id] of panes) {
    node.querySelector('[data-history-toggle="' + id + '"]').addEventListener('click', () => {
      restore = null;
      if (visible.has(id)) visible.delete(id);
      else visible.add(id);
      layout();
    });
    node.querySelector('[data-history-expand="' + id + '"]').addEventListener('click', () => {
      if (visible.size === 1) { visible = restore || new Set(all); restore = null; }
      else { restore = visible; visible = new Set([id]); }
      layout();
    });
  }
  reset.addEventListener('click', () => { visible = new Set(all); restore = null; layout(); });
  layout();
  function status(message) {
    view.textContent = article.textContent = message;
    meta('diff').textContent = meta('body').textContent = '';
  }
  const closed = htmlModal({ title, node, wide: true });
  const versions = [];
  const cache = new Map();
  let more = true, index = -1, page;
  const fail = (err) => status(err?.message || tr('历史版本暂不可用'));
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
        button.title = row.subject || tr('文档修订');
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
      meta('list').textContent = String(versions.length) + (more ? '+' : '');
      highlight();
    }).finally(() => { page = null; });
    return page;
  };
  async function select(n) {
    index = n;
    highlight();
    status(tr('正在读取版本…'));
    try {
      if (!versions[n + 1] && more) await appendPage();
      const row = versions[n], previous = versions[n + 1];
      const [body, before] = await Promise.all([text(row), previous ? text(previous) : '']);
      if (n !== index || !node.isConnected) return;
      const lines = diffLines(before, body);
      const stats = diffStats(lines);
      const label = previous ? previous.sha.slice(0, 8) + ' → ' + row.sha.slice(0, 8) : tr('初始版本');
      meta('diff').innerHTML = '<span class="mono">' + esc(label) + '</span> ' +
        '<span class="doc-history-add">+' + stats.add + '</span> <span class="doc-history-del">−' + stats.del + '</span>';
      meta('body').textContent = stamp(row);
      view.innerHTML = renderDiff(lines, Infinity, Infinity);
      article.innerHTML = '<div data-md-render="1">' + renderBody(body) + '</div>' +
        rawDisclosure(tr('原文（含 frontmatter）'), body);
      view.scrollTop = article.scrollTop = 0;
    } catch (err) { if (index === n) fail(err); }
  }
  status(tr('正在读取版本…'));
  appendPage().then(() => {
    if (versions.length) return select(0);
    status(tr('暂无可读的历史版本'));
  }).catch(fail);
  return closed;
}
