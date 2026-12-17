import test from 'node:test'
import assert from 'node:assert/strict'
import { panelHtml } from '../src/screens/doc-chat.js'
test('the explicit design document preview escapes source text and does not enable ordinary chat Apply', () => {
  assert.doesNotMatch(panelHtml({}), /data-dc-source/)
  const s = panelHtml({manualDoc: 'sample</textarea><script>bad</script>'})
  assert.match(s, /data-dc-compare-source/)
  assert.match(s, /data-dc-preview disabled/)
  assert.doesNotMatch(s, /<script>bad/)
})
