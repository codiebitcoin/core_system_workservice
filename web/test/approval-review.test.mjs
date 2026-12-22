import test from 'node:test';
import assert from 'node:assert/strict';
import { reviewForRun, reviewHtml } from '../src/screens/approval-review.js';
import { detailThreeBlocksHtml } from '../src/screens/approval-detail.js';
import { apHumanTitleOf } from '../src/screens/approvals.js';
import { setLocale } from '../src/core/i18n.js';

setLocale('zh');
const approvalReview = {
  run: 8, workflow:'team/check', trigger:'Incident', target:'east / apps / orders', action:'编写操作说明',
  evidence:'连接超时 × 4', ticket:'INC-abc', advice:'对照上游请求和失败率', risk:'可能导致重复请求',
  scope:'不修改服务', approveWhen:'仍有超时', rejectWhen:'已恢复且已有文档', after:'只生成草稿',
  executor:'Agent/global/writer', rejected:'结束本次运行', complete:true,
};
const run = {run:8, workflow:'check', status:'suspended', phase:'AwaitingApproval', approvalReview};
test('approval review identifies the action separately from the incident', () => {
  const item = {kind:'run', run, key:'run|check#8'};
  const title = apHumanTitleOf(item);
  assert.match(title,/编写操作说明.*orders/);
  const body = detailThreeBlocksHtml(item);
  for (const html of [body,reviewHtml(reviewForRun(run))]) {
    for (const key of ['action','advice','scope','target','risk','approveWhen','rejectWhen','after','rejected','evidence','executor','trigger']) {
      assert.ok(html.includes(approvalReview[key]), key);
    }
    assert.ok(!html.includes('继续还是终止'));
  }
});
test('stale or mismatched decisions are excluded and untrusted markup stays inert', () => {
  for(const patch of [{run:9},{workflow:'other'},{phase:'Running'},{status:'converged'}]){
    assert.equal(reviewForRun({...run,...patch}),null);
  }
  const text=reviewHtml({...approvalReview, advice:'<img src=x>',complete:false});
  assert.doesNotMatch(text,/<img|建议批准/);
  assert.match(text,/&lt;img|&#60;img/);
  assert.match(text,/审批依据不完整/);
});
