// issue377-nav-typography.test.mjs —— #377 侧栏三层导航视觉规格成体系（CSS 锚断言）：
// 一级组头=大字号+粗体；二级条目=中字号+次粗+一级缩进；三级叶子=小字号+常规+两级缩进；
// 缩进步进统一 --sp-3（12px/级）；级间留白（组头 margin-top）。
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const css = readFileSync(fileURLToPath(new URL('../styles/base.css', import.meta.url)), 'utf8');

test('侧栏分组和子项区分层级，支持键盘与连续浏览', () => {
  assert.match(css, /\.nav-sub-h \{[^}]*font-weight: 650/);
  assert.match(css, /\.side-nav\.l3 \{[^}]*padding: 2px 0 0 12px/);
  assert.match(css, /\.nav-item\.l3 \{[^}]*min-height: 32px/);
  assert.match(css, /nav-item, \.nav-sub-h\):focus-visible/);
});
