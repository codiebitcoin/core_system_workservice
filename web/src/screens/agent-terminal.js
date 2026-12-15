import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { t as tr } from '../core/i18n.js';

export function mountAgentTerminal(root, route) {
  const doc = root.ownerDocument;
  const win = doc.defaultView;
  doc.title = tr('Agent 终端');
  const page = doc.createElement('main');
  page.className = 'agent-terminal-tab';
  page.dataset.agentTerminal = '';
  const header = doc.createElement('header');
  const title = doc.createElement('h1');
  title.textContent = tr('Agent 终端');
  const status = doc.createElement('span');
  status.setAttribute('role', 'status');
  status.textContent = tr('正在连接 Agent 终端…');
  const session = doc.createElement('a');
  const details = new URL(win.location.href);
  details.searchParams.delete('agent-terminal');
  details.hash = route.sessionHref;
  session.href = details.href;
  session.textContent = tr('查看会话详情');
  const screen = doc.createElement('div');
  screen.className = 'agent-terminal-tab-screen';
  header.append(title, status, session);
  page.append(header, screen);
  root.replaceChildren(page);

  const term = new Terminal({ cursorBlink: true, scrollback: 5000, fontSize: 13 });
  const fit = new FitAddon();
  term.loadAddon(fit);
  term.open(screen);
  fit.fit();

  const url = new URL('/' + route.path, win.location.origin);
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
  const cols = Math.max(40, Math.min(240, term.cols));
  const rows = Math.max(12, Math.min(80, term.rows));
  if (cols !== term.cols || rows !== term.rows) term.resize(cols, rows);
  url.searchParams.set('cols', cols);
  url.searchParams.set('rows', rows);

  const socket = new win.WebSocket(url);
  socket.binaryType = 'arraybuffer';
  const encoder = new TextEncoder();
  term.onData((data) => {
    if (socket.readyState === win.WebSocket.OPEN) socket.send(encoder.encode(data));
  });
  socket.onopen = () => {
    status.textContent = tr('已连接 Agent 终端');
    term.focus();
  };
  socket.onmessage = (event) => term.write(new Uint8Array(event.data));
  socket.onclose = (event) => {
    status.textContent = event.code === 1000 ? tr('终端已关闭') : tr('Agent 终端连接已中断');
  };
  win.addEventListener('pagehide', () => {
    socket.close();
    term.dispose();
  }, { once: true });
  win.addEventListener('pageshow', (event) => {
    if (event.persisted) win.location.reload();
  });
}
