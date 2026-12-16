import test from 'node:test';
import assert from 'node:assert/strict';
import { mapTranscript } from '../src/screens/chat-nodes.js';

test('mapTranscript renders assistant/workflow, assistant/task, and assistant/object replies', () => {
  const nodes = mapTranscript([
    { seq: 1, time: 1000, type: 'user/message', data: { source: { kind: 'user' }, content: [{ type: 'text', text: '跑个workflow pool-demo' }] } },
    { seq: 2, time: 1001, type: 'assistant/workflow', data: { content: [{ type: 'text', text: 'workflow 已触发：pool-demo run#13' }], workflow: 'pool-demo', run: 13 } },
    { seq: 3, time: 1002, type: 'assistant/task', data: { content: [{ type: 'text', text: '任务已入队' }] } },
    { seq: 4, time: 1003, type: 'assistant/object', data: { reply: '对象已更新' } },
  ]);
  assert.equal(nodes.length, 4);
  assert.equal(nodes[0].kind, 'user');
  assert.equal(nodes[1].kind, 'assistant');
  assert.equal(nodes[1].text, 'workflow 已触发：pool-demo run#13');
  assert.equal(nodes[2].kind, 'assistant');
  assert.equal(nodes[2].text, '任务已入队');
  assert.equal(nodes[3].kind, 'assistant');
  assert.equal(nodes[3].text, '对象已更新');
});
