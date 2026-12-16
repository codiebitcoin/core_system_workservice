import assert from 'node:assert/strict';
import test from 'node:test';
import { agentTerminalRoute, parseAgentTerminalLocation } from '../src/core/agent-terminal-route.js';
import { sessionLogViewHtml } from '../src/screens/session-log-view.js';

test('session details link to a standalone terminal tab', () => {
  const ref = { scope: 'global', name: 'session-raw-run808-agent' };
  const html = sessionLogViewHtml({ ref, run: 808 }, '');
  const link = html.match(/<a\b[^>]*\bdata-sesslog-resume\b[^>]*>/)?.[0];
  assert.match(link, /target="_blank"/);
  assert.match(link, /rel="noopener noreferrer"/);
  assert.match(link, /href="\?agent-terminal=808\/session-raw-run808-agent"/);
  const route = agentTerminalRoute(808, ref.name);
  assert.deepEqual(parseAgentTerminalLocation(route.href), route);
  assert.equal(route.path, 'v1/agent-terminal/808/session-raw-run808-agent');
  assert.equal(route.sessionHref, '#/doc/SessionLog/global/session-raw-run808-agent');
});

test('terminal tab rejects extra or malformed path segments', () => {
  assert.equal(parseAgentTerminalLocation(''), null);
  assert.equal(parseAgentTerminalLocation('?agent-terminal=0/session'), null);
  assert.equal(parseAgentTerminalLocation('?agent-terminal=1/%2F%2Felsewhere'), null);
  assert.equal(parseAgentTerminalLocation('?agent-terminal=1/../session'), null);
  assert.equal(parseAgentTerminalLocation('?agent-terminal=1'), null);
});
