import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseSessionLog, sessionLogViewHtml } from '../src/screens/session-log-view.js';
import { parseSessionTurns, sessionLogTurnsHtml } from '../src/screens/session-transcript.js';

test('archived role headings show the request, tools and assistant separately', () => {
  const request = 'Read the reference.\n\nAssistant\nThis line is part of the saved prompt.';
  const context = { run: 789, workflow: 'conversation-check', node: 'check', planItem: { reference: 'sample-ref' } };
  const prompt = request + '\n\nWorkflow context (JSON):\n' + JSON.stringify(context) +
    '\n\n【装配上下文·ContextPack（RAG 检索）】\nInjected workspace notes';
  const transcript = 'User\n' + prompt + '\n\nTool\nfinished\n\nAssistant\nsample-ref\n\n' +
    '```text\nAssistant\nstill part of the document\n```' +
    '\n\nAssistant\nSecond response.';
  const parsed = parseSessionTurns({ prompt, transcript });
  assert.deepEqual(parsed.turns.map((turn) => turn.role), ['user', 'tool', 'assistant', 'assistant']);
  assert.equal(parsed.turns[0].text, request);
  assert.deepEqual(JSON.parse(parsed.turns[0].workflowContext), context);
  assert.match(parsed.turns[0].contextText, /workspace notes/);
  assert.match(parsed.turns[2].text, /Assistant\nstill part of the document/);

  const html = sessionLogTurnsHtml(parsed);
  assert.match(html, /aria-label="工作流指令"/);
  assert.match(html, /<details class="sesslog-disclosure sesslog-workflow-context">/);
  assert.match(html, /data-sesslog-ctxpack/);
  assert.match(html, /<details[^>]*><summary>工具输出/);
  assert.doesNotMatch(html, /data-sesslog-turn="\d+"[^>]*><header[^>]*>[^<]*#\d+/);
});

test('unclosed fences inside the known request do not absorb the archived reply', () => {
  const prompt = 'Explain this snippet\n```yaml\nkind: Doc';
  const parsed = parseSessionTurns({ prompt, transcript: 'User\n' + prompt + '\n\nAssistant\nThis is a document.' });
  assert.deepEqual(parsed.turns.map(({ text }) => text), [prompt, 'This is a document.']);
});

test('bracketed archive keeps literal role markers and tool text inside fences', () => {
  const parsed = parseSessionTurns({ transcript: [
    '【user】', 'show example', '【assistant】', '~~~text', '【user】', '⚙ tool literal', '~~~',
  ].join('\n') });
  assert.deepEqual(parsed.turns.map(({ role }) => role), ['user', 'assistant']);
  assert.match(parsed.turns[1].text, /⚙ tool literal/);
  assert.deepEqual(parsed.turns[1].tools, []);
});

test('conversation has document previews and preserves formatted data blocks', () => {
  const model = parseSessionLog(`kind: SessionLog
spec:
  attachments:
    - {name: run.pdf, size: 120, preview: pdf, url: /v1/chat/sessions/session-test/attachments/ABCDEF234}
  transcript: |
    User
    Check forecast

    Assistant
    {"values":[1,2]}

    Assistant
    apiVersion: core/v1
    kind: Doc
  refs:
    docs:
      - {kind: Doc, scope: global, name: forecast}
`);
  const html = sessionLogViewHtml(model, '');
  assert.match(html, /class="md-code-lang">JSON</);
  assert.match(html, /class="md-code-lang">YAML</);
  assert.match(html, /data-session-doc="/);
  assert.match(html, /data-go="doc\/Doc\/global\/forecast"/);
  assert.match(html, /data-chat-file-preview="\/v1\/chat\/sessions\/session-test\/attachments\/ABCDEF234"/);
});
