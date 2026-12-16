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

test('R-UX-17 审计闸：screens 源码 inline style= 计数只减不增（基线在册）', () => {
  const dir = new URL('../src/screens/', import.meta.url).pathname;
  let count = 0;
  for (const f of readdirSync(dir)) {
    if (!f.endsWith('.js')) continue;
    const src = readFileSync(dir + f, 'utf8');
    count += (src.match(/style="[^"]*"/g) || []).length;
  }
  const BASELINE = 655; // 2026-12-17 立闸时存量（R-UX-17 逐批清零目标；只许减不许增）
  assert.ok(count <= BASELINE, `inline style= 计数 ${count} 超基线 ${BASELINE}——R-UX-17 禁止新增手写样式`);
});
