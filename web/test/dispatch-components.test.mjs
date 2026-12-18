import { test } from 'node:test';
import assert from 'node:assert/strict';
import { Window } from 'happy-dom';
import { render } from '../src/screens/setup.js';
import { suspendKindOf } from '../src/screens/run-identity.js';
import { waitSummaryOf } from '../src/screens/run-status.js';
import { runInterventionsOf } from '../src/screens/run-trace.js';
import { mapTranscript } from '../src/screens/chat-nodes.js';
import { nodeHtml } from '../src/screens/chat-views.js';

test('setup actions validate, cancel and confirm through separate handlers', async t => {
  const requests = [];
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    if (options?.method === 'POST') requests.push(url);
    return { ok: true, json: async () => ({ initialized: true, phase: 'Done', components: [] }) };
  });
  const el = new Window().document.body;
  const controller = new AbortController();
  t.after(() => controller.abort());
  render(el, { signal: controller.signal });
  await new Promise(resolve => setImmediate(resolve));
  const click = action => el.onclick({ target: { closest: () => ({ getAttribute: () => action }) } });
  await click('validate');
  await click('upgrade');
  await click('upgrade-cancel');
  await click('unknown');
  assert.deepEqual(requests, ['/v1/setup/components/validate']);
  await click('upgrade');
  await click('upgrade-confirm');
  assert.deepEqual(requests, ['/v1/setup/components/validate', '/v1/setup/upgrade']);
});

test('wait hints and identity agree on CLI, plan, escalation, fallback and automatic release', () => {
  for (const [why, kind, needAction] of [['agentcli','agent-cli',false], ['plan-session-spawn','plan-session',false],
    ['escalate-pause','escalate',true], ['future','unknown',true]]) {
    const run = { suspendWhy: why };
    assert.equal(suspendKindOf(run), kind);
    assert.equal(waitSummaryOf(run).needAction, needAction);
  }
  const released = waitSummaryOf({ history: [{ on: 'grant-remembered' }] });
  assert.equal(released.needAction, false);
  assert.match(released.html, /data-wait-need-action="0"/);
});

test('run history falls back to known intervention kinds only', () => {
  const history = ['ApprovalGranted', 'ApprovalRejected', 'grant-remembered', 'approval-escalate',
    'approval-timeout', 'escalation-answer', 'manual-resume', 'manual-plan-edit', 'other'].map(on => ({ on }));
  assert.deepEqual(runInterventionsOf({ history }).map(row => row.kind), ['approval-granted', 'approval-rejected',
    'grant-remembered', 'approval-escalated', 'approval-timeout', 'escalation-answer', 'manual-resume', 'manual-plan-edit']);
});

test('unknown events do not swallow the first turn notice or insert raw markup', () => {
  const nodes = mapTranscript([{ seq: 1, type: 'turn/start', data: { turn: 2 } },
    { seq: 2, type: 'future/event' }, { seq: 3, type: 'user/message', data: { source: { kind: 'schedule' } } }]);
  assert.equal(nodes[0].kind, 'notice');
  assert.equal(nodes[0].waking, true);
  assert.match(nodeHtml({ kind: 'unknown', text: '<test>' }), /&lt;test&gt;/);
});
