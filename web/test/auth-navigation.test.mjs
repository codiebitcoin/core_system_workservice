import test from 'node:test';
import assert from 'node:assert/strict';
import { Window } from 'happy-dom';
import { loginRoute, returnRoute, signedIn, signedOut, bindLogout } from '../src/core/auth-navigation.js';
import { loginNextFromHash, nextToHash, logout, render } from '../src/screens/login.js';
import { createApi } from '../src/core/api.js';

const route = '/designdoc/example/a%2Fb.md?scope=core&tag=a%20b';
const origin = 'https://console.example.org';
const pending = () => new Promise(() => {});

test('login preserves encoded routes, supports both query positions, and retains next', () => {
  const encoded = encodeURIComponent(route);
  const login = loginRoute('#' + route);
  assert.equal(login, 'login?redirect_url=' + encoded);
  assert.equal(loginRoute('#/' + login), login);
  assert.equal(loginNextFromHash('#/login?next=/other&redirect_url=' + encoded), route);
  assert.equal(loginNextFromHash('#/login', '?redirect_url=' + encoded), route);
  assert.equal(loginNextFromHash('#/login?next=' + encoded), route);
  for (const value of [route, '#' + route, '/#' + route, origin + '/#' + route]) {
    assert.equal(returnRoute(value, origin), route);
  }
  assert.equal(nextToHash(''), '#/home');
});

test('external addresses and return loops are never navigation targets', () => {
  for (const value of ['//other.invalid', 'https://other.invalid/#/home', '/\\other.invalid',
    'javascript:alert(1)', '/#//evil', '/login?next=/x', '/%6cogin', '#/login', '/%2fevil', '/%0abad']) {
    assert.equal(returnRoute(value, origin), '', value);
    assert.equal(nextToHash(value), '#/home');
  }
});

function browser(t, hash = '#/login') {
  const win = new Window({url: origin + '/' + hash});
  const loc = { origin, hash, href: win.location.href, replace(value) { this.hash = value; } };
  for (const [k, v] of Object.entries({ location: loc, localStorage: win.localStorage })) {
    const saved = Object.getOwnPropertyDescriptor(globalThis, k);
    Object.defineProperty(globalThis, k, { configurable: true, value: v });
    t.after(() => { if (saved) Object.defineProperty(globalThis, k, saved); else delete globalThis[k]; });
  }
  t.after(() => { signedIn(); win.close(); });
  return { win, loc };
}

test('password success navigates before any background profile or access checks', async t => {
  const { win, loc } = browser(t, '#/login?redirect_url=' + encodeURIComponent(route));
  const el = win.document.body;
  render(el, { api: {
    authStatus: async () => ({ ok: true, data: {portalType:'builtin', builtinRootPassword:true} }),
    usersLogin: async () => ({ ok: true }), usersMe: pending,
  }, refreshVisibility: pending });
  el.querySelector('[data-login-pw-user]').value = 'example';
  el.querySelector('[data-login-pw]').value = 'example';
  el.querySelector('[data-login-password]').dispatchEvent(new win.Event('submit'));
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(loc.hash, '#' + route);
  assert.equal(el.querySelector('[data-login-pw]').value, '');
});

test('logout navigates synchronously, locks back navigation and retries on reconnect', async t => {
  const { win, loc } = browser(t, '#/home');
  const events = new EventTarget();
  events.location = loc;
  let calls = 0;
  const ctx = { api: { authLogout: async () => ++calls === 1
    ? {ok:false, status:503} : {ok:true, data:{loggedOut:true}} } };
  bindLogout(ctx, events);
  win.localStorage.setItem('cc.subject', 'previous');
  const done = logout(ctx);
  assert.equal(loc.hash, '#/login');
  assert.equal(win.localStorage.getItem('cc.subject'), null);
  assert.equal(signedOut(), true);
  await done;
  loc.hash = '#/home';
  events.dispatchEvent(new Event('hashchange'));
  assert.equal(loc.hash, '#/login');
  events.dispatchEvent(new Event('online'));
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(calls, 2);
  assert.equal(win.localStorage.getItem('cc.logout.pending'), null);
});

test('a stale logout or anonymous 401 cannot redirect a new session', async t => {
  const { loc } = browser(t);
  let finishLogout, finishRequest;
  const old = new Promise(resolve => { finishLogout = resolve; });
  const response = new Promise(resolve => { finishRequest = resolve; });
  t.mock.method(globalThis, 'fetch', () => response);
  const req = createApi().request('v1/snapshot');
  const done = logout({api:{authLogout: () => old}});
  assert.equal(loc.hash, '#/login');
  signedIn();
  loc.hash = '#' + route;
  finishLogout({ok:true,data:{loggedOut:true,logoutUrl:'https://sso.example.org/end-session'}});
  finishRequest(new Response('{}', {status:401}));
  await Promise.all([done, req]);
  assert.equal(loc.hash, '#' + route);
});
