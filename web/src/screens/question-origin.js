import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';

export function questionRunRoute(row, session = false) {
  if (!row.workflow || !Number.isSafeInteger(row.run) || row.run <= 0) return '';
  const q = new URLSearchParams();
  if (row.node) q.set('node', row.node);
  if (session && row.node && row.agentSessionId) q.set('agentSession', row.agentSessionId);
  return 'wf/' + encodeURIComponent(row.workflow) + '/r/' + row.run + (q.size ? '?' + q : '');
}

export function questionOrigin(row, chat) {
  const route = questionRunRoute(row);
  if (!route) return chat;
  const parts = ['<a href="#/' + esc(route.split('?')[0]) + '">' + esc(row.workflow + ' #' + row.run) + '</a>'];
  if (row.node) parts.push('<a href="#/' + esc(route) + '">' + esc(tr('节点') + ' ' + row.node) + '</a>');
  else parts.push(esc(tr('未记录节点')));
  if (row.agent && row.source !== 'connector') parts.push(esc(row.agent));
  if (row.agentSessionId && row.node) {
    parts.push('<a class="mono" href="#/' + esc(questionRunRoute(row, true)) + '">' +
      esc(tr('Agent 会话') + ' ' + row.agentSessionId) + '</a>');
  } else if (row.questionSource === 'provider') {
    parts.push(esc(row.preflight ? tr('预检阶段，尚未创建 Agent 会话') : tr('未记录 Agent 会话')));
  }
  if (row.sessionId) parts.push(esc(tr('发起会话')) + ' ' + chat);
  return parts.join(' · ');
}

// Match both keys against the trace. Never open the most recent session
// as a substitute for a different attempt on the same node.
export function focusQuestionOrigin(shell, hash, hydrate) {
  const q = new URLSearchParams(hash.split('?')[1] || '');
  const name = q.get('node');
  if (!name) return true;
  const node = [...shell.querySelectorAll('[data-run-node-toggle]')].find(n => n.dataset.runNodeToggle === name);
  if (!node) return false;
  node.open = true;
  const sid = q.get('agentSession');
  const hit = sid && [...node.querySelectorAll('[data-agent-session-id]')].find(x => x.dataset.agentSessionId === sid);
  const section = hit && hit.closest('[data-run-section]');
  if (sid && !section && node.ownerDocument) {
    const msg = node.ownerDocument.createElement('p');
    msg.className = 'small faint';
    msg.textContent = tr('尚无对应会话的归档或回执') + ' · ' + sid;
    node.querySelector('summary')?.after(msg);
  }
  if (section) {
    section.open = true;
    void hydrate(section);
  }
  (section || node).scrollIntoView?.({ block: 'center' });
  return true;
}
