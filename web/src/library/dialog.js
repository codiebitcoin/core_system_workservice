import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';

let nextDialogId = 0;
export function modalHost() {
  return typeof document !== 'undefined' ? document.querySelector('.cc-app') || document.body : null;
}

export function modalActive() {
  return typeof document !== 'undefined' && !!document.querySelector('[data-cc-modal]:not([hidden])');
}

export const modalBlocked = modalActive;

// Content slots contain console-rendered HTML. Callers escape user-controlled text before passing it.
export function createDialog({ title = '', body = '', footer = '', headerActions = '', wide = false } = {}) {
  const dialog = document.createElement('div');
  const titleId = 'cc-dialog-title-' + ++nextDialogId;
  dialog.className = 'modal chat-modal';
  dialog.tabIndex = -1;
  dialog.setAttribute('data-cc-dialog', wide ? 'wide' : '');
  dialog.setAttribute('data-cc-modal', '1');
  dialog.setAttribute('aria-labelledby', titleId);
  dialog.setAttribute('aria-hidden', 'true');
  dialog.innerHTML = '<div class="modal-dialog modal-dialog-centered modal-dialog-scrollable">' +
    '<div class="modal-content"><div class="modal-header">' +
    '<h2 class="modal-title" id="' + titleId + '">' + esc(title) + '</h2>' + headerActions + '</div>' +
    '<div class="modal-body chat-modal-body">' + body + '</div>' +
    (footer ? '<div class="modal-footer">' + footer + '</div>' : '') + '</div></div>';
  return dialog;
}

export async function showDialog(dialog, { initialFocus, onClose } = {}) {
  if (modalBlocked()) return null;
  const previousFocus = document.activeElement;
  modalHost().appendChild(dialog);
  const { default: Modal } = await import('bootstrap/js/dist/modal.js').catch((err) => {
    dialog.remove();
    throw err;
  });
  const instance = new Modal(dialog);
  dialog.addEventListener('shown.bs.modal', () => {
    if (initialFocus) dialog.querySelector(initialFocus)?.focus();
  }, { once: true });
  dialog.addEventListener('hidden.bs.modal', () => {
    instance.dispose();
    dialog.remove();
    if (previousFocus?.isConnected && typeof previousFocus.focus === 'function') previousFocus.focus();
    onClose?.();
  }, { once: true });
  instance.show();
  return () => { if (dialog.isConnected) instance.hide(); };
}

export function createConfirmDialog(options = {}, { bodySuffix = '', wide = false } = {}) {
  const confirmClass = options.danger ? 'btn-ghost btn-danger' : 'btn-primary';
  return createDialog({
    title: tr(options.title || '确认操作'),
    body: '<div class="confirm-body">' + (options.body || '') + '</div>' + bodySuffix,
    footer: '<button type="button" class="btn btn-secondary" data-cc-modal-cancel>' +
      esc(tr(options.cancelText || '取消')) + '</button>' +
      '<button type="button" class="btn ' + confirmClass + '" data-cc-modal-ok>' +
      esc(tr(options.confirmText || '确定')) + '</button>',
    wide,
  });
}

export async function confirmModal(options = {}) {
  const dialog = createConfirmDialog(options);
  let confirmed = false;
  let finish;
  const result = new Promise((resolve) => { finish = resolve; });
  const close = await showDialog(dialog, {
    initialFocus: options.initialFocus || (options.danger ? '[data-cc-modal-cancel]' : '[data-cc-modal-ok]'),
    onClose: () => finish(confirmed),
  });
  if (!close) return false;
  dialog.querySelector('[data-cc-modal-cancel]').addEventListener('click', close);
  dialog.querySelector('[data-cc-modal-ok]').addEventListener('click', () => {
    confirmed = true;
    close();
  });
  return result;
}

export async function htmlModal(options = {}) {
  if (modalBlocked()) return;
  const { node, holder } = options;
  const dialog = createDialog({
    title: tr(options.title || '详情'),
    body: options.html,
    wide: options.wide,
    headerActions: '<button type="button" class="btn btn-ghost sm" data-cc-modal-x>' +
      esc(tr('关闭')) + '</button>',
  });
  if (node) {
    node.hidden = false;
    dialog.querySelector('.modal-body').replaceChildren(node);
  }
  let finish;
  const result = new Promise((resolve) => { finish = resolve; });
  const close = await showDialog(dialog, {
    onClose: () => {
      if (node && holder) holder.appendChild(node);
      finish();
    },
  });
  dialog.querySelector('[data-cc-modal-x]').addEventListener('click', close);
  return result;
}

export async function toast(message, kind) {
  if (typeof document === 'undefined') return;
  const { default: Toast } = await import('bootstrap/js/dist/toast.js');
  const host = modalHost();
  let wrap = host.querySelector('.cc-toasts');
  if (!wrap) {
    wrap = document.createElement('div');
    wrap.className = 'cc-toasts';
    host.appendChild(wrap);
  }
  const notice = document.createElement('div');
  const success = kind === 'accent';
  notice.className = 'toast fade' + (success ? ' is-accent' : '');
  notice.setAttribute('role', success ? 'status' : 'alert');
  notice.setAttribute('aria-atomic', 'true');
  notice.innerHTML = '<div class="toast-body">' + message + '</div>';
  wrap.appendChild(notice);
  const instance = new Toast(notice, { delay: 3500 });
  notice.addEventListener('hidden.bs.toast', () => {
    instance.dispose();
    notice.remove();
  }, { once: true });
  instance.show();
}
