import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readRunBugDoc, runBugDocHtml, collectorFinding } from '../src/screens/workflow-bug-doc.js';
import { runSummaryHtml } from '../src/screens/workflow-run-detail.js';

function sample() {
  const run = { run: 415, status: 'failed', eventId: 'evt-41', workflow: 'monitor', workflowScope: 'qa',
    dedupKey: 'collector:abc:90', failureReason: 'adapter unavailable' };
  const finding = { service: 'alpha', namespace: 'lab', environment: 'staging', count: 2, rule: 'database' };
  const ticket = 'INC-abc';
  const event = { eventId: run.eventId, source: 'connector', dedupKey: run.dedupKey,
    note: JSON.stringify({ kind: 'Collector', ticket, finding }) };
  const spec = { ...finding, runId: run.run, eventId: run.eventId, sourceRef: run.dedupKey, ticket,
    workflowRef: 'Workflow/qa/monitor', error: 'duplicate key', summary: 'one write', frame: 'store.go:77' };
  const data = { kind: 'Doc', name: 'bug-run415', scope: 'qa' };
  const api = { object: async (kind, scope, name) => ({ ok: true, data: { ...data, content:
    '---\nkindType: BugDoc\nscope: qa\nname: bug-run415\ntitle: investigation\nspec: ' +
    JSON.stringify(spec) + '\n---\n## Diagnosis\n\nOnly metadata was read.' } }) };
  return { api, trace: { run, events: [event] }, spec };
}

test('a diagnosis explains the business error and preserves the execution failure', async () => {
  const {api, trace} = sample();
  trace.bugDoc = await readRunBugDoc(api, trace);
  assert.equal(trace.bugDoc.frame, 'store.go:77');
  const summary = runSummaryHtml(trace.run, trace, new Map());
  assert.match(summary, /staging\/lab\/alpha/);
  assert.match(summary, /duplicate key/);
  assert.match(summary, /adapter unavailable/);
  assert.match(runBugDocHtml(trace.bugDoc), /Only metadata was read/);
  assert.equal(trace.run.status, 'failed');
});

test('only the same run, event, service and ticket can supply the diagnosis', async () => {
  for (const k of ['eventId','runId','sourceRef','ticket','workflowRef','service','namespace','environment']) {
    const {api, trace, spec} = sample();
    spec[k] = 'another';
    assert.equal(await readRunBugDoc(api, trace), null, k);
  }
  const {trace} = sample();
  for (const object of [async () => ({ok:false}), async () => { throw Error('denied'); }]) {
    assert.equal(await readRunBugDoc({object},trace), null);
    assert.match(runSummaryHtml(trace.run, trace, new Map()), /database/);
  }
  trace.events[0].source = 'manual';
  assert.equal(collectorFinding(trace.run, trace.events[0]), null);
  trace.events[0].source = 'connector';
  trace.run.dedupKey = 'collector:other';
  assert.equal(collectorFinding(trace.run, trace.events[0]), null);
});
