// Return only a console route, never a browser navigation URL. Leave encoded
// path segments (including document names containing /) and query data intact.
export function returnRoute(value, origin = globalThis.location?.origin) {
  let route = String(value || '');
  if (!route || /[\\\x00-\x1f\x7f]/.test(route)) return '';
  if (/^https?:\/\//i.test(route)) {
    try {
      const url = new URL(route);
      if (url.origin !== origin || url.username || url.password) return '';
      route = url.hash || url.pathname + url.search;
    } catch { return ''; }
  }
  route = route.replace(/^\/?#/, '');
  if (!/^\/(?!\/)/.test(route) || route.includes('#')) return '';
  try {
    const first = decodeURIComponent(route.slice(1).split(/[/?]/, 1)[0]);
    if (/^(?:login$|\.{1,2}$)|[\\/\x00-\x1f]/i.test(first)) return '';
  } catch { return ''; }
  return route;
}

export function loginNextFromHash(hash, search = '') {
  const raw = String(hash || '');
  const query = new URLSearchParams(raw.includes('?') ? raw.slice(raw.indexOf('?') + 1) : '');
  const outer = new URLSearchParams(search);
  return returnRoute(query.get('redirect_url') || outer.get('redirect_url') || query.get('next') || outer.get('next'));
}

export function nextToHash(next) {
  const route = returnRoute(next);
  return !route || route === '/' ? '#/home' : '#' + route;
}

export function loginRoute(hash) {
  // Several bootstrap requests can fail before the first hashchange runs.
  // The original return address must survive a second anonymous response.
  if (/^#\/login(?:\?|$)/.test(hash)) return hash.slice(2);
  const route = returnRoute(hash);
  return !route || route === '/' ? 'login' : 'login?redirect_url=' + encodeURIComponent(route);
}

// Logout must work without a connection. Only the server can revoke the
// HttpOnly cookie. Persist the outstanding operation, never the credential.
const key = 'cc.logout.pending';
function pending() {
  try { return localStorage.getItem(key); } catch { return null; }
}
let operation = pending();
let locked = !!operation;
let signingIn = false;
let generation = 0;
export function authGeneration() { return generation; }
let inFlight, retry, attempts = 0;
export function signedOut() { return locked; }

function cancelRetry() {
  clearTimeout(retry);
  inFlight?.abort();
  inFlight = undefined;
}

function saveOperation(id) {
  operation = id;
  try {
    if (id) localStorage.setItem(key, id);
    else localStorage.removeItem(key);
  } catch { /* Keep the in-memory guard even if storage is disabled. */ }
}

export function signedIn() {
  cancelRetry();
  saveOperation(null);
  locked = false;
  signingIn = false;
  ++generation;
}

async function revoke(api) {
  if (!operation || signingIn || inFlight || globalThis.navigator?.onLine === false) return;
  clearTimeout(retry);
  const controller = new AbortController();
  inFlight = controller;
  let result;
  try { result = await api.authLogout(controller.signal); } catch { /* Retry below. */ }
  if (controller.signal.aborted) return;
  inFlight = undefined;
  if ((result?.ok && result.data?.loggedOut === true) || result?.status === 401) {
    saveOperation(null);
    if (result?.ok && result.data?.logoutUrl) location.replace(result.data.logoutUrl);
  } else if (typeof window !== 'undefined') {
    retry = setTimeout(() => revoke(api), Math.min(30000, 1000 * 2 ** attempts++));
  }
}

function showLogin(ctx) {
  locked = true;
  ++generation;
  try { localStorage.removeItem('cc.subject'); } catch { /* storage unavailable */ }
  ctx.store?.clearDocCache?.();
  ctx.clearVisibility?.();
  const slot = globalThis.document?.querySelector('[data-auth-slot]');
  if (slot) { slot.hidden = true; slot.replaceChildren(); }
  if (typeof location !== 'undefined') location.replace('#/login');
  else ctx.router?.go('login');
}

export function logout(ctx) {
  cancelRetry();
  attempts = 0;
  saveOperation(String(Date.now()));
  showLogin(ctx);
  return revoke(ctx.api);
}

// Never let a late Set-Cookie from a prior logout overwrite a fresh login.
export function pauseLogout() { signingIn = true; cancelRetry(); }
export function resumeLogout(api) {
  signingIn = false;
  if (locked && operation) void revoke(api);
}

export function bindLogout(ctx, win) {
  if (!win?.addEventListener) return;
  win.addEventListener('hashchange', () => {
    if (locked && !/^#\/login(?:\?|$)/.test(win.location.hash)) win.location.replace('#/login');
  });
  win.addEventListener('online', () => void revoke(ctx.api));
  win.addEventListener('storage', e => {
    if (e.key !== key) return;
    cancelRetry();
    operation = e.newValue;
    if (operation) showLogin(ctx);
  });
  if (operation) {
    showLogin(ctx);
    resumeLogout(ctx.api);
  }
}
