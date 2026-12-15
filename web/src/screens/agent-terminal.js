import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { t as tr } from '../core/i18n.js';
import { htmlModal } from './modal.js';

export async function openAgentTerminal(path) {
  const body = document.createElement('div');
  const status = document.createElement('p');
  status.setAttribute('role', 'status');
  status.textContent = tr('正在连接 Agent 终端…');
  const screen = document.createElement('div');
  screen.style.cssText = 'height:min(64vh,560px);padding:8px;background:#15191f';
  body.append(status, screen);
  const closed = htmlModal({ title: tr('续接 Agent 会话'), node: body, wide: true });
  const dialog = screen.closest('[data-cc-dialog]');
  if (!dialog) return;
  const shown = new Promise((resolve) => dialog.addEventListener('shown.bs.modal', () => resolve(true), { once: true }));
  if (!(await Promise.race([shown, closed.then(() => false)]))) return;

  const term = new Terminal({ cursorBlink: true, scrollback: 5000, fontSize: 13 });
  const fit = new FitAddon();
  term.loadAddon(fit);
  term.open(screen);
  fit.fit();

  const url = new URL('/' + path, window.location.origin);
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
  url.searchParams.set('cols', term.cols);
  url.searchParams.set('rows', term.rows);
  const socket = new WebSocket(url);
  socket.binaryType = 'arraybuffer';
  const encoder = new TextEncoder();
  term.onData((data) => {
    if (socket.readyState === WebSocket.OPEN) socket.send(encoder.encode(data));
  });
  socket.onopen = () => {
    status.textContent = tr('已连接 Agent 终端');
    term.focus();
  };
  socket.onmessage = (event) => term.write(new Uint8Array(event.data));
  socket.onclose = (event) => {
    status.textContent = event.code === 1000 ? tr('终端已关闭') : tr('Agent 终端连接已中断');
  };
  await closed;
  socket.close();
  term.dispose();
}
