import test from 'node:test';
import assert from 'node:assert/strict';
import { consoleDom } from './helpers/console-dom.mjs';
import { render } from '../src/screens/designdoc-edit.js';
import { designDraft } from '../src/screens/design-draft.js';

const tick = () => new Promise(resolve => setImmediate(resolve));
const file = () => ({repo:'docs', path:'a/intro.md', content:'published', next:'published', sha:'v1'});
function service() {
  const rows = new Map(), requests = [];
  let id = 0;
  const api = {
    designDoc: async () => ({ok:true,data:file()}),
    designDraft: async (repo,path) => rows.has(path) ? {ok:true,data:rows.get(path)} : {ok:false,status:404},
    async request(url, opts = {}) {
      if (url === 'v1/session-policy') return {ok:true};
      requests.push(url);
      assert.equal(url,'v1/design-docs/draft');
      const body = opts.body;
      if ((rows.get(body.path)?.updatedAt || '') !== body.expectedUpdatedAt) return {ok:false,status:409};
      const data = {...body, updatedAt:'v'+ ++id};
      rows.set(body.path,data);
      return {ok:true,data};
    },
  };
  return {api,rows,requests};
}

test('navigating away flushes a manual edit, and returning opens that draft without Apply', async t => {
  const {app} = consoleDom(t);
  t.mock.method(globalThis,'setInterval',()=>0);
  const {api,rows,requests} = service();
  const params = {repo:'docs',path:'a/intro.md'};
  const ctrl = new AbortController();
  render(app,{params,api,signal:ctrl.signal});
  await tick();
  app.querySelector('[data-dde-edit]').click();
  const source = app.querySelector('[data-dc-source]');
  source.value = 'still thinking';
  source.dispatchEvent(new Event('input'));
  ctrl.abort();
  app.replaceChildren();
  const next = new AbortController();
  render(app,{params,api,signal:next.signal});
  await tick();
  assert.equal(rows.get(params.path).content,'still thinking');
  assert.equal(app.querySelector('[data-dc-source]').value,'still thinking');
  assert.equal(app.querySelector('[data-dde-manual]').hidden,false);
  assert.match(app.querySelector('[data-set-progress]').textContent,/尚未 Apply/);
  assert.deepEqual(requests,['v1/design-docs/draft']);
  next.abort();
});
test('another tab cannot silently replace a draft or publish unseen changes',async()=>{
  const {api,rows} = service();
  const a=file(), b=file();
  const first=designDraft({api},a.repo,a,()=>{}), second=designDraft({api},b.repo,b,()=>{});
  await Promise.all([first.restore(),second.restore()]);
  a.next='first';first.edited();assert.equal(await first.flush(),true);
  b.next='second';second.edited();assert.equal(await second.flush(),false);
  assert.equal(rows.get(a.path).content,'first');
  assert.match(second.status(),/别处/);
  await assert.rejects(second.review('second'),/别处/);
  assert.equal(b.next,'second');
});
test('a newer published revision is visible until explicit review and only the reviewed draft can be applied',async()=>{
  const {api,rows} = service();
  const f=file(), d=designDraft({api},f.repo,f,()=>{});
  rows.set(f.path,{...f,content:'thought',baseSha:'old',updatedAt:'draft'});
  assert.equal(await d.restore(),true);
  assert.match(d.status(),/原文已更新/);
  assert.equal(f.next,'thought');
  await assert.rejects(d.review('not reviewed'));
  assert.equal(await d.review('thought'),'v1');
  assert.equal(rows.get(f.path).baseSha,'v1');
  d.reset();
  assert.equal(d.revision(),'');
});
