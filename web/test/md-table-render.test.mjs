import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFileSync } from 'node:fs';
import { renderMarkdown } from '../src/render/md.js';

test('R-UX-17：转录 markdown 表格走 md-tbl 组件（width:100% 跟随 parent），marked 默认裸表退役', () => {
  const html = renderMarkdown('| 节点 | 说明 |\n| --- | --- |\n| verify | 真实性核对 |');
  assert.match(html, /<table class="md-tbl">/, '表格=md-tbl 组件类（自适应宽度）');
  assert.doesNotMatch(html, /<table>/, '裸 table 退役');
  assert.match(html, /真实性核对/, '单元格文本在场');
});

test('R-UX-17：代码块=md-code-block 卡（自动换行/复制钮），标题=md-h', () => {
  const html = renderMarkdown('# 标题\n\n```python\nprint(1)\n```');
  assert.match(html, /md-code-block/, '代码块卡词形');
  assert.match(html, /自动换行/, '换行钮在场');
  assert.match(html, /md-h1/, '标题 md-h 词形');
});

test('llmpanel：快照行无 </span> 字面泄漏 + tab=kit-tab 词形 + 状态持久化键', async () => {
  const src = readFileSync(new URL('../src/screens/llmpanel.js', import.meta.url), 'utf8');
  assert.match(src, /esc\(tr\('调用快照'\) \+ ' ' \+ list\.length \+ tr\(' 次'\) \+ '：'\) \+ '<\/span>'/, 'span 开闭结构正确');
  assert.ok(!src.includes("'：</span>'"), '</span> 不进 esc 文本');
  assert.match(src, /kitTabs\(/, 'tab 按钮=kit.tabs 组件（R-UX-17 组件入库）');
  assert.match(src, /LLM_PANEL_STATE\.set\(stateKey/, '状态按节点键持久化（事件轮询重渲染不丢 tab）');
});
