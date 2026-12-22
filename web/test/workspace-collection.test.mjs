import { test } from 'node:test';
import assert from 'node:assert/strict';
import { consoleDom } from './helpers/console-dom.mjs';
import { render } from '../src/screens/tasks.js';
import { editPaneButtonsHtml, wireEditPanes } from '../src/screens/chat-apply.js';
import { designRelations, designRefRoute, relationGroupsHtml } from '../src/screens/design-relations.js';
import { designCatalogueHtml } from '../src/screens/misc.js';
import { dispatchUrl } from '../src/screens/ticket-loop.js';
import { noticeHtml } from '../src/screens/personal-notices.js';

test('任务中心区分状态分组与侧栏，行操作独立于任务详情链接', (t) => {
  const { app } = consoleDom(t);
  render(app, { store: {
    tasks: () => [{ scope: 'global', name: 'demo', phase: 'queued', sessionId: 'session 1', agent: 'Agent <1>' }],
    inbox: () => ({ approvals: { pending: 1 }, items: [{ class: 'ApprovalNeeded', link: 'approval/one' }] }),
    proposals: () => [{ name: 'two', title: 'Example', status: 'submitted' }],
  } });
  const list = app.querySelector('.collection-main');
  assert.equal(list.querySelectorAll('.collection-card').length, 2);
  assert.equal(list.querySelector('.task-wait').hash, '#/approvals');
  const row = list.querySelector('.collection-row');
  assert.match(row.querySelector('.task-owner').textContent, /Agent <1>/);
  assert.equal(row.querySelector('a.task-main').querySelector('button, a, [data-go]'), null);
  assert.equal(row.querySelector('.task-acts a').hash, '#/session/session%201');
  assert.equal(row.querySelector('[data-copy-link]').getAttribute('aria-label'), '复制链接');
  assert.equal(row.querySelector('[data-task-cancel]').dataset.taskCancel, 'global/demo');
  assert.ok(app.querySelector('aside a[href="#/approval/one"]'));
  assert.ok(app.querySelector('aside a[href="#/prop/two"]'));
  assert.equal(app.querySelectorAll('.workspace-heading .btn-primary').length, 1);
});

test('编辑会话可以单独收起原文，不改变已打开的上下文', (t) => {
  const { app } = consoleDom(t);
  app.innerHTML = '<div class="chat-detail context-expanded">' + editPaneButtonsHtml() +
    '<div data-cc-main class="chat-main w4chat-edit"></div></div>';
  wireEditPanes(app);
  const toggle = app.querySelector('[data-cc-doc-toggle]');
  for (const hidden of [true, false]) {
    toggle.click();
    assert.equal(app.querySelector('[data-cc-main]').classList.contains('doc-hidden'), hidden);
    assert.equal(toggle.getAttribute('aria-pressed'), String(!hidden));
    assert.ok(app.querySelector('.context-expanded'));
  }
});

test('catalogue links keep type, active system and cursor across references', () => {
  const filters = { system: 'demo', docType: 'Runbook', cursor: 'p2' };
  const html = designCatalogueHtml({
    items: [{ repo: 'docs', path: 'a.md', docType: 'Runbook' }],
    docTypeCounts: { Runbook: 1 },
  }, filters);
  assert.match(html, /data-dd-axis="docType"/);
  assert.match(html, /docType=Runbook/);
  const link = designRefRoute('docs/dir/hello.md', 'docs', filters);
  assert.match(link, /^designdoc\/docs\/dir%2Fhello.md\?/);
  const query = new URLSearchParams(link.split('?')[1]);
  for (const [key, value] of Object.entries(filters)) assert.equal(query.get(key), value);
  assert.equal(designRefRoute('docs/../secret.md', 'docs', filters), '');
});

test('reader shows declared trace links and does not guess a repository server', () => {
  const content = ['---', 'metadata:', '  trace:', '    implements:',
    '      - {doc: docs/goal.md, sections: [intent]}', '  codeRefs:',
    '    - {repo: org/demo, path: src/web}', '    - {repo: org/demo, path: file, url: "javascript:alert(1)"}',
    '---', '# Example'].join('\n');
  const model = designRelations(content);
  assert.equal(model.upstream.get('docs/goal.md'), 'implements · intent');
  assert.equal(model.code.get('org/demo / src/web'), '');
  const html = relationGroupsHtml(model, { repo: 'docs' }, null);
  assert.match(html, /#\/designdoc\/docs\/goal.md/);
  assert.doesNotMatch(html, /javascript:|https?:/);
});

test('external tickets only open a configured HTTPS host', () => {
  const template = 'https://example.org/#/cases/{ticket}';
  assert.equal(dispatchUrl(template, 'case-23'), 'https://example.org/#/cases/case-23');
  assert.equal(dispatchUrl('https://example.org/work'), 'https://example.org/work');
  for (const url of ['', 'http://example.org', 'https://{ticket}.example.org', 'https://name@example.org', 'javascript:alert(1)']) {
    assert.equal(dispatchUrl(url, 'case-23'), '');
  }
  for (const id of ['../other', 'a/b', 'a&extra=4', '#other']) assert.equal(dispatchUrl(template, id), '');
});

test('notice content is text, credential-bearing and unsafe links stay inert', () => {
  for (const url of ['https://name@example.org', 'javascript:alert(1)']) {
    const html = noticeHtml({ title: '<img>', text: '<script>', url, at: 1 });
    assert.doesNotMatch(html, /<img|<script|<a /);
    assert.match(html, /&lt;img&gt;/);
  }
});
