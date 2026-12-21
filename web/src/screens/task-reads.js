// One short-lived read per client. Consume it once on navigation. No write
// action is shown until the authoritative task response has arrived.
const nextTask = new WeakMap();
const maxAge = 3000;
function readTask(api, id, signal) {
  const at = id.lastIndexOf('/');
  const path = 'v1/tasks/' + encodeURIComponent(id.slice(0, at)) + '/' + encodeURIComponent(id.slice(at + 1));
  return Promise.resolve(api.request(path, { signal })).catch(() => ({ ok: false }));
}

export function prepareTaskRead(api, id) {
  const entry = nextTask.get(api);
  if (entry?.id === id && Date.now() - entry.time < maxAge) return;
  const request = readTask(api, id);
  nextTask.set(api, { id, request, time: Date.now() });
  request.then(result => {
    if (!result?.ok && nextTask.get(api)?.request === request) nextTask.delete(api);
  });
}

export function loadTaskDetail(api, id, signal) {
  const entry = nextTask.get(api);
  nextTask.delete(api);
  const detail = entry?.id === id && Date.now() - entry.time < maxAge
    ? entry.request : readTask(api, id, signal);
  const events = Promise.resolve(api.events?.(60, { involved: 'Task/' + id })).catch(() => null);
  return { detail, events };
}

export function bindTaskPreview(el, ctx) {
  el.querySelectorAll('[data-task-open]').forEach(link => {
    const prepare = () => {
      if (!link.isConnected || ctx.signal?.aborted || !ctx.api?.request || globalThis.navigator?.connection?.saveData) return;
      const id = link.dataset.taskOpen;
      if (id.includes('/')) prepareTaskRead(ctx.api, id);
    };
    link.addEventListener('focus', prepare);
    link.addEventListener('pointerdown', prepare);
    // Avoid issuing a request per row while the pointer crosses a long list.
    let timer;
    link.addEventListener('pointerenter', () => { timer = setTimeout(prepare, 80); });
    link.addEventListener('pointerleave', () => clearTimeout(timer));
  });
}
