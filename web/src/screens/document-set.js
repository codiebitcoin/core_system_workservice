import { t as tr } from '../core/i18n.js';
import { esc } from '../core/format.js';
import { diffLines, renderDiff, diffStats } from '../render/diff.js';
import { confirmModal, htmlModal } from './modal.js';
import { relatedDocuments, chooseDocuments, validDocumentPath } from './document-scope.js';

function proposedEdits(reply) {
  const match = /^```doc-edits[ \t]*\r?\n([\s\S]*?)^```[ \t]*\r?$/m.exec(reply);
  if (!match) return null;
  const { edits } = JSON.parse(match[1]);
  if (!Array.isArray(edits)) throw new Error(tr('无法识别多文档修改'));
  return { edits, summary: reply.slice(0, match.index).trim() };
}

// Historical proposals show their own snippets. Saving always uses the full
// document buffers checked against the source versions, never this preview.
export function documentProposalHtml(reply) {
  try {
    const proposal = proposedEdits(reply);
    if (!proposal?.edits.length) return '';
    const files = new Map();
    for (const {path, find, replace} of proposal.edits) {
      if (!validDocumentPath(path) || typeof find !== 'string' || typeof replace !== 'string') return '';
      if (!files.has(path)) files.set(path, []);
      files.get(path).push([find, replace]);
    }
    return '<div class="dc-proposal">' + esc(proposal.summary) + [...files].map(([path, edits]) =>
      '<details><summary>' + esc(path) + '</summary>' + edits.map(([a,b]) =>
        renderDiff(diffLines(a,b), Infinity, Infinity)).join('') + '</details>').join('') + '</div>';
  } catch { return ''; }
}

// Only edits based on the exact buffers sent in this turn are eligible.
export function patchDocuments(snapshot, reply) {
  const proposal = proposedEdits(reply);
  if (!proposal) return null;
  const { edits } = proposal;
  const next = new Map(snapshot.map(f => [f.path, f.content]));
  for (const {path, find, replace} of edits) {
    const value = next.get(path);
    if (value == null || typeof find !== 'string' || typeof replace !== 'string' ||
        (!find && value) || value.indexOf(find) < 0 || value.indexOf(find) !== value.lastIndexOf(find)) {
      throw new Error(tr('文件未选中或原文无法唯一定位，请重新生成') + ' · ' + path);
    }
    next.set(path, value.replace(find, () => replace));
  }
  return next;
}

// The server checks each blob SHA again on write. Keep receipts as we go so
// a conflict mid-batch never retries a successful file or drops unsaved edits.
export async function applyDocumentSet(ctx, repo, changes, sessionId, saved) {
  for (const dryRun of [true, false]) {
    for (const {path, baseSha, next} of changes) {
      if (ctx.signal?.aborted) throw new Error(tr('操作已取消'));
      const result = await ctx.api.request('v1/design-docs/apply', {method: 'POST', body: {
        repo, path, baseSha, content: next, sessionId, dryRun, designConfirmed: !dryRun,
        fieldManager: 'console:doc-chat', reasonRef: 'doc-chat:' + repo + '/' + path,
      }});
      if (!result.ok || (!dryRun && !result.data?.sha)) {
        throw new Error(path + ' · ' + (result.error || tr('缺少保存回执，请核对历史')));
      }
      if (!dryRun) saved(path, next, result.data.sha);
    }
  }
}

export function documentSetHtml() {
  return '<div class="ddedit-set" data-set>' +
    '<div class="ddedit-actions"><select class="inp" aria-label="' + esc(tr('当前文档')) + '" data-set-current></select>' +
    '<button class="btn btn-ghost sm" data-set-remove hidden>' + esc(tr('移出')) + '</button>' +
    '<button class="btn btn-secondary sm" data-set-toggle aria-expanded="false">＋ ' + esc(tr('关联文档')) + '</button></div>' +
    '<form class="ddedit-actions" data-set-form hidden><input class="inp" list="dde-options" data-set-path aria-label="' +
    esc(tr('同仓文档路径')) + '" placeholder="' + esc(tr('搜索或输入新文档路径 .md')) + '">' +
    '<datalist id="dde-options"></datalist><button class="btn btn-secondary sm" data-set-add>' + esc(tr('添加')) + '</button></form>' +
    '<div class="ddedit-actions" data-set-bar hidden><span class="small faint" data-set-count></span>' +
    '<button class="btn btn-primary sm" data-set-review>' + esc(tr('查看全部修改')) + '</button></div>' +
    '<div class="ddedit-files" data-set-files hidden></div><a data-set-saved hidden>' + esc(tr('查看已保存的差异')) + '</a>' +
    '<div class="small" data-set-msg role="status"></div></div>';
}

function reviewHtml(changes, saved = false) {
  return '<div class="ddedit-review">' + (saved ? '' :
    '<p>' + esc(tr('全部文件预检通过后逐份保存。遇到冲突会停止，已保存的版本保留。')) + '</p>') +
    changes.map(({path, old, next, range}) => {
      const lines = diffLines(old, next);
      const stats = diffStats(lines);
      return '<details open><summary>' + esc(path) + (range ? ' <small>' + esc(range) + '</small>' : '') + '　+' + stats.add + ' / −' + stats.del +
        '</summary>' + renderDiff(lines, Infinity, Infinity) + '</details>';
    }).join('') + '</div>';
}

// Only immutable blob IDs and file names are carried in the link. All
// versions are fetched again through the viewer's authenticated read API.
export async function savedDocumentDiff(ctx, repo, primary, raw) {
  const rows = JSON.parse(raw);
  if (!Array.isArray(rows) || !rows.length || rows.length > 20 ||
      !rows.every(row => Array.isArray(row) && row.length === 3 && validDocumentPath(row[0]) &&
        row.slice(1).every(hash => typeof hash === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test(hash))) ||
      !rows.some(row => row[0] === primary)) throw new Error(tr('版本链接无效'));
  return Promise.all(rows.map(async ([path, from, to]) => {
    const read = async sha => {
      const route = 'v1/design-docs/history/' + encodeURIComponent(repo) + '/' + encodeURIComponent(path);
      const res = await ctx.api.request(route + '?version=' + sha, {signal:ctx.signal});
      if (!res.ok || res.data?.sha !== sha || typeof res.data.content !== 'string') throw new Error(tr('该版本正文暂不可读'));
      return res.data.content;
    };
    const [old, next] = await Promise.all([read(from), read(to)]);
    return {path, old, next, range:from.slice(0,8) + ' → ' + to.slice(0,8)};
  }));
}

export async function showSavedDiff(ctx, repo, primary, raw) {
  const box = document.createElement('div');
  box.textContent = tr('正在读取版本…');
  const closed = htmlModal({title:tr('已保存的修改'), node:box, wide:true});
  try {
    const changes = await savedDocumentDiff(ctx, repo, primary, raw);
    if (box.isConnected) box.innerHTML = reviewHtml(changes, true);
  } catch (err) { box.textContent = err.message; }
  return closed;
}

export function bindDocumentSet(el, ctx, repo, path, data, onSwitch) {
  const get = key => el.querySelector('[data-set-' + key + ']');
  const main = { ...data, path, next: data.content };
  const files = new Map([[path, main]]);
  const source = el.querySelector('[data-dc-source]');
  const compare = el.querySelector('[data-dc-compare-source]');
  const select = get('current'), input = get('path'), form = get('form'), msg = get('msg');
  const reviewButton = get('review');
  let active = main, saving = false, loading = false, chat, sessionId = '';
  const many = () => files.size > 1;
  const changes = () => [...files.values()].filter(f => f.next !== f.content)
    .map(f => ({path: f.path, baseSha: f.sha, old: f.content, next: f.next}));
  function controls() {
    select.innerHTML = [...files.values()].map(f => '<option value="' + esc(f.path) + '">' +
      (f.next !== f.content ? '● ' : '') + esc(f.path) + '</option>').join('');
    select.value = active.path;
    select.title = active.path;
    get('remove').hidden = active === main;
    get('bar').hidden = !many();
    const links = get('files');
    links.hidden = !many();
    select.hidden = many();
    links.innerHTML = many() ? [...files.values()].map(f =>
      '<button type="button" data-file="' + esc(f.path) + '" aria-pressed="' + (f === active) + '"' +
      (saving || loading ? ' disabled' : '') + '>' + (f.next !== f.content ? '● ' : '') + esc(f.path) + '</button>'
    ).join('') : '';
    get('count').textContent = tr('对话关联 ') + files.size + tr(' 份，已改 ') + changes().length + tr(' 份');
    reviewButton.disabled = !changes().length || saving || loading;
    compare.hidden = many();
    chat?.updatePreview?.();
    el.querySelector('[data-dde-history]').disabled = !active.sha;
    const prompt = el.querySelector('[data-dc-text]');
    if (prompt) prompt.placeholder = many() ? tr('说明需要一起修改的内容，可指定文件名…') : tr('说明要改什么…');
    source.readOnly = saving || loading;
    for (const key of ['add','remove','toggle','current']) get(key).disabled = saving || loading;
  }
  function show(file) {
    active = file;
    source.value = file.next;
    el.querySelector('[data-dde-manual] [data-dc-diff]').replaceChildren();
    el.querySelector('[data-dde-manual] [data-dc-msg]').textContent = '';
    onSwitch(file);
    controls();
  }
  function scopeChanged() {
    el.querySelector('[data-dde-mid] [data-dc-diff]')?.replaceChildren();
    chat?.updatePreview?.();
  }
  source.addEventListener('input', () => {
    active.next = source.value;
    msg.textContent = '';
    controls();
  });
  select.addEventListener('change', () => show(files.get(select.value)));
  get('files').addEventListener('click', event => {
    const file = files.get(event.target.dataset.file);
    if (file && !loading && !saving) show(file);
  });
  const prepare = async intent => {
    if (many()) return true;
    if (loading || saving) return false;
    const candidates = relatedDocuments(el.querySelectorAll('[data-dde-left] [data-md-render] a[href]'), repo, path, intent);
    if (!candidates.length) return true;
    loading = true;
    controls();
    try {
      const picked = await chooseDocuments(candidates);
      if (!picked || ctx.signal?.aborted || !el.isConnected) return false;
      const related = await Promise.all(picked.map(async name => {
        const r = await ctx.api.designDoc(repo, name);
        if (!r.ok || r.data?.readOnly || !r.data?.sha || r.data.repo !== repo || r.data.path !== name ||
            typeof r.data.content !== 'string') throw new Error(tr('无法关联文档') + ' · ' + name);
        return r.data;
      }));
      if (ctx.signal?.aborted || !el.isConnected) return false;
      for (const file of related) files.set(file.path, {...file, next:file.content});
      return true;
    } finally { loading = false; controls(); }
  };
  get('toggle').addEventListener('click', async () => {
    form.hidden = !form.hidden;
    get('toggle').setAttribute('aria-expanded', String(!form.hidden));
    if (form.hidden) return;
    input.focus();
    const r = await ctx.api.request('v1/design-docs?repo=' + encodeURIComponent(repo));
    if (r.ok) el.querySelector('#dde-options').innerHTML = (r.data.docs || [])
      .filter(d => d.repo === repo && !d.readOnly && !files.has(d.path))
      .map(d => '<option value="' + esc(d.path) + '"></option>').join('');
    else msg.textContent = r.error;
  });
  form.addEventListener('submit', async event => {
    event.preventDefault();
    const name = input.value.trim();
    if (saving || loading) return;
    if (files.has(name)) { show(files.get(name)); msg.textContent = tr('已切换到关联文档'); return; }
    if (!validDocumentPath(name)) {
      msg.textContent = tr('请填写仓库内的 .md 相对路径');
      return;
    }
    loading = true;
    msg.textContent = tr('正在读取文档…');
    controls();
    try {
      const r = await ctx.api.designDoc(repo, name);
      if (r.ok && (r.data.readOnly || !r.data.sha || r.data.repo !== repo || r.data.path !== name)) {
        throw new Error(tr('无法关联只读文件或其他仓库的文档'));
      }
      if (!r.ok && r.status !== 404) throw new Error(r.error);
      if (!r.ok && !await confirmModal({title:tr('新建文档'),body:esc(repo + '/' + name),confirmText:tr('新建')})) {
        msg.textContent = '';
        return;
      }
      const file = r.ok ? r.data : {path:name, content:'', sha:''};
      files.set(name, {...file, next:file.content});
      input.value = '';
      msg.textContent = tr('未保存的修改仅保留在当前页面');
      show(files.get(name));
      scopeChanged();
    } catch (e) { msg.textContent = e.message; }
    finally { loading = false; controls(); }
  });
  get('remove').addEventListener('click', async () => {
    const file = active;
    if (file === main || saving) return;
    if (file.next !== file.content && !await confirmModal({title:tr('放弃本页对该文件的修改？'), body:esc(file.path), danger:true})) return;
    files.delete(file.path);
    show(main);
    scopeChanged();
    msg.textContent = '';
  });
  const review = async () => {
    if (!many() || saving || loading || chat?.busy?.()) {
      msg.textContent = tr('请等待当前操作结束');
      return;
    }
    const delta = changes();
    if (!delta.length) { msg.textContent = tr('尚无修改可保存'); return; }
    if (delta.some(f => !f.next.trim())) { msg.textContent = tr('文档正文不能为空'); return; }
    saving = true;
    controls();
    let count = 0;
    const saved = [];
    try {
      const accepted = await confirmModal({title:tr('确认修改文档') + ' · ' + delta.length, confirmText:tr('保存全部修改'), body:reviewHtml(delta)});
      if (!accepted) return;
      msg.textContent = tr('正在预检全部文件…');
      await applyDocumentSet(ctx, repo, delta, sessionId, (name, text, sha) => {
        const f = files.get(name);
        saved.push([name, f.sha, sha]);
        Object.assign(f, {content:text, next:text, sha});
        if (f === main) chat?.updateBase?.(text, sha);
        msg.textContent = tr('已保存 ') + (++count) + ' / ' + delta.length;
        controls();
      });
      sessionId = '';
      get('saved').hidden = true;
      if (saved.length <= 20 && saved.every(row => row[1])) {
        get('saved').href = '#/designdoc/' + encodeURIComponent(repo) + '/' + encodeURIComponent(saved[0][0]) +
          '/edit?revisions=' + encodeURIComponent(JSON.stringify(saved));
        get('saved').target = '_blank';
        get('saved').rel = 'noopener';
        get('saved').hidden = false;
      }
    } catch (e) {
      msg.textContent = tr('已保存 ') + count + ' / ' + delta.length + ' · ' + e.message;
    } finally {
      saving = false;
      show(active);
    }
  };
  reviewButton.addEventListener('click', review);
  controls();
  return {
    attach: c => { chat = c; },
    primary: () => main,
    active: () => active,
    many, review, prepare, changed: () => changes().length > 0, saving: () => saving || loading,
    saved(text, sha) {
      if (main.next === main.content || main.next === text) main.next = text;
      Object.assign(main, {content:text, sha});
      if (active === main) show(main);
    },
    snapshot: () => [...files.values()].map(f => ({ path:f.path, baseSha:f.sha, content:f.next })),
    receive(snapshot, reply, sid) {
      const next = patchDocuments(snapshot, reply);
      if (!next) { msg.textContent = tr('本轮未收到多文档修改'); return; }
      if (saving || files.size !== snapshot.length || snapshot.some(f =>
          files.get(f.path)?.next !== f.content || files.get(f.path)?.sha !== f.baseSha)) {
        throw new Error(tr('文件或内容已变化，未覆盖手动修改，请重新生成'));
      }
      sessionId = sid;
      for (const [name, content] of next) files.get(name).next = content;
      msg.textContent = tr('修改已载入本页，请查看全部修改后保存');
      show(active);
    },
  };
}
