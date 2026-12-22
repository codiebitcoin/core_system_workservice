import assert from 'node:assert/strict';
import { test } from 'node:test';
import { Window } from 'happy-dom';
import { loadYaml } from '../src/render/md.js';
import { mountQuickSettings } from '../src/screens/quick-settings.js';
import { schemeDetailsHtml } from '../src/screens/settings-scheme-view.js';
import { coreFieldsOf, mountCoreScheme } from '../src/screens/core-scheme-settings.js';

test('model settings save the selected Provider revision with only the default model changed', async () => {
  const window = new Window();
  const host = window.document.createElement('main');
  window.document.body.append(host);
  const ref = { name: 'fixture', scope: 'global' };
  const content = 'kind: Provider\nspec:\n  kind: llm\n  config:\n    defaultModel: old\n    models: [old, new]\n    credentialFiles: {apiKey: secret:fixture}\n';
  let change;
  const ctx = { api: {
    listObjects: async () => ({ ok: true, data: { objects: [ref] } }),
    object: async () => ({ ok: true, data: { content, resourceVersion: 7 } }),
    apply: async (body) => { change = body; return { ok: true, data: { rv: 8 } }; },
  } };
  try {
    await mountQuickSettings(host, ctx, 'models', true);
    const input = host.querySelector('[data-quick-value]');
    const save = host.querySelector('[data-quick-save]');
    assert.equal(input.value, 'old');
    assert.equal(save.disabled, true);
    assert.doesNotMatch(host.innerHTML, /credentialFiles|secret:fixture/);
    input.value = 'new';
    input.dispatchEvent(new window.Event('input'));
    assert.equal(save.disabled, false);
    host.querySelector('form').dispatchEvent(new window.Event('submit'));
    await Promise.resolve();
    assert.equal(change.name, 'fixture');
    assert.equal(change.resourceVersion, 7);
    const expected = loadYaml(content);
    expected.spec.config.defaultModel = 'new';
    assert.deepEqual(loadYaml(change.content), expected);
    assert.equal(host.querySelector('[data-quick-note]').textContent, 'Scheme 已保存');
  } finally {
    await window.happyDOM.close();
  }
});

test('Agent tabs switch the selected declaration and preserve keyboard navigation', async () => {
  const window = new Window();
  const host = window.document.createElement('main');
  window.document.body.append(host);
  const agents = [{ scope: 'global', name: 'alpha' }, { scope: 'other', name: 'beta' }];
  const api = {
    listObjects: async () => ({ ok: true, data: { objects: [] } }),
    request: async () => ({ ok: true, data: { objects: agents } }),
    object: async (kind, scope, name) => ({ ok: true, data: {
      content: 'kind: Agent\nspec:\n  defaultProvider: Provider/global/' + name + '\n',
      resourceVersion: 4,
    } }),
  };
  try {
    await mountQuickSettings(host, { api }, 'agents', true);
    const tabs = host.querySelectorAll('[role=tab]');
    assert.equal(tabs.length, 2);
    tabs[0].dispatchEvent(new window.KeyboardEvent('keydown', { key: 'ArrowRight' }));
    await Promise.resolve();
    assert.equal(tabs[1].getAttribute('aria-selected'), 'true');
    assert.equal(host.querySelector('[data-quick-value]').value, 'Provider/global/beta');
    assert.match(host.querySelector('[role=tabpanel] .settings-ref').textContent, /Agent\/other\/beta/);
    assert.ok(host.querySelector('[role=tabpanel] button[data-settings-scheme]'));
  } finally {
    await window.happyDOM.close();
  }
});

test('Scheme preview shows only changed fields, preserves false and zero, and escapes raw values', () => {
  const html = schemeDetailsHtml({
    ref: 'MemoryScheme/global/default', compare: true,
    fields: [
      { path: 'spec.enabled', label: '记忆开关', value: true, next: false },
      { path: 'spec.historyTurns', label: '历史轮数', value: 5, next: 0 },
      { path: 'spec.sources', label: '来源', value: ['history'], next: ['history'] },
      { path: 'spec.label', label: '名称', value: '<old>', next: '<img onerror="test">' },
    ],
    document: { spec: { enabled: false, historyTurns: 0 } },
  });
  assert.match(html, /当前值/);
  assert.match(html, /修改值/);
  assert.match(html, /关闭/);
  assert.match(html, />0<\/dd>/);
  assert.match(html, /&lt;img onerror=/);
  assert.doesNotMatch(html, /spec\.sources|<img /);
});

test('Core Scheme separates field descriptions, actual values, and restart requirements', () => {
  const fields = coreFieldsOf({
    values: { runGovernance: { 'runRate.max': 0, 'ingest.semanticDedup': false } },
    fields: [
      { path: 'runGovernance.runRate.max', type: 'int', min: 0, hotReload: true },
      { path: 'runGovernance.ingest.semanticDedup', type: 'bool', hotReload: false },
    ],
  }, 'runGovernance');
  assert.deepEqual(fields.map(({ value, hotReload }) => [value, hotReload]), [[0, true], [false, false]]);
  assert.match(fields[0].help, /最小值 0/);
  const html = schemeDetailsHtml({ ref: 'Scheme/builtin/default', fields });
  assert.match(html, /保存后自动生效/);
  assert.match(html, /重启后生效/);
});

test('Core Scheme keeps module links, counts, mobile selection and the URL in sync without reloading', async () => {
  const window = new Window({ url: 'http://localhost/#/system/scheme?group=runGovernance' });
  const host = window.document.body;
  const data = {
    values: { taskScheduler: { enabled: true }, runGovernance: { 'runRate.max': 0, 'sweep.apply': false } },
    fields: [
      { path: 'taskScheduler.enabled' }, { path: 'runGovernance.runRate.max' },
      { path: 'runGovernance.sweep.apply' }, { path: 'runGovernance.sweep.apply' },
    ],
  };
  let reads = 0;
  const api = {
    object: async () => ({ ok: true, data: {} }),
    request: async () => { reads++; return { ok: true, data }; },
  };
  try {
    await mountCoreScheme(host, { api }, false);
    const picker = host.querySelector('select[name="group"]');
    const links = host.querySelectorAll('nav a');
    const current = () => host.querySelector('nav a[aria-current="page"]');
    const paths = () => Array.from(host.querySelectorAll('[data-core-fields] code'), item => item.textContent);
    assert.equal(links.length, 2);
    assert.deepEqual(Array.from(links, link => link.querySelector('small').textContent), ['1', '2']);
    assert.equal(current(), links[1]);
    assert.equal(picker.value, 'runGovernance');
    assert.equal(paths().length, 2);

    links[0].click();
    assert.equal(window.location.hash, '#/system/scheme?group=taskScheduler');
    assert.equal(current(), links[0]);
    assert.equal(picker.value, 'taskScheduler');
    assert.deepEqual(paths(), ['spec.runtime.taskScheduler.enabled']);

    picker.value = 'runGovernance';
    picker.dispatchEvent(new window.Event('change'));
    assert.equal(current(), links[1]);
    assert.equal(window.location.hash, '#/system/scheme?group=runGovernance');
    assert.deepEqual(paths(), ['spec.runtime.runGovernance.runRate.max', 'spec.runtime.runGovernance.sweep.apply']);
    assert.equal(reads, 1);
  } finally {
    await window.happyDOM.close();
  }
});
