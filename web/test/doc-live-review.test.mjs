import { test } from 'node:test';
import assert from 'node:assert/strict';
import { consoleDom, modalShown, shownToast } from './helpers/console-dom.mjs';
import { openDocChat, extractDocBlock } from '../src/screens/doc-chat.js';
import { followDocChat } from '../src/screens/doc-chat-live.js';

const flush = () => new Promise(resolve => setImmediate(resolve));
const ok = data => ({ status: 200, data });

test('SSE hints coalesce across slow cursor reads, recover on reset, and close on teardown', async () => {
  let notify, resolveRead, watchClosed = false, fallback = false;
  const cursors = [], updates = [], errors = [];
  const stream = followDocChat({
    watchTranscript: (_sid, _seq, read) => {
      notify = read;
      return { needsPoll: () => fallback, close() { watchClosed = true; } };
    },
    transcriptSince: (_sid, cursor) => {
      cursors.push(cursor);
      return new Promise(resolve => { resolveRead = resolve; });
    },
  }, 'session', (events, append, active) => updates.push([events.length, append, active]), err => errors.push(err));
  const respond = (from, seq, type) => resolveRead(ok({
    transcriptSince: from, sessionSeq: seq, state: { running: false }, events: [{ type, seq }],
  }));
  const first = stream.refresh();
  notify(); notify();
  assert.deepEqual(cursors, [0]);
  respond(0, 2, 'turn/start');
  await first;
  assert.deepEqual(cursors, [0, 2]);
  resolveRead(ok({ transcriptSince: 2, sessionSeq: 2, events: null, state: { running: false } }));
  await flush();
  notify();
  respond(2, 5, 'turn/end');
  await flush();
  stream.poll();
  assert.equal(cursors.length, 3);
  fallback = true;
  stream.poll();
  respond(0, 1, 'turn/start');
  await flush();
  assert.deepEqual(updates, [[1, false, true], [0, true, true], [1, true, false], [1, false, true]]);
  notify();
  stream.close();
  respond(1, 2, 'turn/end');
  await flush();
  assert.equal(watchClosed, true);
  assert.equal(updates.length, 4);
  assert.equal(errors.length, 0);
});

test('async document edits show thinking until the terminal event and review all changes in one dialog', async t => {
  const { window, app } = consoleDom(t);
  const mount = window.document.createElement('div');
  app.appendChild(mount);
  const events = [], applied = [], writes = [];
  let notify, prompt, sent = 0;
  const event = (type, data) => events.push({ type, data, seq: events.length + 1 });
  const content = text => [{ type: 'text', text }];
  const next = '# 新文档\n' + '中文长段落'.repeat(130) + '行末\n' + Array.from({length: 220}, (_, i) => '文字 ' + i).join('\n');
  window.__CC = { chatFaces: {
    create: async () => ok({ sessionId: 'live-doc' }),
    send: () => assert.fail('must use asynchronous submission'),
    transcript: async () => ok({ events }),
    reviseDocument: async (_id, input) => {
      const { text } = input;
      sent++;
      prompt = input.content;
      event('turn/start', {});
      event('user/message', { content: content(text), source: { kind: 'user' } });
      return { status: 202, data: { accepted: true } };
    },
    transcriptSince: async (_id, cursor) => ok({ events: events.slice(cursor), sessionSeq: events.length,
      transcriptSince: cursor, state: { running: false } }),
    watchTranscript: (_id, _get, read) => {
      notify = read;
      return { close() {}, needsPoll: () => false };
    },
    state: async () => ok({ policy: { plan: { designApply: 'confirm' } } }),
  } };
  const controller = openDocChat({ mount, refKey: 'live-doc', draftDoc: { repo: 'demo', path: 'x.md' },
    current: '# 原文', extractApply: extractDocBlock,
    ctx: { api: { request: async path => { writes.push(path); return { ok: true }; } } },
    applyModified: async (text, confirmation) => { applied.push([text, confirmation]); return { ok: true, data: {sha:'abcd'} }; },
  });
  t.after(controller.stop);
  const el = selector => mount.querySelector('[data-dc-' + selector + ']');
  el('text').value = '改标题';
  el('send').click();
  assert.equal(el('thinking').hidden, false);
  el('send').click();
  await flush();
  assert.equal(sent, 1);
  assert.match(prompt, /原文/);
  assert.equal(el('thinking').hidden, false);
  assert.equal(el('send').disabled, true);
  assert.equal(el('stop').hidden, true);
  assert.equal(mount.querySelector('.dc-bubble').textContent, '改标题');
  const fence = String.fromCharCode(96).repeat(3);
  event('assistant/message', { content: content(fence+'md\n'+next+'\n'+fence) });
  await notify();
  assert.equal(el('preview').disabled, true);
  assert.equal(writes.length, 0);
  event('turn/end', { reason: 'completed' });
  await notify();
  assert.equal(el('thinking').hidden, true);
  assert.equal(el('preview').disabled, false);
  assert.equal(writes.length, 1);
  const review = async () => {
    el('preview').click();
    await flush();
    const dialog = app.querySelector('.dc-review');
    assert.ok(dialog);
    await modalShown(dialog);
    return dialog;
  };
  el('text').value = '保留这条草稿';
  const modal = await review();
  assert.equal(el('diff'), null);
  assert.match(modal.textContent, /行末/);
  assert.match(modal.textContent, /文字 219/);
  assert.ok(modal.querySelector('.modal-footer [data-dc-apply]'));
  modal.querySelector('[data-dc-dismiss]').click();
  await flush();
  assert.equal(applied.length, 0);
  assert.equal(el('text').value, '保留这条草稿');
  (await review()).querySelector('[data-dc-apply]').click();
  await flush();
  assert.equal(app.querySelector('.dc-review'), null);
  assert.deepEqual(applied, [[next, { designConfirmed: true, sessionId: 'live-doc' }]]);
  await shownToast(app);
  assert.equal(writes.length, 1);
  assert.equal(el('preview').disabled, true);
  el('send').click();
  await flush();
  event('notice/error', { message: '模拟出错' });
  event('turn/end', { reason: 'failed' });
  await notify();
  assert.equal(el('thinking').hidden, true);
  assert.equal(el('send').disabled, false);
  assert.match(el('error').textContent, /模拟出错/);
});

test('empty manual diff disables Apply and an abort dismisses the review without writing', async t => {
  const { app } = consoleDom(t);
  const signal = new AbortController();
  const mount = app.appendChild(document.createElement('div'));
  let writes = 0;
  const ctrl = openDocChat({ mount, refKey: 'manual', current: '# same',
    draftDoc: { repo: 'sample', path: 'test.md' },
    ctx: { signal: signal.signal, api: { request: async (_url, opts) => {
      if (opts.method === 'POST') writes++;
      return { ok: true, data: { effective: { plan: { designApply: 'direct' } } } };
    } } }, applyModified: async () => { writes++; },
  });
  t.after(ctrl.stop);
  ctrl.previewManual('# same', mount);
  await flush();
  const modal = app.querySelector('.dc-review');
  await modalShown(modal);
  assert.equal(modal.querySelector('[data-dc-apply]').disabled, true);
  signal.abort();
  await flush();
  assert.equal(app.querySelector('.dc-review'), null);
  assert.equal(writes, 0);
});
