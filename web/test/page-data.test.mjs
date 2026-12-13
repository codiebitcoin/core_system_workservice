import assert from 'node:assert/strict';
import test from 'node:test';
import { createRouter } from '../src/core/router.js';
import { snapshotQueryOf } from '../src/core/page-data.js';

test('navigation cancels the old route, repaint keeps the same lifetime', () => {
  const saved = globalThis.location;
  globalThis.location = { hash: '#/setup' };
  try {
    const view = {};
    let setupSignal;
    const router = createRouter();
    router.route('setup', () => { setupSignal = router.current.signal; });
    router.route('approvals', () => {});
    router.mount(view);
    const first = setupSignal;
    router.render();
    assert.equal(setupSignal, first);
    assert.equal(first.aborted, false);
    globalThis.location.hash = '#/approvals';
    router.render();
    assert.equal(first.aborted, true);
    assert.equal(router.current.signal.aborted, false);
  } finally {
    if (saved === undefined) delete globalThis.location;
    else globalThis.location = saved;
  }
});

test('interactive pages request their own sections instead of the full snapshot', () => {
  const get = (route) => new URLSearchParams(snapshotQueryOf(route));
  assert.equal(get('setup').toString(), '');
  assert.equal(get('home').get('fields'), 'schemeKinds,writeGate');
  assert.equal(get('proposals').get('fields'), 'schemeKinds,writeGate,drafts');
  assert.match(get('events').get('fields'), /eventTypes,events/);
  assert.equal(get('events').get('objectKinds'), 'Agent,Workflow,ServiceDesc');
});
