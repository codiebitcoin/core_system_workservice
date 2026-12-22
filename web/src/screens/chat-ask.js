import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { pendingQuestionsFromTranscript, readAnswerPicks, answerPayloadOf, submitQuestionAnswer } from './agent-questions.js';

// Workflow agent tool calls belong to the collaboration inbox. Only questions
// explicitly issued by interactive chat can block this composer.
export function chatQuestion(events) {
  return pendingQuestionsFromTranscript(events.filter(e => e.type !== 'tool/call' || e.data?.channel === 'chat'))[0];
}

function fields(q, i) {
  return '<fieldset><legend>' + esc(q.question) + '</legend>' +
    (q.detail ? '<p>' + esc(q.detail) + '</p>' : '') +
    (q.multiSelect ? '<small>' + esc(tr('可多选')) + '</small>' : '') +
    q.options.map(o => '<label><input type="' + (q.multiSelect ? 'checkbox' : 'radio') +
      '" name="ask-' + i + '" value="' + esc(o.label) + '" data-aq-q="' + esc(q.id) + '">' +
      '<span>' + esc(o.label) + (o.description ? '<small>' + esc(o.description) + '</small>' : '') + '</span></label>').join('') +
    '<input class="inp" data-aq-custom="' + esc(q.id) + '" aria-label="' + esc(q.question) + '" placeholder="' +
    esc(q.options.length ? tr('也可填写自己的回答或补充说明') : tr('填写回答')) + '"></fieldset>';
}

const mounted = new WeakMap();
export const waiting = el => mounted.has(el);

export function syncQuestion(el, faces, events, sessionId, refresh) {
  const row = chatQuestion(events);
  const current = mounted.get(el);
  if (current && current.id === sessionId && current.call === row?.callId) return;
  if (current) {
    current.dialog.close();
    current.wrap.remove();
    mounted.delete(el);
  }
  const composer = el.querySelector('[data-cc-composer]');
  if (!row || !composer || !el.isConnected) return;
  const wrap = el.ownerDocument.createElement('div');
  wrap.className = 'chat-ask';
  wrap.innerHTML = '<button type="button" class="btn btn-secondary">' + esc(tr('等待回答 · 查看问题')) +
    '</button><dialog aria-labelledby="chat-ask-title"><form><h2 id="chat-ask-title">' + esc(tr('需要你确认')) +
    '</h2><div class="chat-ask-fields">' + row.questions.map(fields).join('') +
    '</div><p role="alert"></p><footer><button class="btn btn-secondary" type="button">' +
    esc(tr('稍后回答')) + '</button><button class="btn btn-primary" type="submit">' +
    esc(tr('回答并继续')) + '</button></footer></form></dialog>';
  composer.before(wrap);
  const dialog = wrap.querySelector('dialog');
  const form = dialog.querySelector('form');
  const alert = form.querySelector('[role=alert]');
  const submit = form.querySelector('[type=submit]');
  const open = wrap.querySelector('button');
  const entry = { id: sessionId, call: row.callId, wrap, dialog };
  mounted.set(el, entry);
  open.onclick = () => { if (!dialog.open) dialog.showModal(); };
  form.querySelector('[type=button]').onclick = () => dialog.close();
  form.onsubmit = async ev => {
    ev.preventDefault();
    if (submit.disabled || !wrap.isConnected) return;
    const batch = answerPayloadOf(row, readAnswerPicks(form, row));
    if (!batch.ok) { alert.textContent = batch.error; return; }
    alert.textContent = '';
    submit.disabled = true;
    submit.textContent = tr('正在继续…');
    const result = await submitQuestionAnswer(faces, { ...row, sessionId }, batch.answers);
    if (!el.isConnected) return;
    if (!result.ok) {
      submit.disabled = false;
      submit.textContent = tr('回答并继续');
      alert.textContent = result.error;
    } else {
      dialog.close();
      const note = el.querySelector('[data-cc-note]');
      if (note) note.textContent = result.resumed ? tr('已回答') : tr('回答已保存，未能继续。') + result.error;
    }
    if (mounted.get(el) === entry) refresh();
  };
  open.click();
}
