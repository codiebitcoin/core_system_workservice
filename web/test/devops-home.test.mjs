// DevOps 首页与 Chat 的导航、数据隔离和会话发送。
import { consoleDom } from './helpers/console-dom.mjs';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  DEVOPS_AGENT, DEVOPS_SCOPE, DEVOPS_HOME_ROUTE,
  parseAgentSpec, knowledgeChipHtml, composerHtml, shellHtml, chatShellHtml, render, renderChat,
  submitDevopsHome,
} from '../src/screens/devops-home.js';

const AGENT_CONTENT = `apiVersion: core/v1
kind: Agent
metadata: {name: devops-core-agent, scope: global}
spec:
  runtime: dsh
  defaultProvider: openai-default
  globalRuleRefs: [rule/rule_eng, rule/rule_ux]
  refs: [Workflow/builtin-devops-core, systems/devops/docs/sre-metrics.md]
  docsPolicy:
    read:
      - devops/**
    onDemand: true
  eventScopes: [devops]
  defaultTasks:
    - 这台机器现在有没有事？
    - 磁盘快满了怎么处置？
`;

function agentRes(content = AGENT_CONTENT) {
  return { ok: true, status: 200, data: { content } };
}

function fakeEl(boxes = {}) {
  const map = {
    '[data-dv-text]': { value: '', addEventListener: () => {}, focus: () => {} },
    '[data-dv-send]': { disabled: false, addEventListener: () => {} },
    '[data-dv-note]': { textContent: '' },
    ...boxes,
  };
  return {
    innerHTML: '',
    querySelector: (sel) => map[sel] || null,
    addEventListener: () => {},
    contains: () => true,
  };
}

/* ---------- 身份与入口 ---------- */

test('身份三处同名同源：路由词 / agent / scope', () => {
  assert.equal(DEVOPS_HOME_ROUTE, 'devops-home');
  assert.equal(DEVOPS_AGENT, 'devops-core-agent');
  assert.equal(DEVOPS_SCOPE, 'devops');
});

test('首页集中展示运行信息，Chat 独占输入框、附件、示例和知识提示', () => {
  const home = shellHtml();
  assert.match(home, /data-dv-facts/);
  assert.match(home, /data-dv-runs/);
  assert.doesNotMatch(home, /data-dv-(box|sample|kb|text|send|wf-entry)|data-chat-file|dv-entry/);
  assert.equal(home.match(/href="#\/dev-overview"/g)?.length, 1);
  const chat = chatShellHtml();
  assert.doesNotMatch(chat, /data-dv-(facts|runs)|dev-overview/);
  for (const key of ['data-dv-text', 'data-dv-send', 'data-dv-kb-slot', 'data-chat-file-add', 'data-chat-file-link']) {
    assert.equal(chat.split(key).length - 1, 1, key);
  }
  assert.equal(chat.match(/data-dv-sample=/g)?.length, 3);
  for (const html of [home, chat]) {
    for (const route of ['devops-home', 'devops-home/chat', 'devops-sre', 'metrics/workflows', 'magpie-metric']) {
      assert.equal(html.split('data-go="' + route + '"').length - 1, 1, route);
    }
    assert.equal(html.match(/aria-selected="true"/g)?.length, 1);
  }
  assert.match(chat, /aria-selected="true" data-devops-tab="devops-home\/chat"/);
});

test('切换栏目分开取数，晚到的 Agent 配置只更新示例和知识提示', async (t) => {
  const { app } = consoleDom(t);
  const paths = [];
  let resolve;
  const ctx = { api: { request: (path) => {
    paths.push(path);
    if (path.includes('/Agent/')) return new Promise((done) => { resolve = done; });
    return { ok: true, data: { runs: [{ workflow: 'devops-respond', run: 12, status: 'converged' }] } };
  } } };
  await render(app, ctx);
  assert.ok(paths.includes('v1/host-metrics'));
  assert.ok(!paths.some((path) => path.includes('/Agent/')));
  assert.ok(app.querySelector('[data-dv-wf-row]'));
  paths.length = 0;
  const loading = renderChat(app, ctx);
  assert.deepEqual(paths, ['v1/objects/Agent/devops-core-agent?scope=global']);
  const input = app.querySelector('[data-dv-text]');
  input.value = '输入中的问题';
  resolve(agentRes());
  await loading;
  assert.equal(app.querySelector('[data-dv-text]').value, '输入中的问题');
  assert.equal(app.querySelectorAll('[data-dv-sample]').length, 2);
  app.querySelector('[data-dv-sample]').click();
  assert.equal(input.value, '这台机器现在有没有事？');
  assert.ok(app.querySelector('[data-dv-kb="ok"]'));
});

test('快速切换后，旧请求不会覆盖新一轮 Chat 的示例或状态', async (t) => {
  const { app } = consoleDom(t);
  let resolve;
  const pending = renderChat(app, { api: { request: () => new Promise((done) => { resolve = done; }) } });
  await renderChat(app, { api: { request: async () => ({ ok: false }) } });
  resolve(agentRes());
  await pending;
  assert.ok(app.querySelector('[data-dv-kb="absent"]'));
  assert.equal(app.querySelectorAll('[data-dv-sample]').length, 3);
  assert.equal(composerHtml(['A', 'A', 'B']).match(/data-dv-sample=/g)?.length, 2);
});

/* ---------- 知识内核（Agent 声明的投影） ---------- */

test('parseAgentSpec：flow/block 两种列表都认，refs 拆成流程与文档', () => {
  const spec = parseAgentSpec(agentRes().data);
  assert.deepEqual(spec.rules, ['rule/rule_eng', 'rule/rule_ux']);
  assert.deepEqual(spec.workflows, ['Workflow/builtin-devops-core'], 'Workflow/ 前缀=流程');
  assert.deepEqual(spec.docs, ['systems/devops/docs/sre-metrics.md', 'devops/**'], 'refs 其余 + docsPolicy.read 都是文档');
  assert.deepEqual(spec.events, ['devops']);
  assert.equal(spec.tasks.length, 2, '块式列表识别');
});

test('知识内核条：ok 显示四类锚计数；声明缺席/为空各自显式提示', () => {
  const ok = knowledgeChipHtml(agentRes());
  assert.match(ok, /data-dv-kb="ok"/);
  assert.match(ok, /devops-core-agent/);
  assert.match(ok, /流程 1 · 规则 2 · 文档 2 · 事件域 1/);
  assert.match(ok, /Workflow\/builtin-devops-core/);

  const absent = knowledgeChipHtml({ ok: false, status: 404, error: 'not found' });
  assert.match(absent, /data-dv-kb="absent"/);
  assert.match(absent, /知识内核未接入/);
  assert.match(absent, /按普通模式回答/, '不假装已注入');

  const empty = knowledgeChipHtml(agentRes('spec:\n  runtime: dsh\n'));
  assert.match(empty, /data-dv-kb="empty"/);
  assert.match(empty, /知识内核为空/);
});

/* ---------- scheme 调用：建会话必须带 agent+scope ---------- */

test('发送中重复点击只建一次会话，离开 Chat 后收到回执不抢回导航', async (t) => {
  const { app, window } = consoleDom(t);
  const controller = new AbortController();
  const routes = [];
  let created = 0;
  let finish;
  window.__CC = { chatFaces: {
    sessions: async () => ({ status: 200, data: {} }),
    create: async () => { created++; return { status: 200, data: { sessionId: 'devops-1' } }; },
    send: () => new Promise((done) => { finish = done; }),
  } };
  const ctx = { signal: controller.signal, go: (path) => routes.push(path), api: { request: () => agentRes() } };
  await renderChat(app, ctx);
  const chat = app.querySelector('.dv-chat');
  chat.querySelector('[data-dv-text]').value = '检查磁盘';
  const pending = submitDevopsHome(chat, ctx);
  chat.querySelector('[data-dv-send]').click();
  await Promise.resolve();
  assert.equal(created, 1);
  controller.abort();
  finish({ status: 200 });
  assert.equal(await pending, true);
  assert.deepEqual(routes, []);
});

test('发送=scheme 调用：create 带 {agent,scope} → send → 进会话屏', async () => {
  const prev = globalThis.window;
  const calls = { create: [], send: [] };
  globalThis.window = {
    __CC: {
      chatFaces: {
        sessions: async () => ({ status: 200, data: { items: [] } }),
        create: async (extra) => { calls.create.push(extra); return { status: 200, data: { sessionId: 'sc-1' } }; },
        send: async (sid, text) => { calls.send.push([sid, text]); return { status: 200, data: { ok: true } }; },
      },
    },
  };
  try {
    const el = fakeEl({ '[data-dv-text]': { value: '这台机器现在有没有事？', addEventListener: () => {}, focus: () => {} } });
    let went = '';
    const okRes = await submitDevopsHome(el, { go: (p) => { went = p; } });
    assert.equal(okRes, true);
    assert.deepEqual(calls.create, [{ agent: 'devops-core-agent', scope: 'devops' }], '建会话必须带 agent+scope');
    assert.deepEqual(calls.send, [['sc-1', '这台机器现在有没有事？']]);
    assert.equal(went, 'session/sc-1', '进会话屏（与主首页同一通路）');
  } finally {
    if (prev === undefined) delete globalThis.window; else globalThis.window = prev;
  }
});

test('空消息不发；创建失败显式形态（不静默）', async () => {
  const prev = globalThis.window;
  let created = 0;
  globalThis.window = {
    __CC: { chatFaces: { sessions: async () => ({ status: 200, data: {} }), create: async () => { created += 1; return { status: 500, data: {} }; }, send: async () => ({ status: 200, data: {} }) } },
  };
  try {
    const el = fakeEl();
    assert.equal(await submitDevopsHome(el, { go: () => {} }), false, '空消息直接返回 false');
    assert.equal(created, 0, '空消息不建会话');
    const el2 = fakeEl({ '[data-dv-text]': { value: '在吗', addEventListener: () => {}, focus: () => {} } });
    assert.equal(await submitDevopsHome(el2, { go: () => {} }), false);
    assert.match(el2.querySelector('[data-dv-note]').textContent, /新会话创建失败/);
  } finally {
    if (prev === undefined) delete globalThis.window; else globalThis.window = prev;
  }
});
