import { test } from 'node:test';
import assert from 'node:assert/strict';
import { managedObjectStatusHtml } from '../src/screens/objects.js';
import { setLocale } from '../src/core/i18n.js';

test('the editor displays the loaded revision and does not invent a status', () => {
  setLocale('zh');
  assert.match(managedObjectStatusHtml({ state: 'active', resourceVersion: 4 }), /运行对象已加载 · r4/);
  assert.match(managedObjectStatusHtml({ state: 'invalid' }), /运行对象声明无效/);
  assert.equal(managedObjectStatusHtml(null), '');
});
