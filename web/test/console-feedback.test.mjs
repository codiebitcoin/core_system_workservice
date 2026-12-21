import { test } from 'node:test';
import assert from 'node:assert/strict';
import { CHAT } from '../src/screens/chat-state.js';
import { applyModelOf, applyProgress, applyViewHtml, confirmApply, readApplyFiles } from '../src/screens/chat-apply.js';
import { enter } from '../src/library/motion.js';
import { normalizeMetric } from '../src/screens/magpie-metric-status.js';

function fixture(t) {
  const model = applyModelOf({ items: ['a.md', 'b.md'].map(path => ({
    path, repo: 'demo', draft: { present: true }, status: 'review',
  })) }, 'session');
  const diffs = Object.fromEntries(model.files.map(f => [f.key, {
    next: f.path, head: { sha: 'original' }, updatedAt: 'draft-1', old: '', lines: [],
  }]));
  const a = { model, diffs, activeKey: model.files[0].key, edits: {} };
  const el = { querySelector: () => null };
  const prev = { ...CHAT };
  Object.assign(CHAT, { el, sessionId:'session', state: { policy: { plan: { designApply: 'direct' } } }, apply:a, editTarget:null });
  t.after(() => Object.assign(CHAT, prev));
  return { a, el, b: model.files[1].key };
}

test('Apply waits for every draft, keeps missing files visible and blocks partial writes', async t => {
  const { a, b, el } = fixture(t);
  delete a.diffs[b];
  let writes = 0;
  const ctx = { api:{ request: () => { writes++; } } };
  assert.equal(applyProgress(a).ready, false);
  assert.match(applyViewHtml(a.model, a.diffs), /data-cc-apply-ok[^>]*disabled/);
  await confirmApply(el, ctx);
  a.diffs[b] = { error: 'unavailable' };
  assert.match(applyViewHtml(a.model, a.diffs), /data-cc-apply-reload/);
  await confirmApply(el, ctx);
  assert.equal(writes, 0);
});

test('Confirm locks synchronously and retries only failed files', async t => {
  const { a, el } = fixture(t);
  const writes = [];
  const ctx = { api:{ request: async (_, {body}) => {
    writes.push(body.path);
    return { ok: writes.length !== 2, status: writes.length === 2 ? 503 : 200 };
  } } };
  await Promise.all([confirmApply(el, ctx), confirmApply(el, ctx)]);
  assert.deepEqual(writes, ['a.md', 'b.md']);
  assert.equal(applyProgress(a).done, 1);
  assert.equal(a.busy, false);
  await confirmApply(el, ctx);
  assert.deepEqual(writes, ['a.md', 'b.md', 'b.md']);
  assert.equal(CHAT.apply, null);
});

test('Conflicts require a new read and explicit confirmation using the updated version', async t => {
  const { a, b, el } = fixture(t);
  const writes = [];
  const ctx = { api: {
    request: async (_, {body}) => { writes.push(body); return { ok: writes.length !== 2, status: 409 }; },
    designDoc: async () => ({ ok:true, data:{ sha:'new', content:'new base' } }),
    draft: async () => ({ ok:true, data:{ updatedAt:'draft-2', content:'edited' } }),
  } };
  await confirmApply(el, ctx);
  assert.ok(a.diffs[b].error);
  await confirmApply(el, ctx);
  await readApplyFiles(el, ctx, a, applyProgress(a).unreadable);
  assert.equal(writes.length, 2);
  await confirmApply(el, ctx);
  assert.equal(writes[2].path, 'b.md');
  assert.equal(writes[2].baseSha, 'new');
  assert.equal(writes[2].expectedDraftAt, 'draft-2');
});

test('A changed session stops the rest of the original batch', async t => {
  const { el } = fixture(t);
  let count = 0;
  await confirmApply(el, {api:{request: async () => {
    count++; CHAT.sessionId = 'another'; return {ok:true};
  }}});
  assert.equal(count, 1);
});

test('Reduced motion skips the entrance effect', t => {
  const media = globalThis.matchMedia;
  t.after(() => { if (media) globalThis.matchMedia = media; else delete globalThis.matchMedia; });
  globalThis.matchMedia = () => ({matches:true});
  enter({animate: () => assert.fail('unexpected animation')});
});

test('Gateway authentication errors do not pass upstream detail into the page', () => {
  const r = normalizeMetric({ok:false,status:502,error:'HTTP 401: upstream private detail'});
  assert.match(r.reason, /鉴权/);
  assert.doesNotMatch(r.reason, /private detail/);
});

test('Design draft reads preserve the literal global repository name', async t => {
  const { createApi } = await import('../src/core/api.js');
  const seen = [];
  t.mock.method(globalThis, 'fetch', async url => {
    seen.push(String(url));
    return new Response('{"content":"draft"}', {status:200});
  });
  const api = createApi();
  await api.draft('DesignDoc', 'a/b.md', 'global');
  await api.draft('Task', 'example', 'global');
  assert.deepEqual(seen, ['/v1/drafts/DesignDoc/a%2Fb.md?scope=global', '/v1/drafts/Task/example']);
});

test('Metrics prefetch coalesces identical requests and isolates API clients', async () => {
  const { warmMetrics } = await import('../src/screens/workflow-metrics.js');
  let calls = 0;
  const request = async () => { calls++; return { ok:true, data:{workflows:[]} }; };
  const api = {request};
  warmMetrics(api);
  warmMetrics(api);
  await new Promise(resolve => setImmediate(resolve));
  warmMetrics(api);
  warmMetrics({request});
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(calls, 2);
});

test('Apply includes all files beyond the activity feed preview and merges repeated paths', () => {
  const items = Array.from({length:27}, (_,i) => ({repo:'demo',path:i%26+'.md',draft:{present:true}}));
  assert.equal(applyModelOf({items},'demo').files.length, 26);
});
