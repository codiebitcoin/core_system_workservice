import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRouter } from '../src/core/router.js';
import { render } from '../src/screens/user-workbench.js';

test('the user directory deep link opens directory sync and local role controls', async (t) => {
  const source = readFileSync(new URL('../src/main.js', import.meta.url), 'utf8');
  assert.match(source, /screenCtx = \{ \.\.\.ctx, params, route, pattern, signal \}/);

  const panel = { isConnected: true, querySelector: () => null };
  const screen = { querySelector: () => panel };
  const listed = [];
  const api = {
    request: async () => ({ ok: true, data: { canConfigure: true, portal: { type: 'ldap' } } }),
    listObjects: async (kind) => {
      listed.push(kind);
      return { ok: true, data: { objects: [] } };
    },
  };
  const previous = globalThis.location;
  t.after(() => { globalThis.location = previous; });
  globalThis.location = { hash: '#/user/directory' };
  const router = createRouter();
  let rendering;
  router.route('user/directory', (el) => {
    assert.equal(router.current.route, 'user');
    rendering = render(el, { api, ...router.current });
  }).mount(screen);
  await rendering;
  assert.deepEqual(listed, ['User', 'Group', 'Role']);
  assert.match(panel.innerHTML, /data-ldap-sync/);
  assert.match(panel.innerHTML, /data-user-binding/);
});
