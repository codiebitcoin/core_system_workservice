
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { normalizeContext, renderSessionCtx } from '../src/screens/sessionctx.js';

test('#261 会话上下文面板同源：启用 skill 可见，停用后不出现', () => {
  const model = normalizeContext({ sessionId: 's-1', pack: { skills: [{ name: 'patrol-drift', description: '巡检' }] } });
  assert.equal(model.skills.length, 1);
  const html = renderSessionCtx(model);
  assert.match(html, /data-cc-ctx-skills="1"/);
  assert.match(html, /patrol-drift/);
  const empty = renderSessionCtx(normalizeContext({ sessionId: 's-2', pack: { skills: [] } }));
  assert.match(empty, /data-cc-ctx-skills="0"/);
  assert.doesNotMatch(empty, /data-cc-ctx-skills="1"/);
});
