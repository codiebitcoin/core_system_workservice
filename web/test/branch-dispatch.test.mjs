import assert from 'node:assert/strict';
import { test } from 'node:test';
import { Window } from 'happy-dom';
import { workspaceAction } from '../src/screens/chat-workspace-action.js';
import { workflowNodesHtml } from '../src/screens/workflow-run-detail.js';
import { renderEditor } from '../src/screens/objects.js';
import { createStore } from '../src/core/store.js';

test('workspace actions resolve the nearest button, preserve priority and leave stage references alone', () => {
  const { document } = new Window();
  const root = document.createElement('section');
  document.body.append(root);
  for (const key of ['stage-tab', 'dock-closeall', 'dock-close', 'dock-tab', 'dock-open', 'ref-g',
    'stage-doc', 'doc-ref', 'mention', 'apply-file', 'apply-back', 'apply-ok', 'apply-expand',
    'scheme-expand', 'chat-stop', 'chat-continue', 'visual-check', 'review', 'input-secret',
    'active-rules', 'target-open', 'dock-drawer']) {
    root.innerHTML = '<button data-cc-' + key + '="v"><span>click</span></button>';
    const action = workspaceAction(root, root.querySelector('span'));
    assert.equal(action?.action, key);
    assert.equal(action.value, 'v');
  }
  root.innerHTML = '<div data-cc-dock-open="3"><span data-cc-stage-ref></span></div>' +
    '<button data-cc-dock-tab="1" data-cc-dock-close="0"></button>';
  assert.equal(workspaceAction(root, root.querySelector('span')), null);
  assert.equal(workspaceAction(root, root.querySelector('button')).action, 'dock-close');
  assert.equal(workspaceAction(root, document.body), null);
});

test('node details combine unit panels with shared logs and render the child once', () => {
  const run = { run: 5, status: 'running', phase: 'Child', nodes: [
    { name: 'author', phase: 'Draft', unit: 'agent', agentRef: 'Agent/global/coder', contextFields: ['changedFiles'] },
    { name: 'check', phase: 'Child', unit: 'workflow', workflow: 'check-work' },
  ], subRuns: [{ run: 9, itemKey: 'ref-check', workflow: 'check-work' }],
  history: [{ from: 'Draft', to: 'Child', on: 'advance', note: 'finished-draft' }] };
  const html = workflowNodesHtml(run, { eventNextUntil: 'older' }, null, new Map(), { events: () => [] }, '', '');
  assert.match(html, /changedFiles/);
  assert.match(html, /finished-draft/);
  assert.equal(html.match(/run-child-result/g)?.length, 1);
  assert.match(html, /data-run-more-events="older"/);
});

test('viewing a Scheme shows structured fields, metadata and coverage while a plain Task keeps its document', async t => {
  const win = new Window({ url: 'http://localhost/' });
  const root = win.document.body;
  const store = createStore();
  store.init({});
  const api = {
    object: async kind => ({ ok: true, data: { content: 'kind: ' + kind + '\nspec:\n  title: sample\n' } }),
    request: async () => ({ ok: false, status: 404 }),
  };
  t.mock.method(globalThis, 'fetch', async () => ({ ok: false, status: 404 }));
  for (const kind of ['Scheme', 'Task']) {
    await renderEditor(root, { store, api }, { kind, scope: 'global', name: 'test' });
    assert.ok(root.querySelector('[data-object-document]'), kind + ' should keep the document');
    for (const selector of ['[data-scheme-tunable-meta]', '[data-scheme-coverage]', '[data-of-editor]']) {
      assert.equal(root.querySelectorAll(selector).length, kind === 'Scheme' ? 1 : 0, selector);
    }
  }
});

test('an aborted editor read cannot replace the next screen or load a draft', async () => {
  const root = new Window().document.body;
  root.textContent = 'next screen';
  const controller = new AbortController();
  const api = { object: async () => { controller.abort(); return { ok: false, status: 404 }; },
    draft: () => assert.fail('draft requested after abort') };
  await renderEditor(root, { api, signal: controller.signal }, { kind: 'ChatMode', scope: 'global', name: 'test' });
  assert.equal(root.textContent, 'next screen');
});
