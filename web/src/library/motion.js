// All transitions are interruptible. No async work waits on an animation.
const active = new WeakMap();
export function enter(node) {
  if (!node?.animate) return;
  active.get(node)?.cancel();
  if (globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches) return;
  const animation = node.animate([
    { opacity: 0.78, transform: 'translateY(4px)' },
    { opacity: 1, transform: 'none' },
  ], { duration: 150, easing: 'cubic-bezier(.2,.7,.2,1)' });
  active.set(node, animation);
}

export function pendingLabel(node, text) {
  if (!node) return;
  node.textContent = text;
  node.setAttribute?.('aria-busy', 'true');
  node.classList?.add('cc-working');
}

export function settledLabel(node, text) {
  if (!node) return;
  node.textContent = text;
  node.removeAttribute?.('aria-busy');
  node.classList?.remove('cc-working');
}
