import test from 'node:test';
import assert from 'node:assert/strict';
import { agentCallerNodes, agentOverviewHtml } from '../src/screens/agent-overview.js';

const agent = { kind: 'Agent', scope: 'global', name: 'ops-agent', rv: 2 };

test('Agent upstream uses actual Workflow node references and their declared rules', () => {
  const nodes = agentCallerNodes(agent, { content: `
spec:
  globalRuleRefs: [rule/shared]
  phases:
    - name: remediate
      agentRef: Agent/global/ops-agent
      connector: connectops-codex
      refRules: [rule/per-node, rule/shared]
    - name: unrelated
      agentRef: Agent/another/ops-agent
      refRules: [rule/unrelated]
` });
  assert.deepEqual(nodes, [{
    name: 'remediate', connector: { kind: 'ConnectorOps', scope: 'global', name: 'connectops-codex' },
    rules: ['rule/shared', 'rule/per-node'],
  }]);
});

test('Agent overview supplies the rule edit action and keeps YAML in a closed disclosure', () => {
  const html = agentOverviewHtml(agent, 'spec:\n  runtime: codex\n', { editable: true }, '', 'objlist');
  assert.match(html, /<h1>ops-agent<\/h1>/);
  assert.match(html, /未绑定规则文档/);
  assert.match(html, /data-agent-edit-rules/);
  assert.match(html, /<details class="agent-declaration"><summary>YAML 声明/);
  assert.doesNotMatch(agentOverviewHtml(agent, '', { editable: false }, '', 'objlist'), /data-agent-edit-rules/);
});
