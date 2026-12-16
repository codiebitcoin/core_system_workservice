/* h7-report-draft.test.mjs —— H7 附属：L7 报告 clear 区（R-UX-6.4）+ L8 会话草稿卡（session.md §4）。 */

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { draftOfSession, sessionDraftCardHtml } from '../src/screens/misc.js';

test('L8 会话草稿卡：会话锚命中、他人草稿排除、中文小结/去审批', () => {
  const sid = 'session-abc123';
  const mine = { kind: 'Rule', scope: 'global', name: 'r1', fieldManager: 'session:docface:' + sid,
    draft: { present: true, summary: '新增 R-UX-6.4 节', updatedAt: '2026-11-29T08:00:00Z' } };
  const other = { kind: 'Rule', scope: 'global', name: 'r2', fieldManager: 'session:docface:session-zzz',
    draft: { present: true, summary: '别人的改动' } };
  assert.equal(draftOfSession(mine, sid), true);
  assert.equal(draftOfSession(other, sid), false);
  assert.equal(draftOfSession(mine, ''), false, '无会话 id ');

  const html = sessionDraftCardHtml(sid, [mine, other], []);
  assert.ok(html.includes('新增 R-UX-6.4 节'), '中文小结上屏');
  assert.ok(!html.includes('别人的改动'), '他人草稿排除');
  assert.ok(html.includes('去审批'), '可审入口');
  assert.ok(html.includes('看草稿'), '可继续编辑入口');

  const empty = sessionDraftCardHtml(sid, [], []);
  assert.ok(empty.includes('本会话没有待审草稿'));

  const withEdits = sessionDraftCardHtml(sid, [], [
    { path: 'rule/rule_ux.md', draft: { present: true, summary: '会话里改了 UX 条款' } },
  ]);
  assert.ok(withEdits.includes('rule/rule_ux.md') && withEdits.includes('会话里改了 UX 条款'),
    '文档修改留痕的 draft 也进本会话草稿卡');
});
