import { test } from 'node:test';
import assert from 'node:assert/strict';
import { Window } from 'happy-dom';
import { render } from '../src/screens/approval-detail.js';
import { proposalReviewHtml } from '../src/screens/proposal-review.js';

const spec = {
  title: 'Review the reporting contract', summary: 'Check the following requirements.',
  acceptance: ['Track events', 'Check coverage', 'Confirm batch', 'Keep the last revision'],
  impact: 'Clients use the published version. '.repeat(6) + 'Implementation needs a separate decision.',
  landing: { ref: 'DesignDoc/example/docs/reports.md' }, status: 'submitted',
};
const nextPaint = () => new Promise(resolve => setImmediate(resolve));
function view(rows, load) {
  const window = new Window();
  const el = window.document.createElement('main');
  window.document.body.append(el);
  const ctx = {
    params: { id: 'proposal|reports|contract' }, go() {},
    store: { proposals: () => rows, drafts: () => [], runs: () => [], events: () => [], objects: () => [] },
    api: { proposal: load },
  };
  return { el, ctx };
}

test('direct approval reads the exact scoped record even when absent or summarized in the snapshot', async () => {
  const record = { name: 'contract', scope: 'reports', spec, content: JSON.stringify({ kind: 'Proposal', spec }) };
  for (const rows of [[], [{ name: 'contract', scope: 'reports', status: 'submitted', summary: 'List excerpt' }]]) {
    const calls = [];
    const { el, ctx } = view(rows, async (name, scope) => {
      calls.push([scope, name]);
      return { ok: true, data: record };
    });
    render(el, ctx);
    assert.equal(el.querySelector('[data-ap-prop]'), null);
    await nextPaint();
    assert.deepEqual(calls, [['reports', 'contract']]);
    assert.deepEqual([...el.querySelectorAll('ol li')].map(li => li.textContent), spec.acceptance);
    assert.ok(el.textContent.includes(spec.impact));
    assert.ok(el.querySelector('a[href="#/designdoc/example/docs%2Freports.md"]'));
    assert.equal(el.querySelectorAll('[data-ap-prop]').length, 2);
    assert.doesNotMatch(el.textContent, /"spec"|List excerpt|diff/);
  }
});

test('terminal proposals show their actual status and an old response cannot replace a newer view', async () => {
  let complete;
  const { el, ctx } = view([], () => new Promise(resolve => { complete = resolve; }));
  render(el, ctx);
  await nextPaint();
  ctx.params.id = 'proposal|other|contract';
  ctx.api.proposal = async () => ({ ok: true, data: { scope: 'other', name: 'contract', spec: { ...spec, status: 'landed' } } });
  render(el, ctx);
  await nextPaint();
  complete({ ok: true, data: { scope: 'reports', name: 'contract', spec } });
  await nextPaint();
  assert.match(el.textContent, /已落地/);
  assert.equal(el.querySelector('[data-ap-prop]'), null);
});

test('YAML declarations show requirements, Markdown bodies retain their paragraphs, and values stay escaped', () => {
  const declaration = 'kind: Proposal\nspec:\n  summary: Review this\n  acceptance: [a, b]\n';
  for (const content of [declaration, '---\n' + declaration + '---\nWritten body']) {
    const html = proposalReviewHtml({ content });
    assert.doesNotMatch(html, /kind: Proposal|spec:/);
    assert.match(html, /Review this/);
    assert.equal((html.match(/<li /g) || []).length, 2);
    if (content.startsWith('---')) assert.match(html, /Written body/);
  }
  assert.match(proposalReviewHtml({ spec: { acceptance: ['<b>literal</b>'] } }), /&lt;b&gt;literal/);
});

test('a scope mismatch stays non-actionable and retry loads the matching proposal', async () => {
  let scope = 'other';
  const { el, ctx } = view([], async () => ({ ok: true, data: { name: 'contract', scope, spec } }));
  render(el, ctx);
  await nextPaint();
  assert.match(el.textContent, /暂时无法读取提案/);
  assert.equal(el.querySelector('[data-ap-prop]'), null);
  scope = 'reports';
  el.querySelector('button').click();
  await nextPaint();
  assert.equal(el.querySelectorAll('[data-ap-prop]').length, 2);
});
