import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { test } from 'node:test';
import {
  btn, btnGo, input, textarea, select, tabs,
  chip, chipGo, card, emptyBox, screenHead, modal, confirmModal, toast,
} from '../src/ui/kit.js';

test('R-UX-17 kit.btn：四变体词形 + 文案 tr + attrs 透传', () => {
  assert.match(btn('保存', { variant: 'primary' }), /class="btn btn-primary sm"/);
  assert.match(btn('取消', { variant: 'secondary' }), /class="btn btn-secondary sm"/);
  assert.match(btn('删除', { variant: 'ghost' }), /class="btn btn-ghost sm"/);
  assert.match(btn('AI 修文档', { variant: 'chip' }), /class="btn btn-chip sm"/);
  assert.match(btn('发送', { attrs: 'data-x="1"', title: '发送' }), /title="发送" data-x="1"/);
  assert.doesNotMatch(btn('保存'), /style=/, '按钮零 inline style');
});

test('R-UX-17 kit.btnGo：data-go 路由委托在按钮上', () => {
  const html = btnGo('打开', 'doc/Scheme/builtin/default');
  assert.match(html, /data-go="doc\/Scheme\/builtin\/default"/);
  assert.match(html, /class="btn btn-secondary sm"/);
});

test('R-UX-17 kit 控件：input/textarea/select 零 inline style，值一律 esc', () => {
  assert.match(input({ value: 'a"b' }), /value="a&quot;b"/);
  assert.ok(textarea({ value: '<x>' }).includes('&lt;x&gt;</textarea>'), 'textarea 值 esc 且闭合');
  const sel = select({ options: [{ value: 'a', label: '甲' }, { value: 'b', selected: true }] });
  assert.match(sel, /<option value="b" selected>/);
  for (const html of [input({}), textarea({}), sel, tabs([{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }], 'b')]) {
    assert.doesNotMatch(html, /style=/);
  }
  assert.match(tabs([{ id: 'a', label: 'A' }], 'a'), /kit-tab on/);
});

test('R-UX-17 kit 门面导出：chips/modal/toast 经 kit 可达（页面只 import kit）', () => {
  assert.equal(typeof chip, 'function');
  assert.equal(typeof chipGo, 'function');
  assert.equal(typeof card, 'function');
  assert.equal(typeof emptyBox, 'function');
  assert.equal(typeof screenHead, 'function');
  assert.equal(typeof modal, 'function');
  assert.equal(typeof confirmModal, 'function');
  assert.equal(typeof toast, 'function');
});

test('R-UX-17 审计闸：screens inline style= 只剩动态几何白名单（655→10，静态清零）', () => {
  const dir = new URL('../src/screens/', import.meta.url).pathname;
  const ALLOW_DYNAMIC = new Set([
    'workflow-spec.js',   // 画布节点坐标（JS 计算 left/top/width/height）
    'run-trace.js',       // 进度条宽度（百分比运行时算出）
    'run-status.js',      // 状态点颜色（--rnt-* token 注入）
    'workflow-metrics.js',// 甘特 --height/--start/--width CSS 变量注入
    'setup.js',           // 安装进度条宽度
    'chat-links.js',      // 任务卡区间距（条件值）
    'docs-pane.js',       // TOC 动态 outline
    'designdoc-edit.js',  // 状态色动态映射
    'workflow-parts.js',  // 相位链点/边动态 tone
  ]);
  let staticLeft = 0, dynamicLeft = 0;
  for (const f of readdirSync(dir)) {
    if (!f.endsWith('.js')) continue;
    const src = readFileSync(dir + f, 'utf8');
    for (const m of src.matchAll(/style="([^"]*)"/g)) {
      if (ALLOW_DYNAMIC.has(f) || m[1].includes('+')) dynamicLeft += 1;
      else staticLeft += 1;
    }
  }
  assert.equal(staticLeft, 0, `静态 inline style 残留 ${staticLeft} 处——一律走工具类/kx-* 类`);
  assert.ok(dynamicLeft <= 14, `动态定位白名单膨胀：${dynamicLeft} > 14`);
});

test('R-UX-17 拆分闸：screens 超 1000 行=债台账在册，禁止新增（只减不增）', () => {
  const dir = new URL('../src/screens/', import.meta.url).pathname;
  const DEBT = new Set(['objects.js', 'approvals.js', 'workflow-parts.js']); // 2990/2335/1049 行——待拆
  const over = [];
  for (const f of readdirSync(dir)) {
    if (!f.endsWith('.js')) continue;
    const n = readFileSync(dir + f, 'utf8').split('\n').length;
    if (n > 1000) over.push(f);
  }
  for (const f of over) assert.ok(DEBT.has(f), `${f} 超 1000 行且不在债台账——先拆组件再加行`);
  for (const f of DEBT) {
    const n = readFileSync(dir + f, 'utf8').split('\n').length;
    assert.ok(n <= 3100, `${f} 行数 ${n} 超出台账上限 3100——拆分前置不新增`);
  }
});
