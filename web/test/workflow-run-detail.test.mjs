import assert from 'node:assert/strict';
import { test } from 'node:test';
import { executionSourceText, runSummaryHtml, runSummaryOf, workflowNodesHtml } from '../src/screens/workflow-run-detail.js';
import { detailBodyHtml } from '../src/screens/events.js';

const artifact = (node, name, role, summary, kind = 'NodeResult') =>
  ({ node, name, role, kind, summary: JSON.stringify(summary) });
const run = {
  run: 12,
  status: 'converged',
  eventId: 'evt-fixture',
  nodes: [
    { name: 'inspect', phase: 'Inspecting', nodeExecute: 'NodeExecuteOps/global/inspect' },
    { name: 'plan', phase: 'Planning', unit: 'agent' },
    { name: 'execute', phase: 'Executing', unit: 'agent' },
  ],
  history: [{ from: 'Inspecting', to: 'Planning' }, { from: 'Planning', to: 'Executing' }],
  phase: 'Executing',
};
const events = [{ eventId: 'evt-fixture', type: 'DevOpsIncidentRequested', note: '{"reason":"Unhealthy"}' }];
const artifacts = [
  artifact('inspect', 'inspect:planItem', 'planItem', { observed: { ready: 0, desired: 1 } }),
  artifact('inspect', 'inspect:diff', 'diff', { patch: [{ op: 'test' }] }),
];

test('summary separates a proposed change from a verified rollout', () => {
  const waiting = runSummaryOf({ ...run, status: 'running' }, { events, artifacts }, new Map());
  assert.equal(waiting.problem, '健康探针失败');
  assert.match(waiting.action, /生成.*等待/);
  const verified = artifact('execute', 'execute:result', 'result', {
    verified: true, rolloutConfirmed: true, observed: { ready: 1, desired: 1 },
  });
  const concluded = runSummaryOf(run, { events, artifacts: [...artifacts, verified] }, new Map());
  assert.match(concluded.action, /已应用/);
  assert.match(concluded.verdict, /0\/1 → 1\/1/);
});

test('node view groups a plan doc, event, script revision and exact session at their origin', () => {
  const definitions = [
    ...artifacts,
    { node: 'plan', name: 'plan-fixture', kind: 'PlanDoc', scope: 'team/example', role: 'plan' },
    artifact('inspect', 'inspect:r7', 'source', { name: 'inspect', scope: 'global', revision: 7 }, 'NodeExecutionSource'),
    artifact('execute', 'execute:session', 'session', { sessionId: 'fixture-thread', status: 'failed' }, 'AgentSessionReceipt'),
  ];
  const event = { eventId: 'evt-exact-node', type: 'ExecFailed', node: 'execute', level: 'error', note: '<test error>' };
  const trace = {
    artifacts: definitions,
    events: [...events, event],
    rawSessions: [{ node: 'execute', docName: 'session-fixture', sessionId: 'fixture-thread' }],
  };
  const html = workflowNodesHtml(run, trace, {}, new Map(), { events: () => [] }, '', '');
  const inspect = html.slice(html.indexOf('data-run-node="inspect"'), html.indexOf('data-run-node="plan"'));
  const plan = html.slice(html.indexOf('data-run-node="plan"'), html.indexOf('data-run-node="execute"'));
  const execute = html.slice(html.indexOf('data-run-node="execute"'));
  assert.match(inspect, /Raw script \/ 命令 · r7/);
  assert.match(inspect, /变更补丁/);
  assert.match(plan, /plan-fixture/);
  assert.match(execute, /session-fixture/);
  assert.match(execute, /&quot;status&quot;: &quot;failed&quot;/);
  assert.match(execute, /event\/evt-exact-node/);
  assert.match(execute, /&lt;test error&gt;/);
  assert.equal(html.match(/event\/evt-exact-node/g)?.length, 1);
});

test('source includes the declared raw body or CLI command', () => {
  assert.equal(executionSourceText('spec:\n  implementation:\n    script:\n      body: |\n        printf hello\n'), 'printf hello\n');
  assert.equal(executionSourceText('spec:\n  implementation:\n    cli:\n      command: tool\n      args: ["a b"]\n'), '"tool" "a b"');
});

test('monitor excerpt is readable in both views and escaped as text', () => {
  const event = {
    eventId: 'evt-fixture', source: 'connector', type: 'DevOpsIncidentRequested', dedupKey: 'inner-devops:fixture',
    note: JSON.stringify({ group: { fields: { reason: 'application-error' },
      evidence: { source: 'pod-log', message: 'fixture queue refused <request>' } } }),
  };
  const summary = runSummaryHtml({ ...run, eventId: event.eventId }, { events: [event], artifacts }, new Map());
  assert.match(summary, /应用报错/);
  assert.match(summary, /fixture queue refused &lt;request&gt;/);
  const detail = detailBodyHtml(event, []);
  assert.match(detail, /data-incident-evidence[\s\S]*fixture queue refused &lt;request&gt;/);
});
