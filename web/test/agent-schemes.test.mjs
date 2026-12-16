import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import yaml from 'js-yaml';
import { setLocale } from '../src/core/i18n.js';
import { policyStages } from '../src/screens/session-policy.js';
import { bindWorkflowDoc } from '../src/screens/workflow-bindings.js';
import { draftEvidence, sourceRows, turnSources } from '../src/screens/policy-sources.js';
import { isApplyCommand, approveDesign } from '../src/screens/design-apply-policy.js';

test('the same stage contracts render in Chinese and English for chat and work',async()=>{
  const plans=yaml.load(readFileSync(new URL('../../internal/sessionpolicy/defaults.yaml',import.meta.url),'utf8'));
  for (const [locale,labels] of [
    ['zh',['背景装配','预更新草稿','属性回整','工作执行','经验写回']],
    ['en',['Context assembly','Draft preparation','Metadata reconciliation','Work execution','Experience writeback']]
  ]) {
    await setLocale(locale);
    const chat=policyStages(plans.ChatScheme),work=policyStages(plans.WorkScheme);
    for (const i of [0,1,2]) assert.ok(chat.includes(labels[i]),labels[i]);
    for (const i of [0,3,4]) assert.ok(work.includes(labels[i]),labels[i]);
  }
  await setLocale('zh');
});
test('workflow migration is explicit and an agent swap preserves work and memory',()=>{
  const original={spec:{enabled:false,unknown:1,phases:[{unit:'agent',name:'check',op:'old',prompt:'review',contextPassing:{fields:['trigger']},params:{unknown:true}}]}};
  const change={index:0,agentRef:'Agent/global/dsh',workRef:'WorkScheme/cored/review',imports:'RuleScheme/cored/check'};
  const input={imports:'MemoryScheme/global/default',nodes:[change]};
  assert.throws(()=>bindWorkflowDoc(original,input));
  change.migrate=true;
  const first=bindWorkflowDoc(original,input);
  assert.equal(original.spec.phases[0].prompt,'review');
  assert.equal(first.spec.phases[0].prompt,undefined);
  assert.deepEqual(first.spec.phases[0].params,{unknown:true});
  change.agentRef='Agent/global/codex';
  const second=bindWorkflowDoc(first,input);
  first.spec.phases[0].agentRef=change.agentRef;
  assert.deepEqual(first,second);
});
test('draft status, configured references and actual sources remain distinct',()=>{
  assert.match(draftEvidence({kind:'ChatMode'}, {status:404},''),/暂无待审草稿/);
  assert.match(draftEvidence({kind:'ChatMode'}, {status:403},''),/无权查看/);
  assert.match(sourceRows({refDocs:['DesignDoc/cored-builtin/concepts/event.md']}),/concepts%2Fevent.md/);
  assert.match(turnSources([{type:'turn/start',data:{sources:[{ref:'Rule/global/demo'}],memory:{ref:'MemoryScheme/global/default',chars:3}}}]),/Rule\/global\/demo/);
});
test('only explicit design commands initiate review, direct follows the selected scheme',async()=>{
  assert.ok(isApplyCommand('确认') && isApplyCommand('Apply'));
  assert.equal(isApplyCommand('不要 Apply'),false);
  assert.deepEqual(await approveDesign({},[],{plan:{designApply:'direct'}}),{designConfirmed:false});
});
