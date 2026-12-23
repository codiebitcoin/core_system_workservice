import test from 'node:test';
import assert from 'node:assert/strict';
import { deliveryPreview } from '../src/screens/concepts.js';
import { executionLocationHtml } from '../src/screens/workflow-run-detail.js';

test('preview names the owner, repository, paths, acceptance level, evidence and ops', () => {
  const html = deliveryPreview({ units: [{ name: 'identity', repo: 'platform', writePaths: ['account/'], acceptanceRefs: ['AUTH-01'] }],
    acceptance: { 'AUTH-01': { owner: 'identity', level: 'contract', evidence: ['session-check'] } },
    bindings: { 'Workflow/app/check': { versions: { 'WorkScheme/app/check': 3 }, operations: ['identity#probe'] } },
    digest: 'reviewed', schemeVersions: { 'SystemScheme/app/default': 2 } });
  for (const token of ['identity', 'platform', 'account/', 'AUTH-01', 'contract', 'session-check', 'identity#probe', 'reviewed', 'r3']) assert.ok(html.includes(token), token);
});

test('execution view shows the observed worker and escapes its reported location', () => {
  const html = executionLocationHtml({ plan: 'ChangePlan/app/p', stage: 'verification', attempt: 'try-2', state: 'awaiting-authorization', worker: { pod: '<test>', session: 'sid' } });
  for (const token of ['等待授权', 'ChangePlan/app/p', 'verification', 'try-2', '&lt;test&gt;', 'sid']) assert.ok(html.includes(token), token);
  assert.ok(!html.includes('<test>'));
});
