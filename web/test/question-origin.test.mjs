import { test } from 'node:test';
import assert from 'node:assert/strict';
import { connectorRowsOf, questionDetailHtml, questionRowHtml } from '../src/screens/agent-questions.js';
import { focusQuestionOrigin, questionRunRoute } from '../src/screens/question-origin.js';
import { render } from '../src/screens/misc.js';

function question(overrides = {}) {
  return connectorRowsOf({ items: [{ callId: 'a', run: 33, workflow: 'release', node: 'build', agent: 'worker',
    source: 'provider', agentSessionId: 'worker/A &1', sessionId: 'chat-parent',
    questions: [{ id: 'provider-check', question: '补配权限？' }], ...overrides }] })[0];
}
test('permission question shows exact run, node and worker session apart from chat', () => {
  const row = question();
  assert.equal(questionRunRoute(row, true), 'wf/release/r/33?node=build&agentSession=worker%2FA+%261');
  for (const html of [questionDetailHtml(row), questionRowHtml(row)]) {
    assert.match(html, /#33/);
    assert.match(html, /build/);
    assert.match(html, /worker%2FA/);
    assert.match(html, /session\/chat-parent/);
    assert.doesNotMatch(html, /data-aq-custom/);
  }
  const before = questionDetailHtml(question({ sessionId: '', agentSessionId: '', preflight: true }));
  assert.match(before, /尚未创建 Agent 会话/);
  assert.doesNotMatch(before, /agentSession=/);
});
test('open only the requested attempt in the target node', () => {
  const section = {};
  const target = { dataset: { runNodeToggle: 'build' }, querySelectorAll: () =>
    ['other', 'worker/A &1'].map(id => ({ dataset: {agentSessionId: id}, closest: () => id === 'other' ? null : section })) };
  const shell = {querySelectorAll: () => [target]};
  let opens = 0;
  focusQuestionOrigin(shell, '#/' + questionRunRoute(question(), true), s => {assert.equal(s, section);opens++;});
  assert.ok(target.open && section.open);
  focusQuestionOrigin(shell, '#/wf/release/r/33?node=build&agentSession=old', () => opens++);
  assert.equal(opens, 1);
});
test('scoped inbox proposal route shows full evidence and no raw object', () => {
  const row = { name: 'spec', scope: 'project', status: 'approved', title: 'Target', impact: 'a'.repeat(150)+'end-impact',
    content: '{"apiVersion":"core/v1","spec":{}}', acceptance: ['one','two','three','four','five'] };
  const el = { querySelector: () => null, querySelectorAll: () => [] };
  render(el,{route:'proposal', params:{scope:'project',name:'spec'},store:{proposals:()=>[row,{...row,title:'wrong',scope:'global'}],drafts:()=>[]}});
  assert.match(el.innerHTML, /end-impact/);
  assert.match(el.innerHTML, /five/);
  assert.doesNotMatch(el.innerHTML,/wrong|apiVersion/);
});
