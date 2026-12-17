import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFileSync } from 'node:fs';
import { Window } from 'happy-dom';
import { render, workflowManagementRows } from '../src/screens/workflow-management.js';

const workflow = {
  name: 'test-monitor', title: '监控', specSource: 'object', primaryScope: 'global',
  spec: { enabled: true },
  objects: [
    { scope: 'global', title: '监控', resourceVersion: 7, enabled: true, phases: ['observe'] },
    { scope: 'systems/test', title: '局部监控', resourceVersion: 9, enabled: false },
  ],
};
const data = { workflows: [workflow, { name: 'past', specSource: '', objects: [] },
  { name: 'registered', title: '内置', specSource: 'builtin', undeletable: true }] };

test('management lists separate declarations by scope, including read-only built-ins', () => {
  assert.deepEqual(workflowManagementRows(data).map(({ name, scope, enabled, stored }) => [name, scope, enabled, stored]), [
    ['test-monitor', 'global', true, true],
    ['test-monitor', 'systems/test', false, true],
    ['registered', 'global', true, false],
  ]);
});

test('management loads the design introduction and links declarations to the shared editor', async () => {
  const window = new Window();
  const el = window.document.createElement('main');
  window.document.body.append(el);
  const facet = { object: { designDoc: { content: '# 监控规则\n\n总结归档事件。', repo: 'docs', path: 'test.md' } } };
  const ctx = { api: {
    workflows: async () => ({ ok: true, data }),
    object: async () => ({ ok: true, data: { content: 'kind: Workflow\nspec:\n  enabled: false\n', resourceVersion: 9 } }),
    schemeDesignFacet: async () => ({ ok: true, data: facet }),
  } };
  try {
    await render(el, ctx);
    const rows = el.querySelectorAll('[data-wfm-row]');
    assert.equal(rows.length, 3);
    assert.equal(rows[0].querySelector('[data-wfm-summary]').textContent, '总结归档事件。');
    assert.match(rows[1].querySelector('.workspace-row-title').getAttribute('href'), /systems%2Ftest/);
    assert.equal(rows[2].querySelectorAll('[data-wfm-action]').length, 0);
    await render(el, { ...ctx, params: { scope: 'systems/test', name: 'test-monitor' } });
    const [doc, scheme] = el.querySelectorAll('[data-wfm-body] > section');
    assert.ok(doc.hasAttribute('data-wfm-document'));
    assert.ok(scheme.hasAttribute('data-wfm-scheme'));
    const schemeEditBtn = scheme.querySelector('[data-obj-chat-edit]');
  assert.ok(schemeEditBtn, '编辑=chat 对话编辑钮（R-UX-18：/edit 独立页已删）');
  assert.match(schemeEditBtn.getAttribute('data-obj-chat-edit'), /test-monitor/, 'staged 目标带对象名');
    assert.equal(scheme.querySelector('[data-wfm-action="toggle"]').textContent, '启用');
    assert.ok(scheme.querySelector('.md-layered textarea[readonly]'));
    assert.ok(scheme.querySelector('details.md-layers'));
    assert.equal(scheme.querySelector('details.md-layers').open, false);
    assert.ok(scheme.querySelector('.md-layer-row'));
  } finally {
    await window.happyDOM.close();
  }
});

test('删除确认：scope/name 与裸名皆可通过（2026-12-17 用户实测——照提示输入 global/pool-demo 删除钮恒灰）', async () => {
  const src = readFileSync(new URL('../src/screens/workflow-management.js', import.meta.url), 'utf8');
  assert.match(src, /v === row\.scope \+ '\/' \+ row\.name/, '确认比对接受 scope/name 形态');
  assert.match(src, /v === row\.name/, '裸名仍可');
  assert.doesNotMatch(src, /input\.value !== row\.name/, '旧恒灰比对退役');
});
