import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { loadYaml, renderMarkdown, splitFrontmatter } from '../render/md.js';

// A diagnosis is a separate document. It cannot certify execution, change
// the run's status or replace the original connector failure.
export function collectorFinding(run, event) {
  if (!run?.eventId || event?.eventId !== run.eventId || event.source !== 'connector' ||
      typeof run.dedupKey !== 'string' || !run.dedupKey.startsWith('collector:') || run.dedupKey !== event.dedupKey) return null;
  let data;
  try { data = JSON.parse(event.note); } catch { return null; }
  const f = data?.finding;
  if (data?.kind !== 'Collector' || !f || ![data.ticket, f.environment, f.namespace, f.service, f.rule]
    .every(v => typeof v === 'string' && v.length > 0) || !Number.isSafeInteger(f.count) || f.count < 1) return null;
  return { ...f, ticket: data.ticket };
}

export async function readRunBugDoc(api, trace) {
  const run = trace?.run;
  if (run?.status !== 'failed' || !run.workflowScope || !Number.isSafeInteger(run.run) || run.run <= 0) return null;
  const f = collectorFinding(run, trace.events?.find(e => e.eventId === run.eventId));
  if (!f) return null;
  const scope = run.workflowScope;
  const name = 'bug-run' + run.run;
  try {
    const { ok, data } = await api.object('Doc', scope, name);
    if (!ok || data?.kind !== 'Doc' || data.scope !== scope || data.name !== name) return null;
    const { fm, body } = splitFrontmatter(data.content);
    const header = loadYaml(fm);
    const s = header?.spec;
    if (!body.trim() || typeof header?.title !== 'string' || header?.kindType !== 'BugDoc' || header.scope !== scope || header.name !== name ||
        s?.runId !== run.run || s.eventId !== run.eventId || s.sourceRef !== run.dedupKey ||
        s.workflowRef !== 'Workflow/' + scope + '/' + run.workflow ||
        ['ticket', 'service', 'namespace', 'environment'].some(k => f[k] !== s[k])) return null;
    return { title: header.title, error: s.error, frame: s.frame, summary: s.summary, body };
  } catch {
    // An absent, malformed or inaccessible document must not hide the trace.
    return null;
  }
}

export function runBugDocHtml(doc) {
  if (!doc?.body) return '';
  return '<details class="run-bug-doc" data-run-section="bug-doc" data-run-bug-doc>' +
    '<summary><strong>' + esc(tr('详细 Bug 报告')) + '</strong> ' +
    esc(doc.summary || doc.title || '') +
    (doc.frame ? '<code>' + esc(doc.frame) + '</code>' : '') +
    '</summary><div class="chat-md">' + renderMarkdown(doc.body) + '</div></details>';
}
