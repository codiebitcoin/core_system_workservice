import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { Window } from 'happy-dom';
import { createRouter } from '../src/core/router.js';
import { render } from '../src/screens/user-workbench.js';

const ok = (data) => ({ ok: true, data });
const ldap = { canConfigure: true, portal: { type: 'ldap', connector: 'selected-ldap' }, ldapOps: ['user-get', 'user-search'] };
const directory = {
  users: [{ name: 'new', display: 'Directory Account', source: 'ldap', connector: 'selected-ldap', directory: true,
    groups: ['group/global/support'] }],
  groups: [{ name: 'support', roles: ['role/admin'] }],
  roles: [{ name: 'global/admin', permissions: [{ scope: '*', actions: ['*'] }] }],
};

function mount(t) {
  const win = new Window({ url: 'https://localhost/#/user/directory' });
  const oldForm = globalThis.FormData;
  const oldLocation = globalThis.location;
  globalThis.FormData = win.FormData;
  globalThis.location = win.location;
  const screen = win.document.createElement('main');
  win.document.body.append(screen);
  t.after(async () => {
    globalThis.FormData = oldForm;
    globalThis.location = oldLocation;
    await win.happyDOM.close();
  });
  return { win, screen };
}

test('the user directory deep link loads the directory and selected LDAP capabilities', async (t) => {
  const source = readFileSync(new URL('../src/main.js', import.meta.url), 'utf8');
  assert.match(source, /screenCtx = \{ \.\.\.ctx, params, route, pattern, signal \}/);

  const { win, screen } = mount(t);
  const requested = [];
  const api = { request: async (path) => {
    requested.push(path);
    return ok(path.endsWith('/directory') ? directory : ldap);
  } };
  const router = createRouter();
  let rendering;
  router.route('user/directory', (el) => {
    assert.equal(router.current.route, 'user');
    rendering = render(el, { api, ...router.current });
  }).mount(screen);
  await rendering;
  assert.deepEqual(requested, ['v1/user-system', 'v1/user-system/directory']);
  assert.match(screen.textContent, /selected-ldap/);
  assert.ok(screen.querySelector('[data-directory-sync]'));
  assert.equal(screen.querySelector('[data-ldap-lookup] select').options.length, 1);
  assert.ok(screen.querySelector('a[href="#/user/directory/new"]'));
  assert.ok(screen.querySelector('a[href="#/user/directory/actions/new"]'));
  const search = screen.querySelector('[name=q]');
  search.value = 'missing';
  search.dispatchEvent(new win.Event('input'));
  assert.equal(screen.querySelectorAll('tbody tr').length, 0);
  search.value = 'directory account';
  search.dispatchEvent(new win.Event('input'));
  assert.equal(screen.querySelectorAll('tbody tr').length, 1);
});

test('a role detail lists inherited users even when the role lives only in the permission snapshot', async (t) => {
  const { screen } = mount(t);
  const api = { request: async (path) => ok(path.endsWith('/directory') ? directory : ldap) };
  await render(screen, { api, pattern: 'user/roles/:name', params: { name: 'global/admin' } });
  assert.match(screen.textContent, /所有范围/);
  assert.ok(screen.querySelector('a[href="#/user/groups/support"]'));
  assert.ok(screen.querySelector('a[href="#/user/directory/new"]'));
});

test('Feishu submits only declared operations to the selected ConnectOps', async (t) => {
  const { screen } = mount(t);
  const calls = [];
  const api = { request: async (path, options) => {
    calls.push([path, options]);
    return ok(path === 'v1/user-system' ? {
      canConfigure: true, canCallDirectory: true, portal: { directory: 'feishu' },
      directoryConnector: 'tenant-directory', directoryOps: ['directory-user-get'],
    } : { user: { name: 'Found Account' } });
  } };
  await render(screen, { api, pattern: 'user/feishu' });
  const form = screen.querySelector('form');
  assert.equal(form.elements.op.options.length, 1);
  form.elements.userId.value = 'ou_account';
  form.elements.idType.value = 'open_id';
  form.requestSubmit();
  await new Promise(setImmediate);
  assert.equal(calls[1][0], 'v1/connectops/tenant-directory/directory-user-get');
  assert.deepEqual(calls[1][1].body, { userId: 'ou_account', idType: 'open_id' });
  assert.match(screen.textContent, /Found Account/);
});

test('group management syncs the active identity source and displays its members', async (t) => {
  const { screen } = mount(t);
  for (const [type, label] of [['ldap', 'LDAP'], ['sso', 'SSO']]) {
    const imported = { name: 'operators', source: type, directory: true, members: ['alice'] };
    const requests = [];
    const api = { request: async (path, options) => {
      requests.push([path, options?.method]);
      if (path.endsWith('/groups/sync')) return ok({ created: 1 });
      if (path.endsWith('/directory')) return ok({ ...directory, groups: [imported] });
      return ok({ canConfigure: true, portal: { type }, ldapGroupSync: type === 'ldap', ssoGroupSync: type === 'sso' });
    } };
    await render(screen, { api, pattern: 'user/groups' });
    assert.match(screen.querySelector('[data-group-sync]').textContent, new RegExp(label));
    screen.querySelector('[data-group-sync]').requestSubmit();
    await new Promise(setImmediate);
    assert.ok(requests.some(([path, method]) => path.endsWith('/groups/sync') && method === 'POST'));
    assert.match(screen.querySelector('[data-sync-receipt]').textContent, /新增 1/);

    await render(screen, { api, pattern: 'user/groups/:name', params: { name: 'operators' } });
    assert.match(screen.querySelector('[data-group-members-list]').textContent, /alice/);
    assert.equal(screen.querySelector('[data-user-members]'), null);
  }
});
