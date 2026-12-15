import { Window } from 'happy-dom';

export function consoleDom(t) {
  const window = new Window({ url: 'http://localhost/' });
  const bindings = {
    window,
    document: window.document,
    Element: window.Element,
    Event: window.Event,
    HTMLElement: window.HTMLElement,
    Node: window.Node,
  };
  for (const [key, value] of Object.entries(bindings)) installGlobal(t, key, value);
  window.document.body.innerHTML = '<div class="cc-app"></div>';
  return { window, app: window.document.querySelector('.cc-app') };
}

function installGlobal(t, key, value) {
  const previous = Object.getOwnPropertyDescriptor(globalThis, key);
  Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, key, previous);
    else delete globalThis[key];
  });
}

export async function modalShown(modal) {
  if (!modal.classList.contains('show')) {
    await new Promise((resolve) => modal.addEventListener('shown.bs.modal', resolve, { once: true }));
  }
  await Promise.resolve();
}

export async function shownToast(app) {
  const { default: Toast } = await import('bootstrap/js/dist/toast.js');
  await new Promise((resolve) => setImmediate(resolve));
  const toast = app.querySelector('.toast');
  if (toast?.classList.contains('showing')) {
    await new Promise((resolve) => toast.addEventListener('shown.bs.toast', resolve, { once: true }));
  }
  if (toast) Toast.getInstance(toast)?.dispose();
  return toast;
}
