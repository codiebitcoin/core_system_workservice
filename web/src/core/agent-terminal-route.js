export function agentTerminalRoute(run, name) {
  if (!/^[1-9]\d*$/.test(String(run)) || typeof name !== 'string' || !/^[a-z0-9][a-z0-9_-]*$/.test(name)) return null;
  return {
    href: '?agent-terminal=' + run + '/' + name,
    path: 'v1/agent-terminal/' + run + '/' + name,
    sessionHref: '#/doc/SessionLog/global/' + name,
  };
}

export function parseAgentTerminalLocation(search) {
  const value = new URLSearchParams(search).get('agent-terminal') || '';
  const [run, name, ...extra] = value.split('/');
  return extra.length ? null : agentTerminalRoute(run, name);
}
