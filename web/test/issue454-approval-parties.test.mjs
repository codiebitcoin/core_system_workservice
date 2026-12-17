/* issue454-approval-parties.test.mjs —— #454 机械验收（permission.md 规则 9 + 规则 7）：
 * ① 详情页三块前出「申请方 → 裁决方」信息条（裁决方=当前登录主体；缺席=诚实「未见账」）；
 * ② 审批卡（run/escalate/proposal/event/bind/draft）都带申请方标注——谁申请、谁在批；
 * ③ 理由原文（justification/summary/reason）随卡上屏——批准前看得到「为什么申请」；
 * ④ 授权确认=独立分面（data-ap-grant-facet）：申请方/permissionScope/action/记忆键/rv/
 *    justification——不复用审批页 confirm 文案（规则 7 分面）；
 * ⑤ 授权记忆落账：批准成功 → POST /v1/authorizations/grant（键=workflow+action，rv 随行）；
 * ⑥ apply_log 申请方投影三键：subject/fieldManager/reasonRef + policyDecisions/provenance
 *    在 GET /v1/history 投影行内（后端 routes_read.go 同源直投）。 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import {
  currentSubject, adjudicatorHtml, applicantSubjectOf, applicantSourceOf,
  applicantJustificationOf, applicantTextOf, applicantRowOf, applicantLineHtml,
  justificationLineHtml, grantKeyParts, runApprovalTargetHtml,
  grantExpiryText, grantExpiryHtml,
} from '../src/screens/approval-parties.js';
import { itemHtml } from '../src/screens/approvals.js';
import { detailThreeBlocksHtml } from '../src/screens/approval-detail.js';
import { setLocale } from '../src/core/i18n.js';

setLocale('zh');
const WEB = fileURLToPath(new URL('../', import.meta.url));
const src = (p) => readFileSync(WEB + p, 'utf8');

function ctxOf(extra = {}) {
  const store = {
    drafts: () => extra.drafts || [], runs: () => extra.runs || [],
    proposals: () => extra.proposals || [], events: () => extra.events || [],
    objects: () => extra.objects || [], sessions: () => [], tasks: () => [], inbox: () => null,
  };
  return { store, params: extra.params || {}, route: extra.route || 'approvals', go: () => {} };
}

/* ── ① 申请方/裁决方纯函数 ── */

test('申请方回捞：subject/fieldManager/reasonRef 逐字段直投，缺席=空串不编造', () => {
  assert.equal(applicantSubjectOf({ subject: 'friddle' }), 'friddle');
  assert.equal(applicantSubjectOf({ subject: 'anonymous' }), '', '匿名=未登录主体——不算申请方');
  assert.equal(applicantSubjectOf({}), '');
  assert.equal(applicantSourceOf({ fieldManager: 'agent:editor' }), 'agent:editor');
  assert.equal(applicantSourceOf({ source: 'permission' }), 'permission');
  assert.equal(applicantSourceOf({}), '');
  assert.equal(applicantJustificationOf({ justification: '要装依赖必须越界写文件' }), '要装依赖必须越界写文件');
  assert.equal(applicantJustificationOf({ reasonRef: 'console:approve:x' }), 'console:approve:x');
  assert.equal(applicantJustificationOf({}), '');
  assert.equal(applicantTextOf({}), '');
  // 2026-12-17 人话化：机器词形附括号可核对（智能体（agent:editor））。
  assert.equal(applicantTextOf({ subject: 'friddle', fieldManager: 'agent:editor' }), 'friddle (智能体（agent:editor）)');
});

test('申请方行：有据=主体+来源上屏；全缺=「未见账」诚实词形', () => {
  const hit = applicantLineHtml({ subject: 'friddle', fieldManager: 'agent:editor' });
  assert.match(hit, /申请方/);
  assert.match(hit, /friddle/);
  assert.match(hit, /agent:editor/);
  const miss = applicantLineHtml(null);
  assert.match(miss, /未见账/);
  assert.doesNotMatch(miss, /agent:editor/);
});

test('裁决方信息条：申请方 → 当前登录主体（cc.subject 同源；缺席=console-operator 缺省词）', () => {
  assert.equal(currentSubject(), 'console-operator');
  const h = adjudicatorHtml('friddle (agent:editor)');
  assert.match(h, /申请方/);
  assert.match(h, /friddle \(agent:editor\)/);
  assert.match(h, /裁决方/);
  assert.match(h, /console-operator/);
  const hEmpty = adjudicatorHtml('');
  assert.match(hEmpty, /未见账（来源缺席）/);
});

test('理由原文行：justification/summary 随行上屏；缺席=零行不占版面', () => {
  assert.match(justificationLineHtml({ summary: '调整开关' }), /申请理由/);
  assert.match(justificationLineHtml({ summary: '调整开关' }), /调整开关/);
  assert.equal(justificationLineHtml({ summary: '' }), '');
});

test('待批项 → 申请方候选行投影（draft/run/proposal/event/bind 五类在册字段各归其位）', () => {
  assert.equal(applicantRowOf({ kind: 'draft', draft: { fieldManager: 'agent:editor', summary: 's' } }).fieldManager, 'agent:editor');
  assert.equal(applicantRowOf({ kind: 'run', run: { involved: 'Workflow/global/wf', suspendWhy: 'gate' } }).involved, 'Workflow/global/wf');
  assert.equal(applicantRowOf({ kind: 'event', ev: { source: 'permission', involved: 'Role/global/admin' } }).source, 'permission');
  assert.equal(applicantRowOf({ kind: 'bind', bind: { reason: 'needs-friddle' } }).fieldManager, 'judge:bind');
  assert.equal(applicantRowOf({ kind: 'unknown' }), null);
});

/* ── ② 详情页三块 + 审批卡都带申请方/裁决方 ── */

test('详情页三块：申请方→裁决方信息条在「审核什么」之前（规则 9 头部信息条）', () => {
  const it = { kind: 'draft', key: 'k', draft: { kind: 'Workflow', scope: 'global', name: 'wf', fieldManager: 'agent:editor', summary: '调整开关' } };
  const h = detailThreeBlocksHtml(it);
  const parties = h.indexOf('data-ap-parties');
  const blocks = h.indexOf('① 审核什么');
  assert.ok(parties >= 0, '裁决方信息条在场');
  assert.ok(parties < blocks, '信息条位于三块之前（头部）');
  assert.match(h, /裁决方/);
  assert.match(h, /申请方/);
  assert.match(h, /agent:editor/, '来源词形随行');
  assert.match(h, /调整开关/, '理由（summary）随行');
});

test('详情页三块：字段全缺=「未见账」诚实词形，不编造申请方', () => {
  const it = { kind: 'draft', key: 'k', draft: { kind: 'Workflow', scope: 'global', name: 'wf' } };
  const h = detailThreeBlocksHtml(it);
  assert.match(h, /未见账（来源缺席）/);
});

test('审批卡：run 挂起卡带申请方→裁决方信息条', () => {
  const run = { workflow: 'wf-a', run: 12, status: 'suspended', phase: 'AwaitingApproval', involved: 'Workflow/global/wf-a' };
  const html = itemHtml(ctxOf({ runs: [run] }), { kind: 'run', key: 'run|wf-a#12', run }, 0, false, true);
  assert.match(html, /data-ap-parties/);
  assert.match(html, /申请方/);
  assert.match(html, /裁决方/);
});

test('审批卡：escalate 停等卡带申请方→裁决方 + 理由原文', () => {
  const run = {
    workflow: 'wf-b', run: 9, status: 'suspended', phase: 'Paused', suspendWhy: 'escalate',
    involved: 'Workflow/global/wf-b', history: [{ on: 'escalate', note: 'sandbox 写面越界，需人放行' }],
  };
  const html = itemHtml(ctxOf({ runs: [run] }), { kind: 'run', key: 'run|wf-b#9', run }, 0, false, true);
  assert.match(html, /data-ap-parties/);
  assert.match(html, /申请方/);
  assert.match(html, /裁决方/);
  assert.match(html, /需人放行/, '理由（escalate note）随行上屏');
});

test('审批卡：proposal/event/bind/draft 卡都带申请方→裁决方标注', () => {
  const prop = { name: 'p1', scope: 'global', status: 'submitted', title: 't', summary: 's', fieldManager: 'agent:planner' };
  const propHtml = itemHtml(ctxOf({ proposals: [prop] }), { kind: 'proposal', key: 'proposal|global|p1', proposal: prop }, 0, false, true);
  assert.match(propHtml, /data-ap-parties/);

  const ev = { id: 'ev1', type: 'ApprovalNeeded', involved: 'Workflow/global/wf-c', level: 'warn', source: 'permission', summary: 'Role 写被拒' };
  const evHtml = itemHtml(ctxOf({ events: [ev] }), { kind: 'event', key: 'ev|ev1', ev }, 0, false, true);
  assert.match(evHtml, /data-ap-parties/);
  assert.match(evHtml, /权限申请/, '事件 source=人话词形（2026-12-17）；机器词形附括号可核对');
  assert.match(evHtml, /permission/, '原词随括号可核对');

  const bindIt = { kind: 'bind', key: 'bind|plan-run1|454', bind: { plan: 'plan-run1', issue: '454', reason: 'needs-friddle 判一下' } };
  const bindHtml = itemHtml(ctxOf(), bindIt, 0, false, true);
  assert.match(bindHtml, /data-ap-parties/);
  assert.match(bindHtml, /judge:bind/, 'bind 申请方=judge:bind');

  const draft = { kind: 'Workflow', scope: 'global', name: 'wf-d', fieldManager: 'agent:editor', summary: '改闸' };
  const draftHtml = itemHtml(ctxOf({ drafts: [draft] }), { kind: 'draft', key: 'draft|Workflow|global|wf-d', draft }, 0, false, true);
  assert.match(draftHtml, /data-ap-parties/);
});

/* ── ③ 授权独立分面（规则 7）── */

test('授权键拆词：scope/action 复合键按尾斜杠分半', () => {
  assert.deepEqual(grantKeyParts('Workflow/global/wf-a/approve'), { scope: 'Workflow/global/wf-a', action: 'approve' });
  assert.deepEqual(grantKeyParts('write'), { scope: '', action: 'write' });
  assert.deepEqual(grantKeyParts(''), { scope: '', action: '' });
});

test('运行审批确认展示工作流、运行编号、System、Scope 和申请方', () => {
  const h = runApprovalTargetHtml('Workflow/systems/core/instances/inner/wf-a', 7, true, {
    subject: 'agent/dev-1', source: 'agent', justification: '执行暂停待处理',
  });
  assert.match(h, /data-run-approval-target/);
  assert.match(h, /agent\/dev-1/);
  assert.match(h, /wf-a/);
  assert.match(h, /#7/);
  assert.match(h, /System.+core/);
  assert.match(h, /Scope.+systems\/core\/instances\/inner/);
  assert.match(h, /升级暂停点恢复/);
  assert.doesNotMatch(h, /授权记忆|免弹窗/);
});

test('运行批准只提交本次判定，不从浏览器写授权记忆', () => {
  const source = src('src/screens/approvals.js');
  const body = source.slice(source.indexOf('async function pubGateDecision'), source.indexOf('async function proposalDecisionApply'));
  assert.match(body, /runApprovalTargetHtml\(/);
  assert.match(body, /await ctx.api.eventPub/);
  assert.match(body, /已提交本次恢复批准/);
  assert.doesNotMatch(body, /authGrant|grantMemory|免弹窗/);
});

test('接线：详情页带申请方深捞（apply_log subject 列回捞）', () => {
  const det = src('src/screens/approval-detail.js');
  assert.match(det, /hydrateApprovalDetail/);
  assert.match(src('src/screens/approvals.js'), /resolveApprovalApplicant/);
});

test('后端投影：GET /v1/history 行带 subject/fieldManager/reasonRef/policyDecisions/provenance（#454 申请方回捞数据面）', () => {
  const rr = src('../internal/apiserver/routes_read.go');
  assert.match(rr, /"policyDecisions":\s*a\.PolicyDecisions/);
  assert.match(rr, /"provenance":\s*a\.Provenance/);
  assert.match(rr, /"subject":\s*a\.Subject/);
  assert.match(rr, /"reasonRef":\s*a\.ReasonRef/);
});

/* ── #457 审批有效期三态展示（permission.md 规则 6/7）── */

test('授权有效期三态：永久/一批一效/时长窗还剩多久/已过期/缺席', () => {
  const now = Date.parse('2026-12-10T00:00:00Z');
  assert.match(grantExpiryText({ grantTtl: -1 }, now), /永久/);
  assert.match(grantExpiryText({ grantTtl: 0 }, now), /一批一效/);
  const future = new Date(now + 2 * 3600 * 1000).toISOString();
  assert.match(grantExpiryText({ grantTtl: 86400, expiresAt: future }, now), /还剩 2 小时/);
  const past = new Date(now - 1000).toISOString();
  assert.match(grantExpiryText({ grantTtl: 60, expiresAt: past }, now), /已过期/);
  assert.match(grantExpiryText({ grantTtl: 3600 }, now), /3600 秒/);
  assert.equal(grantExpiryText({}, now), '', '授权行无 grantTtl 字段=不编造有效期');
  assert.equal(grantExpiryHtml({}, now), '');
  assert.match(grantExpiryHtml({ grantTtl: -1 }, now), /data-ap-grant-expiry/);
});

test('resolves the exact trigger for a run approval outside the current event window', async () => {
  const { resolveApprovalApplicant, applicantLineHtml } = await import('../src/screens/approval-parties.js');
  const row = await resolveApprovalApplicant({
    workflowRunTrace: async () => ({ data: { trigger: { eventId: 'evt-source' }, events: [
      { eventId: 'evt-later', source: 'agent' },
    ] } }),
    event: async (id) => ({ data: { event: { eventId: id, actor: 'submitter', source: 'apply' } } }),
  }, { kind: 'run', run: { run: 12 } });
  assert.equal(row.subject, 'submitter');
  assert.equal(row.source, 'apply');
  assert.match(applicantLineHtml(row), /event\/evt-source/);
});
