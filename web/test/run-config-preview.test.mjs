import test from 'node:test';
import assert from 'node:assert/strict';
import { runConfigEditorLink } from '../src/screens/run-config-preview.js';

test('Workflow Scheme opens the conversation-capable object editor with its exact scope', () => {
  const html = runConfigEditorLink({ kind: 'Workflow', scope: 'systems/devops', name: 'daily report' }, '编辑 Workflow Scheme', true);
  assert.match(html, /class="btn btn-primary sm"/);
  assert.match(html, /href="#\/obj\/Workflow\/systems%2Fdevops\/daily%20report\/edit"/);
  assert.match(html, /data-run-config-editor/);
});
