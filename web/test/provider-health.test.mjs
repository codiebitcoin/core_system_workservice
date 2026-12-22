import test from 'node:test';
import assert from 'node:assert/strict';
import { Window } from 'happy-dom';
import { providerHealthHtml, mountProviderHealth, mountConnectorHealth } from '../src/screens/provider-health.js';
import { setLocale } from '../src/core/i18n.js';
import { objEditScreenHtml } from '../src/screens/objects.js';

setLocale('zh');
const ref = { kind: 'Provider', scope: 'global', name: 'p' };
const data = {
  canManage: true, revision: 9, op: 'echo', observation: { status: 'broken', reason: 'unchecked' },
  routes: [{ agent: 'Agent/global/sample', revision: 6, proxy: 'Provider/global/<x>' }],
};

test('details distinguish unchecked, manual, expired, unsupported and read-only states', () => {
  const render = kind => objEditScreenHtml({ ...ref, kind }, '', { editable: true }, {}, '', '', '', 'obj', true);
  assert.match(render('Provider'), /data-provider-health/);
  assert.doesNotMatch(render('Agent'), /data-provider-health/);
  assert.match(providerHealthHtml(data), /未检测/);
  assert.doesNotMatch(providerHealthHtml(data), /<x>|chip bad/);
  assert.match(providerHealthHtml({ ...data, observation: { reason: 'manual-ok', status: 'ok' } }), /手动标记/);
  assert.match(providerHealthHtml({ ...data, observation: { reason: 'expired', status: 'broken' } }), /已过期/);
  const unsupported = providerHealthHtml({ ...data, op: '', routes: [] });
  assert.match(unsupported, /不支持测试/);
  assert.doesNotMatch(unsupported, /data-health-action="test"/);
  assert.doesNotMatch(providerHealthHtml({ ...data, canManage: false }), /标记|测试连接/);
});

test('opening and refreshing cannot start a model. Only the selected route is sent once', async () => {
  const window = new Window();
  const root = window.document.body;
  root.innerHTML = '<section data-provider-health></section>';
  const calls = [];
  let complete;
  const api = { providerHealth: async (scope, name, body) => {
    assert.equal(scope, ref.scope);
    assert.equal(name, ref.name);
    calls.push(body);
    if (body) {
      await new Promise(resolve => { complete = resolve; });
      return { ok: true, data: { ...data, probe: { id: 'test1', agent: body.agent } } };
    }
    return { ok: true, data: calls.length > 1 ? { ...data, observation: { status: 'broken', reason: 'model-gateway', agent: data.routes[0].agent, testId: 'test1' } } : data };
  } };
  await mountProviderHealth(root, { api }, ref);
  const btn = () => root.querySelector('[data-health-action="test"]');
  assert.equal(btn().disabled, true);
  const select = root.querySelector('select');
  select.value = data.routes[0].agent;
  select.dispatchEvent(new window.Event('change', { bubbles: true }));
  btn().click();
  assert.equal(btn().disabled, true);
  btn().click();
  assert.deepEqual(calls, [undefined, { action: 'test', revision: 9, agent: 'Agent/global/sample', agentRevision: 6 }]);
  complete();
  await new Promise(resolve => setImmediate(resolve));
  assert.match(root.textContent, /正在等待模型回执/);
  assert.equal(btn().disabled, true);
  await new Promise(resolve => {
    const observer = new window.MutationObserver(() => {
      if (root.textContent.includes('模型网关异常')) { observer.disconnect(); resolve(); }
    });
    observer.observe(root, { childList: true, subtree: true });
  });
  assert.match(root.textContent, /Broken.*模型网关异常/);
  root.querySelector('[data-health-action="refresh"]').click();
  assert.deepEqual(calls.slice(2), [undefined, undefined]);
  window.close();
});

test('connector details load independent Provider states without sending a test', async () => {
  const window = new Window();
  const root = window.document.body;
  root.innerHTML = objEditScreenHtml({ ...ref, kind: 'ConnectorOps' }, '', { editable: true }, {}, '', '', '', 'obj', true);
  const api = {
    connectorProviders: async () => ({ ok: true, data: { providers: ['x', 'y'] } }),
    providerHealth: async (scope, name, body) => {
      assert.equal(body, undefined);
      return { ok: true, data: { ...data, observation: name === 'x'
        ? { status: 'ok', reason: 'model-confirmed' } : { status: 'broken', reason: 'model-gateway' } } };
    },
  };
  await mountConnectorHealth(root, { api }, ref);
  const view = root.querySelector('[data-connector-health]');
  assert.match(view.children[0].textContent, /Provider · x.*模型已返回/);
  assert.match(view.children[1].textContent, /Provider · y.*模型网关异常/);
  window.close();
});
