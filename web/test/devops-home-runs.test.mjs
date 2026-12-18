// devops-home-runs.test.mjs —— devops 工作台首页「工作流运行」域内内嵌块验收
// （2026-12-04 用户裁决：默认 scope 页面非必要不互跳——devops-home 看 workflow 就地渲染，
//   行点击=区块内展开 run 明细，绝不跳 #/workflows）。
//
// 三个锚：① 域过滤（devops 域 run 显示、core/其他域 run 不显示；workflow 对象
//   scope/labels 声明优先，内置名单只做兜底）；② 行点击就地展开、location.hash 不变；
//   ③ 空态诚实形态。
import { consoleDom } from './helpers/console-dom.mjs';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  DEVOPS_WORKFLOW_FALLBACK, isDevopsWorkflowName, devopsRunsOf, devopsRunsGroups,
  devopsRunsHtml, bindDevopsRuns,
} from '../src/screens/devops-home.js';

/* ---------- 夹具 ---------- */

const RUNS = [
  { workflow: 'devops-patrol', run: 1, status: 'failed', phase: 'deploy', involved: 'Workflow/global/devops-patrol' },
  { workflow: 'devops-patrol', run: 2, status: 'running', phase: 'check' },
  { workflow: 'builtin-devops-core', run: 3, status: 'converged', phase: 'done' },
  { workflow: 'core-system-developer-loop', run: 4, status: 'failed' }, // 非内置名单
  { workflow: 'gh-issue-trigger', run: 5, status: 'running' },          // 非内置名单
];

/* ---------- ① 域过滤 ---------- */

test('域过滤兜底名单：内置 devops workflow 的 run 显示，其余不显示', () => {
  const kept = devopsRunsOf(RUNS, []).map((r) => r.workflow);
  assert.ok(kept.includes('devops-patrol'));
  assert.ok(kept.includes('builtin-devops-core'));
  assert.ok(!kept.includes('core-system-developer-loop'), 'core 域 run 不显示');
  assert.ok(!kept.includes('gh-issue-trigger'), '非 devops 域 run 不显示');
  assert.deepEqual([...DEVOPS_WORKFLOW_FALLBACK],
    ['devops-patrol', 'devops-respond', 'inspection-hang', 'builtin-devops-core']);
});

test('域过滤优先按 workflow 对象声明：scope=devops / labels.domain=devops 算 devops；显式别的域不算', () => {
  const wfs = [
    { name: 'nightly-sync', metadata: { name: 'nightly-sync', scope: 'devops' } },
    { name: 'devops-reports', labels: { domain: 'devops' } },
    { name: 'gh-issue-trigger', metadata: { name: 'gh-issue-trigger', scope: 'global' } }, // 显式非 devops
  ];
  assert.equal(isDevopsWorkflowName('nightly-sync', wfs), true, 'metadata.scope=devops');
  assert.equal(isDevopsWorkflowName('devops-reports', wfs), true, 'labels.domain=devops');
  assert.equal(isDevopsWorkflowName('gh-issue-trigger', wfs), false, '显式 scope=global 不落兜底名单');
  const runs = devopsRunsOf([
    { workflow: 'nightly-sync', run: 1, status: 'running' },
    { workflow: 'gh-issue-trigger', run: 2, status: 'failed' },
  ], wfs);
  assert.deepEqual(runs.map((r) => r.workflow), ['nightly-sync']);
});

test('归组：按 workflow 聚合 run 与失败计数', () => {
  const groups = devopsRunsGroups(RUNS, []);
  const patrol = groups.find((g) => g.workflow === 'devops-patrol');
  assert.equal(patrol.runs.length, 2);
  assert.equal(patrol.failed, 1);
  assert.ok(!groups.some((g) => g.workflow === 'gh-issue-trigger'));
});

/* ---------- ② 内嵌渲染：不跨 scope 路由 ---------- */

test('内嵌块渲染：行内展示 workflow/状态/相位/最近 run/失败计数；唯一跳转出口=显式「查看全部」', () => {
  const html = devopsRunsHtml(RUNS, []);
  assert.match(html, /data-dv-runs-block/);
  assert.match(html, /devops-patrol/);
  assert.match(html, /失败 ×1/);
  assert.match(html, /相位 deploy/);
  assert.match(html, /run #2/, '最近 run 号');
  assert.ok(!/data-go="wf\//.test(html), 'run 行不带 data-go——展开在本区块内完成');
  const all = [...html.matchAll(/data-go="([^"]+)"/g)].map((m) => m[1]);
  assert.deepEqual(all, [], '整块零 data-go；「查看全部」走显式链接');
  assert.match(html, /data-dv-runs-all/);
  assert.match(html, /#\/workflows/, '显式二次跳转仅此一处');
  assert.ok(html.indexOf('core-system-developer-loop') === -1, '非 devops 域 workflow 不渲染');
});

test('点击行内名称或状态就地展开和收起，保留当前路由', (t) => {
  const { app, window } = consoleDom(t);
  app.innerHTML = devopsRunsHtml(RUNS, []);
  bindDevopsRuns(app);
  const row = app.querySelector('button[data-dv-wf-row="devops-patrol"]');
  const detail = app.querySelector('[data-dv-wf-detail="devops-patrol"]');
  const hash = window.location.hash;
  assert.match(row.textContent, /#2.*check.*运行中.*近期失败 ×1/);
  assert.equal(row.getAttribute('aria-expanded'), 'false');
  assert.ok(detail.hidden);
  row.querySelector('b').click();
  assert.equal(detail.hidden, false);
  assert.equal(row.getAttribute('aria-expanded'), 'true');
  assert.ok(app.querySelector('[data-dv-wf-detail="builtin-devops-core"]').hidden);
  row.querySelector('.chip').click();
  assert.ok(detail.hidden);
  assert.equal(row.getAttribute('aria-expanded'), 'false');
  assert.equal(window.location.hash, hash);
});

/* ---------- ③ 空态 ---------- */

test('空态诚实：devops 域无 run 或全被过滤掉时给显式形态', () => {
  assert.match(devopsRunsHtml([], [], true), /暂时无法读取运行记录/);
  const empty = devopsRunsHtml([], []);
  assert.match(empty, /暂无 DevOps 工作流运行记录/);
  const filtered = devopsRunsHtml([{ workflow: 'gh-issue-trigger', run: 1, status: 'failed' }], []);
  assert.match(filtered, /暂无 DevOps 工作流运行记录/, '只有非 devops 域 run 也算空');
  assert.ok(!/gh-issue-trigger/.test(filtered));
});
