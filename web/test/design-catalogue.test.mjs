import assert from 'node:assert/strict';
import test from 'node:test';
import { designCatalogueHtml } from '../src/screens/misc.js';

test('design catalogue shows the document title, summary, declared tag and independent filter tabs', () => {
  const html = designCatalogueHtml({
    items: [{
      repo: 'docs', path: 'systems/example/docs/canary.md', title: 'Canary <release>',
      summary: 'Roll out a small batch first.', scope: 'systems/example', system: 'example',
      tags: ['stage:canary'],
    }],
    scopeCounts: { global: 1, 'systems/example': 1 }, systemCounts: { example: 1 },
    tagCounts: { 'stage:canary': 1 }, count: 2, hasMore: true, nextCursor: 'page-2',
  }, { scope: 'systems/example', tag: 'stage:canary' });
  assert.match(html, /aria-label="作用域"/);
  assert.match(html, /aria-label="系统"/);
  assert.match(html, /scope=systems%2Fexample&amp;tag=stage%3Acanary" aria-current="page"/);
  assert.match(html, /Canary &lt;release&gt;/);
  assert.match(html, /<p>Roll out a small batch first\.<\/p>/);
  assert.match(html, /title="stage:canary"[^>]*>canary<\/a>/);
  assert.match(html, /cursor=page-2/);
});
