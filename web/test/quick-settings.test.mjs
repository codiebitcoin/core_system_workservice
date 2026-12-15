import assert from 'node:assert/strict';
import { test } from 'node:test';
import { Window } from 'happy-dom';
import { loadYaml } from '../src/render/md.js';
import { mountQuickSettings } from '../src/screens/quick-settings.js';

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
