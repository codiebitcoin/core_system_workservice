// chat-turntail.test.mjs —— turn/end reason 归一化修复（2026-11-28：会话账 reason=嵌套对象
// {kind:'completed'} 被 naive String() 成 "[object Object]" 恒画「处理失败」——真 completed/aborted
// 形态全错。session-9bc0f53f 实证：后端 completed、UI 处理失败。
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { normalizeTurnReason, turnTailOf, mapTranscript, stepStatusOf } from '../src/screens/chat-nodes.js'

test('normalizeTurnReason：嵌套对象取 kind，字符串直通', () => {
  assert.equal(normalizeTurnReason({ kind: 'completed' }), 'completed')
  assert.equal(normalizeTurnReason({ kind: 'aborted', reason: { kind: 'disposed' } }), 'aborted')
  assert.equal(normalizeTurnReason('interrupted'), 'interrupted')
  assert.equal(normalizeTurnReason(undefined), '')
})

test('turnTailOf：completed=已完成、aborted/disposed=已结束、真错误才=处理失败', () => {
  assert.match(turnTailOf({ kind: 'completed' }, 5000).word, /已完成/)
  assert.equal(turnTailOf({ kind: 'aborted', reason: { kind: 'disposed' } }).word, '已结束')
  assert.equal(turnTailOf('interrupted').word, '已结束')
  assert.equal(turnTailOf('disposed').word, '已结束')
  assert.equal(turnTailOf('max-tokens').cls, 'maxtok')
  assert.equal(turnTailOf({ kind: 'error' }).word, '处理失败')
  assert.equal(turnTailOf('').word, '已完成')
})

test('cached model calls never appear as answers or successful turns', () => {
  const leaked = '<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name="context.find">'
  const events = [
    { seq: 89, type: 'turn/start', data: { turn: 89 } },
    { seq: 90, type: 'user/message', data: { source: { kind: 'user' }, content: [{ type: 'text', text: leaked }] } },
    { seq: 91, type: 'assistant/message', data: { content: [{ type: 'text', text: leaked }] } },
    { seq: 92, type: 'turn/end', data: { turn: 89, reason: 'completed' } },
  ]
  assert.deepEqual(mapTranscript(events.slice(0, 3)).map(n => n.kind), ['user'])
  const nodes = mapTranscript(events)
  assert.equal(nodes[0].text, leaked)
  assert.equal(nodes.length, 2)
  assert.equal(stepStatusOf(nodes), 'failed')
  assert.equal(turnTailOf(nodes[1].reason).word, '工具调用未执行')
  const next = mapTranscript([...events, { seq: 93, type: 'turn/start' },
    { seq: 94, type: 'assistant/message', data: { content: [{ type: 'text', text: '说说 DSML' }] } },
    { seq: 95, type: 'turn/end', data: { reason: 'completed' } }])
  assert.equal(stepStatusOf(next), 'done')
  assert.equal(next.at(-2).text, '说说 DSML')
})

test('server-side failed projection displays a clear explanation even across a cursor', () => {
  const nodes = mapTranscript([{ type: 'turn/end', data: { reason: 'error', code: 'unexecuted_tool_call' } }])
  const tail = turnTailOf(nodes[0].reason)
  assert.equal(tail.cls, 'failed')
  assert.match(tail.hint, /请重试/)
})
