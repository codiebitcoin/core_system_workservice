import { test } from 'node:test';
import assert from 'node:assert/strict';
import { consoleDom } from './helpers/console-dom.mjs';
import { wfRunRowHtml } from '../src/screens/workflow-runs-ui.js';

test('the responsive run row preserves long names, reference suffixes, timing labels and actions', t => {
  const { app } = consoleDom(t);
  const workflow = 'workspace-density-acceptance-long-workflow';
  const title = '核验高密度工作流运行列表中需要完整显示的任务名 <test> & #1234';
  const involved = 'Issue/global/long-identifier-with-an-important-suffix-9876';
  app.innerHTML = '<table><tbody>' + wfRunRowHtml({
    workflow, run: 1234, title, involved, status: 'failed', failureEvidence: 'check me',
  }) + '</tbody></table>';
  const row = app.querySelector('tr');
  assert.equal(row.querySelectorAll('td').length, 7);
  assert.equal(row.querySelector('[data-run-title]').textContent, title);
  assert.ok(row.children[1].textContent.includes(workflow));
  assert.equal(row.querySelector('.wf-run-refs').textContent, involved);
  assert.equal(row.querySelectorAll('td[data-label]').length, 2);
  assert.ok(row.querySelector('.wf-run-tools [data-wf-run-del="1234"][data-nogo]'));
  assert.ok(row.querySelector('[data-wf-fail-evidence][data-nogo]'));
  assert.equal(row.querySelector('test'), null);
});
