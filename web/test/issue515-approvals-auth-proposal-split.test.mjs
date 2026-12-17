/* issue515-approvals-auth-proposal-split.test.mjs —— #515 已决记录按「授权[auth]/提案[proposal]」
 * 分型分列验收：
 * ① authLedgerRowsOf：GET /v1/authorizations grants → 授权 ledger 行投影（auth 标记/granted/字段随行；
 *   缺席=空集不假造）；
 * ② 授权行三分量（ledgerJudgementOf）：谁（grantedBy）→要什么（action）→结果（状态+有效期/永久）；
 * ③ 授权行详情全字段（ledgerDetailFields）：授权键/申请主体/system·scope/workflow/session/有效期；
 * ④ 词分型不混排：ledgerWordFilterRows 授权词只命中 auth 行，提案词不吞授权行；
 * ⑤ 已决提案详情挂 diff 注水槽（data-ap-ledger-pdiff）+ 复用 #379 读法（源面断言）。 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { setLocale } from '../src/core/i18n.js';

setLocale('zh');
const WEB = fileURLToPath(new URL('../', import.meta.url));
const src = (p) => readFileSync(WEB + p, 'utf8');

test('#515 authLedgerRowsOf：授权账行投影（缺席=空集）', async () => {
  const m = await import('../src/screens/approvals.js');
  assert.deepEqual(m.authLedgerRowsOf(null), [], '读面缺口=空集，不假造');
  assert.deepEqual(m.authLedgerRowsOf({}), []);
  const rows = m.authLedgerRowsOf({
    grants: [{
      workflow: 'Workflow/global/dev-loop', scope: 'global', action: 'approve',
      grantedBy: 'agent/devops', grantedAt: '2026-12-17T08:00:00Z',
      expiresAt: '2026-12-18T08:00:00Z', status: 'recorded', session: 'session/abc', system: 'devops',
    }],
  });
  assert.equal(rows.length, 1);
  const r = rows[0];
  assert.equal(r.auth, true, '词形标记在册（ledgerWordOf → 授权）');
  assert.equal(r.decision, 'granted');
  assert.equal(r.workflow, 'Workflow/global/dev-loop');
  assert.equal(r.action, 'approve');
  assert.equal(r.session, 'session/abc', '因为哪个 session——溯源随行');
  assert.equal(r.judgedBy, 'agent/devops', '谁申请的——主体随行');
  assert.equal(r.system, 'devops');
  assert.equal(r.expiresAt, '2026-12-18T08:00:00Z');
});

test('#515 授权行三分量：谁→要什么→结果（状态+有效期/永久词形）', async () => {
  const m = await import('../src/screens/approvals.js');
  const jd = m.ledgerJudgementOf({
    auth: true, workflow: 'Workflow/global/dev-loop', scope: 'global', action: 'workflow:approve',
    grantedBy: 'agent/devops', system: 'devops', status: 'recorded', expiresAt: '', session: 'session/abc',
  });
  assert.match(jd.topic, /授权·dev-loop/);
  assert.equal(jd.what, 'workflow:approve');
  assert.match(jd.result, /永久/, '零值 expiresAt=永久词形（不冒充长窗）');
  assert.match(jd.obj, /^Workflow\/global\/dev-loop$/);
  const jdExp = m.ledgerJudgementOf({
    auth: true, workflow: 'global/wf2', scope: 'systems/devops', action: 'ops', system: 'devops',
    status: 'expired', expiresAt: '2026-12-18T08:00:00Z',
  });
  assert.match(jdExp.result, /已过期/);
  assert.match(jdExp.result, /2026-12-18/, '到期时刻回显');
});

test('#515 授权行详情全字段（键/主体/scope/workflow/session/有效期）', async () => {
  const m = await import('../src/screens/approvals.js');
  const fields = m.ledgerDetailFields({
    auth: true, workflow: 'Workflow/global/dev-loop', action: 'approve', grantedBy: 'agent/devops',
    system: 'devops', scope: 'global', grantedAt: '2026-12-17T08:00:00Z', expiresAt: '', status: 'recorded',
    session: 'session/abc',
  });
  const map = new Map(fields);
  assert.match(map.get('授权键'), /dev-loop × approve/);
  assert.equal(map.get('申请主体'), 'agent/devops');
  assert.match(map.get('system / scope'), /devops/);
  assert.equal(map.get('因为 session'), 'session/abc', 'session 溯源字段在册');
  const noSession = m.ledgerDetailFields({ auth: true, workflow: 'global/w', action: 'a' });
  assert.match(new Map(noSession).get('因为 session'), /未声明/, '缺席=诚实注记不编造');
});

test('#515 词分型不混排：授权词只命中 auth 行；提案词不吞授权行', async () => {
  const m = await import('../src/screens/approvals.js');
  const rows = [
    { auth: true, workflow: 'global/wf1' },
    { auth: true, workflow: 'global/wf2' },
    { obj: 'Proposal/global/p1' },
    { obj: 'Task/global/t1' },
  ];
  assert.equal(m.ledgerWordFilterRows(rows, '授权').length, 2);
  assert.equal(m.ledgerWordFilterRows(rows, '提案').length, 1);
  assert.equal(m.ledgerWordFilterRows(rows, '提案')[0].obj, 'Proposal/global/p1');
  assert.equal(m.ledgerWordFilterRows(rows, '授权')[0].workflow, 'global/wf1');
});

test('#515 已决提案详情挂 diff 注水槽 + 授权账并行读面（源面断言）', () => {
  const ap = src('src/screens/approvals.js');
  assert.match(ap, /data-ap-ledger-pdiff=/, '已决提案 diff 槽在册');
  assert.match(ap, /hydrateLedgerProposalDiff/, 'diff 注水函数在册');
  assert.match(ap, /hydrateProposalDiff\(ctx, \{ proposal: p \}/, '复用 #379 同一读法（零第二口径）');
  assert.match(ap, /ctx\.api\.authorizations\(\)/, '授权账 GET 读面已挂（并行现读）');
  assert.match(ap, /authLedgerRowsOf\(ar && ar\.ok \? ar\.data : null\)/, '读面缺口=空集降级');
  const api = src('src/core/api.js');
  assert.match(api, /authorizations: \(\) => request\('v1\/authorizations'\)/, 'api 读面在册');
});
