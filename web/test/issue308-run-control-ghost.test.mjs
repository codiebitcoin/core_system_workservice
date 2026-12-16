import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { workflowNodesHtml } from '../src/screens/workflow-run-detail.js';

test('#308 运行详情在同一绘制中渲染节点产物与控制区', () => {
  const src = readFileSync(new URL('../src/screens/workflows.js', import.meta.url), 'utf8');
  const paint = src.slice(src.indexOf('  function paint()'), src.indexOf('  async function hydrateSection'));
  assert.doesNotMatch(paint, /\bpaintRunControl\s*\(/);
  assert.match(paint, /workflowNodesHtml\(/);
  assert.match(paint, /paintRunControlBox\(\)/);
  const run = { run: 308, phase: 'Executing', status: 'running', nodes: [{ name: 'action', phase: 'Executing' }] };
  const trace = { artifacts: [{ kind: 'PlanDoc', node: 'action', name: 'plan-test', role: 'plan' }] };
  const html = workflowNodesHtml(run, trace, {}, new Map(), { events: () => [] }, '<div data-run-control></div>', '');
  assert.match(html, /data-run-node="action"[\s\S]*plan-test[\s\S]*data-run-control/);
  assert.doesNotMatch(html, /运行级证据/);
});
