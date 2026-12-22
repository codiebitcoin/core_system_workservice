import test from 'node:test';
import assert from 'node:assert/strict';
import { patchDocuments, applyDocumentSet } from '../src/screens/document-set.js';

const baseline = [{path:'design.md',content:'首版\n重复\n重复\n'}, {path:'goal.md',content:''}];
const block = edits => '建议\n```doc-edits\n' + JSON.stringify({edits}) + '\n```';
const first = {path:'design.md', find:'首版', replace:'新版 $&'};
test('collection edits preserve formatting, reject ambiguous targets and never mutate the baseline', () => {
  const next = patchDocuments(baseline, block([first,{path:'goal.md',find:'',replace:'新目标'}]));
  assert.equal(next.get('design.md'), '新版 $&\n重复\n重复\n');
  assert.equal(next.get('goal.md'), '新目标');
  for (const edit of [{find:'重复'}, {find:'未知'}, {find:''}, {path:'other.md'}]) {
    assert.throws(() => patchDocuments(baseline,block([first,{...first,...edit}])));
  }
  assert.equal(baseline[0].content, '首版\n重复\n重复\n');
  assert.equal(patchDocuments(baseline,'普通回复'), null);
});
test('dry-run all first, stop on conflict and report completed filenames only', async () => {
  const files = ['a.md','b.md','c.md'].map(path => ({path,baseSha:'base-'+path,next:'new'}));
  for (const [fail, expected] of [[2,[]],[5,['a.md']],[0,['a.md','b.md','c.md']]]) {
    const calls=[], saved=[];
    const api = {request:async (url,{body}) => {
      assert.equal(url, 'v1/design-docs/apply');
      assert.equal(body.baseSha, 'base-' + body.path);
      assert.equal(body.dryRun,calls.length<3);
      assert.equal(body.designConfirmed,!body.dryRun);
      calls.push(body);
      return calls.length===fail ? {ok:false,error:'conflict'} : {ok:true,data:{sha:'next'}};
    }};
    const run = applyDocumentSet({api},'docs',files,'session', path => saved.push(path));
    if (fail) await assert.rejects(run,/conflict/); else await run;
    assert.deepEqual(saved, expected);
    assert.equal(calls.length,fail || 6);
  }
});
