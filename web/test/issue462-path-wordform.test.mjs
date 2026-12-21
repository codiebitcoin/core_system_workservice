/* issue462-path-wordform.test.mjs —— #462 审批中心对必败草稿标注「路径形态不合」：
  * ① DesignDoc name 必须是仓内相对 .md 路径（课题标题含 "/" 却非 .md = 坏形态）；
  * ② 非 DesignDoc 稿 name 是普通对象名，不适用路径判据；
  * ③ 待审行/卡片在批准前即出徽标，不再让用户批准后才见裸错误。 */
import { test } from 'node:test';
import assert from 'node:assert/strict';

import { draftPathWordFormBad } from '../src/screens/approvals-model.js';
import { apRowHtml } from '../src/screens/approvals.js';
import { setLocale } from '../src/core/i18n.js';

setLocale('zh');

const TITLE = '全新 shell go 不在 PATH（/usr/local/go/bin/go），go test 前须 export PATH=$PATH';

test('#462 路径形态判据：标题误落 name=坏，合法 .md 路径=好，非 DesignDoc 不适用', () => {
  assert.equal(draftPathWordFormBad({ kind: 'DesignDoc', name: TITLE }), true);
  assert.equal(draftPathWordFormBad({ kind: 'DesignDoc', name: 'rule/rule_ctx.md' }), false);
  assert.equal(draftPathWordFormBad({ kind: 'DesignDoc', name: '/abs/a.md' }), true);
  assert.equal(draftPathWordFormBad({ kind: 'DesignDoc', name: 'a/../b.md' }), true);
  assert.equal(draftPathWordFormBad({ kind: 'Workflow', name: TITLE }), false);
  assert.equal(draftPathWordFormBad(null), false);
});

test('#462 待审行：坏形态草稿标注「路径形态不合」，合法稿不误标', () => {
  const bad = apRowHtml({ kind: 'draft', key: 'draft|DesignDoc|core_design|x', draft: { kind: 'DesignDoc', scope: 'core_design', name: TITLE } });
  assert.match(bad, /路径格式不正确/);
  const good = apRowHtml({ kind: 'draft', key: 'draft|DesignDoc|core_design|y', draft: { kind: 'DesignDoc', scope: 'core_design', name: 'rule/rule_ctx.md' } });
  assert.doesNotMatch(good, /路径格式不正确/);
});
