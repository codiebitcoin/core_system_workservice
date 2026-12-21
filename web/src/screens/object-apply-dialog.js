import { pendingLabel, settledLabel } from '../library/motion.js';
import { createDialog, showDialog } from '../library/dialog.js';
import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { diffLines } from '../render/diff.js';
import { validateDeclaration } from './object-fields.js';

export function readableDeclaration(source) {
  if (!source.trimStart().startsWith('{') || source.length > 1_000_000 || /\d{16}/.test(source)) return source;
  // Pretty-print only for reading. Never resubmit a JSON.parse/stringify round trip.
  try { return JSON.stringify(JSON.parse(source), null, 2); } catch { return source; }
}

export function declarationDiff(previous, next) {
  let before = readableDeclaration(previous), after = readableDeclaration(next);
  if (before === after) { before = previous; after = next; }
  const lines = diffLines(before, after);
  return '<div class="diff of-diff">' + lines.map(line => {
    const cls = line.t === '+' ? 'add' : line.t === '-' ? 'del' : 'ctx';
    return `<div class="diff-line ${cls}"><span class="d-sign">${esc(line.t === 'gap' ? ' ' : line.t)}</span>${esc(line.s)}</div>`;
  }).join('') + '</div>';
}

// Paste → preview → explicit Apply in the same dialog. Dismissal never stages a draft.
export async function openDeclarationDialog({ ref, original, content, format, paste, ack, signal, save, saved, reload }) {
  const dialog = createDialog({
    wide: true,
    title: tr(paste ? '粘贴并应用' : '预览变更'),
    body: `<div class="of-target">${esc([ref.kind, ref.scope || 'global', ref.name, 'r' + ref.rv].join(' · '))}</div>
      <div data-of-paste>
        <label for="of-source">${esc(tr(format ? '完整文档' : '完整声明（YAML 或 JSON）'))}</label>
        <button class="btn btn-ghost sm" type="button" data-of-load>${esc(tr('载入当前内容'))}</button>
        <textarea id="of-source" rows="13" class="inp mono" spellcheck="false" placeholder="${esc(tr('在这里粘贴新内容'))}"></textarea>
      </div><div data-of-diff></div><div role="status" data-of-progress></div><div role="alert" class="of-error"></div>`,
    footer: `<button class="btn btn-ghost" type="button" data-of-cancel>${esc(tr('取消'))}</button>
      <button class="btn btn-secondary" type="button" data-of-back>${esc(tr('返回修改'))}</button>
      <button class="btn btn-primary" type="button" data-of-next></button>`,
  });
  dialog.classList.add('of-dialog');
  const get = selector => dialog.querySelector(selector);
  const panel = get('[data-of-paste]');
  const source = get('textarea');
  const next = get('[data-of-next]');
  const back = get('[data-of-back]');
  const cancel = get('[data-of-cancel]');
  const diff = get('[data-of-diff]');
  const error = get('[role=alert]');
  const progress = get('[data-of-progress]');
  let candidate, busy = false, success, conflict = false, valid = false;
  function edit() {
    panel.hidden = false;
    back.hidden = true;
    progress.textContent = '';
    next.textContent = tr('预览变更');
    next.disabled = false;
    error.textContent = '';
    diff.replaceChildren();
    source.focus();
  }
  function preview() {
    valid = false;
    error.textContent = '';
    try {
      candidate = paste ? source.value : content();
      validateDeclaration(ref, original, candidate, format);
      if (candidate === original) throw Error(tr('内容没有变化'));
      diff.innerHTML = declarationDiff(original, candidate) + ack;
      valid = true;
      panel.hidden = true;
      back.hidden = !paste;
      next.textContent = conflict ? tr('重新读取差异') : tr('确认 Apply');
      const check = get('[data-apply-designack]');
      next.disabled = !conflict && !!check;
      check?.addEventListener('change', () => { next.disabled = busy || (!conflict && !check.checked); });
      get('.modal-body').scrollTop = 0;
      check?.focus({ preventScroll: true });
    } catch (e) {
      error.textContent = e.message;
      if (!paste) { panel.hidden = back.hidden = true; next.hidden = true; }
    }
  }
  if (paste) edit();
  else preview();
  get('[data-of-load]').addEventListener('click', () => {
    try { source.value = content(); source.focus(); } catch (e) { error.textContent = e.message; }
  });
  const close = await showDialog(dialog, {
    initialFocus: paste ? 'textarea' : '[data-of-cancel]',
    onClose: () => {
      signal?.removeEventListener('abort', close);
      if (success && !signal?.aborted) saved(success);
    },
  });
  if (!close) return;
  if (signal?.aborted) { close(); return; }
  signal?.addEventListener('abort', close, { once: true });
  dialog.addEventListener('hide.bs.modal', e => { if (busy && !signal?.aborted) e.preventDefault(); });
  cancel.addEventListener('click', close);
  back.addEventListener('click', edit);
  next.addEventListener('click', async () => {
    if (busy || signal?.aborted) return;
    if (!panel.hidden) { preview(); return; }
    const check = get('[data-apply-designack]');
    if (!conflict && (!valid || (check && !check.checked))) return;
    busy = next.disabled = back.disabled = cancel.disabled = true;
    error.textContent = '';
    const label = conflict ? tr('正在读取差异') : tr('正在应用…');
    pendingLabel(next, label);
    progress.textContent = label;
    try {
      if (conflict) {
        const latest = await reload();
        if (signal?.aborted) return;
        original = latest.content;
        ref = latest.ref;
        get('.of-target').textContent = [ref.kind, ref.scope || 'global', ref.name, 'r' + ref.rv].join(' · ');
        conflict = false;
        preview();
        if (!error.textContent) progress.textContent = tr('已读取最新版本，请核对差异后重新确认');
      } else {
        success = await save(candidate, !!check?.checked);
      }
    } catch (e) {
      if (e.status === 409 && reload) conflict = true;
      progress.textContent = '';
      error.textContent = e.message;
      error.scrollIntoView?.({ block: 'nearest' });
    } finally {
      busy = back.disabled = cancel.disabled = false;
      const ackBox = get('[data-apply-designack]');
      next.disabled = !conflict && (!valid || (!!ackBox && !ackBox.checked));
      settledLabel(next, conflict ? tr('重新读取差异') : tr('确认 Apply'));
    }
    if (success) close();
  });
}
