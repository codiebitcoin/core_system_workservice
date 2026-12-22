import test from 'node:test';
import assert from 'node:assert/strict';
import { Window } from 'happy-dom';
import { syncQuestion, chatQuestion, waiting } from '../src/screens/chat-ask.js';
import { mapTranscript } from '../src/screens/chat-nodes.js';
const event = {type:'tool/call', seq:1, data:{channel:'chat', name:'ask_user_question', callId:'c1',
  arguments:JSON.stringify({questions:[{id:'q1',question:'部署到哪里？',options:[{label:'预发'}, {label:'测试'}]},
    {id:'q2',question:'验证项 <img>',multiSelect:true,options:[{label:'编译'},{label:'日志'}]}]})}};
test('workflow questions remain in the collaboration inbox', () => {
  assert.equal(chatQuestion([{...event,data:{...event.data,channel:'workflow'}}]),undefined);
  assert.equal(chatQuestion([{...event,data:{...event.data,channel:undefined}}]),undefined);
  assert.equal(chatQuestion([event,{type:'tool/result',data:{callId:'c1',content:'{"answers":[]}'}}]),undefined);
  assert.equal(mapTranscript([event])[0].kind,'assistant');
});
test('ask dialog waits, keeps edits across polls and submits only once', async () => {
  const win = new Window();
  const root=win.document.body;
  root.innerHTML='<div data-cc-composer></div><div data-cc-note></div>';
  let sent=[], refresh=0;
  const render=(events)=>syncQuestion(root,{answerQuestion:async (...args)=>{sent.push(args);return {status:200,data:{resumed:true}}}},events,'s1',()=>refresh++);
  render([event]);
  const dlg=root.querySelector('dialog'), form=dlg.querySelector('form');
  assert.equal(dlg.open,true);
  assert.equal(dlg.querySelector('img'),null);
  await form.onsubmit({preventDefault(){}});
  assert.equal(sent.length,0);
  dlg.querySelector('input[type=radio]').click();
  for (const x of dlg.querySelectorAll('input[type=checkbox]')) x.click();
  dlg.querySelector('[data-aq-custom]').value='补充';
  dlg.close();
  render([event]);
  assert.ok(waiting(root));
  assert.equal(dlg.open,false);
  root.querySelector('button').click();
  await Promise.all([1,2].map(()=>form.onsubmit({preventDefault(){}})));
  assert.deepEqual(sent,[['s1','c1',[{id:'q1',selected:['预发'],custom:'补充'},{id:'q2',selected:['编译','日志']}]]]);
  assert.equal(refresh,1);
  render([event,{type:'user/message',data:{source:{kind:'user-question-reply',callId:'c1'}}}]);
  assert.equal(waiting(root),false);
  assert.equal(root.querySelector('dialog'),null);
  await win.happyDOM.close();
});
