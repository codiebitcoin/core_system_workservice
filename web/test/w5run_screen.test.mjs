import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const src = readFileSync(new URL('../src/screens/workflows.js', import.meta.url), 'utf8');
const screen = src.slice(src.indexOf('function runScreen'), src.indexOf('export function render'));
const detail = readFileSync(new URL('../src/screens/workflow-run-detail.js', import.meta.url), 'utf8');

test('运行详情用一个节点列表，事件、脚本和会话在节点内展开', () => {
  assert.match(screen, /workflowNodesHtml\(run,/);
  assert.match(detail, /data-run-node=/);
  assert.match(detail, /eventPanel\(e, nKey/);
  assert.match(detail, /data-run-source=/);
  assert.match(detail, /data-run-transcript=/);
  assert.doesNotMatch(screen, /runCanvasHtml|wfNodeDrawerHtml/);
});

test('运行详情用归档事件解释触发，缺少历史节点声明时才读取当前工作流', () => {
  assert.match(screen, /workflowRunTrace\(runNo\)/);
  assert.match(screen, /!run\.nodes\?\.length && !wfDecl/);
  assert.match(screen, /await ctx\.api\.workflows\(\)/);
  assert.match(detail, /data-run-summary/);
  assert.match(detail, /trace\?\.trigger\?\.eventId/);
  assert.match(detail, /尚无节点执行记录/);
});
