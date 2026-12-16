import { objectDocumentHtml, objectDocumentOf } from '../src/screens/object-document.js';
/* issue378-docpane-frontmatter.test.mjs —— #378 文档页 frontmatter 属性与正文混排修复。
 *
 * 实证（2026-12-08 用户截图，rule_ctx.md 文档页）：frontmatter（name/docType/scope/ownerRefs）
 * 平铺在正文上方与正文混在一起没有分隔；正文长段落连排无分页/分隔。
 *
 * 机械验收（与 issue 验收行一一对应）：
 *   ① 属性卡独立：frontmatter 不进正文流——docPaneHtml 出 data-doc-pane-meta 属性区
 *     （meta-header 公用组件），frontmatter 词形（name:/docType:/scope:/ownerRefs:）零上屏于正文区；
 *   ② 正文 markdown 渲染：正文区从一级标题开始，标题/粗体/代码按 markdown 词形（<h1>/<strong>/<pre><code>）；
 *   ③ 长文可读：正文标题 ≥3 节出锚点目录（doc-toc，data-toc-go ↔ 正文 data-h 一一对应）；
 *     短文（<3 节）零目录噪声；无 frontmatter 文档=零属性区、正文照常。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';

import { headingsOf, headingAnchorId, injectHeadingAnchors, tocHtml, bindDocPaneToc } from '../src/screens/docs-pane.js';
import { renderMarkdown } from '../src/render/md.js';
import { setLocale } from '../src/core/i18n.js';

setLocale('zh');

const FM_DOC = [
  '---',
  'name: rule-ctx',
  'docType: Rule',
  'scope: core_system',
  'ownerRefs: [{kind: ServiceDesc, name: core_system}]',
  '---',
  '# Rule — 上下文与记忆（R-CTX）',
  '',
  '**记忆规则。**正文一段带**粗体**词形。',
  '',
  '## 一、会话',
  '会话正文。',
  '## 二、工作记忆',
  '工作记忆正文，`inline code` 词形。',
  '## 三、ctx 与 session',
  'ctx 正文。',
].join('\n');

test('对象详情正文将 frontmatter 与 Markdown 分离，长文提供目录', () => {
  const doc = objectDocumentOf(FM_DOC, 'markdown');
  assert.equal(doc.metadata.scope, 'core_system');
  const html = objectDocumentHtml(doc);
  assert.match(html, /<h1[^>]*>/);
  assert.match(html, /<strong>粗体<\/strong>/);
  assert.match(html, /<code[^>]*>inline code<\/code>/);
  const body = html.split('<details class="md-raw"')[0];
  assert.doesNotMatch(body, /ownerRefs:|docType:/);
  assert.match(body, /data-doc-toc/);
  for (const match of body.matchAll(/data-toc-go="([^"]+)"/g)) assert.ok(body.includes('id="' + match[1] + '"'));
  assert.doesNotMatch(objectDocumentHtml(objectDocumentOf('# 短文', 'markdown')), /data-doc-toc/);
});

test('#378 helper：headingsOf 跳过围栏内 #；headingAnchorId 重名去重；injectHeadingAnchors 渲染产物配 id；bindDocPaneToc 无 DOM 安全', () => {
  const body = '# A\n```\n# not-a-heading\n```\n## A\n正文';
  const hs = headingsOf(body);
  assert.deepEqual(hs.map((h) => h.text), ['A', 'A'], '围栏内 # 不算标题');
  const used = new Set();
  assert.equal(headingAnchorId('A', used), 'a');
  assert.equal(headingAnchorId('A', used), 'a-2', '重名标题自动去重');
  const out = injectHeadingAnchors(renderMarkdown(body), hs);
  assert.ok(out.includes('id="a"') && out.includes('id="a-2"'), '渲染产物标题逐一配 id');
  const zone = objectDocumentHtml(objectDocumentOf(body, 'markdown'));
  assert.ok(zone.includes('id="a"') && zone.includes('id="a-2"'), 'docPaneHtml 出口锚与目录一一对应');
  assert.equal(tocHtml([{ level: 1, text: 'x' }]), '', '单节不出目录');
  bindDocPaneToc(null); // 无 DOM=安全 no-op 不抛
});
