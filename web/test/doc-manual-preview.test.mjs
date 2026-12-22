import test from 'node:test'
import assert from 'node:assert/strict'
import { consoleDom, modalShown, shownToast } from './helpers/console-dom.mjs'
import { render } from '../src/screens/designdoc-edit.js'
import { extractDocBlock, openDocChat, transcriptRows } from '../src/screens/doc-chat.js'
import { openDocumentHistory } from '../src/render/document-history.js'

const flush = () => new Promise((resolve) => setImmediate(resolve))
const assistant = (seq, text) => ({ seq, type: 'assistant/message', data: { content: [{ type: 'text', text }] } })
const user = (seq, text) => ({ seq, type: 'user/message', data: { source: { kind: 'user' }, content: [{ type: 'text', text }] } })

test('manual editing stays in the original pane and review opens in a separate dialog', async (t) => {
  const { app } = consoleDom(t)
  t.mock.method(globalThis, 'setInterval', () => 0)
  const content = '# 旧标题\nsample</textarea><script>bad</script>'
  const params = { repo: 'test', path: 'example.md' }
  render(app, { params, api: { request: async path => { assert.equal(path,'v1/session-policy'); return {ok:true} }, designDoc: async () => ({ ok: true, data: { ...params, content, sha: 'abcd' } }) } })
  await flush()
  const left = app.querySelector('.ddedit-left')
  const chat = app.querySelector('.ddedit-mid')
  const source = left.querySelector('[data-dc-source]')
  const button = left.querySelector('[data-dde-edit]')
  assert.equal(chat.querySelector('[data-dc-source]'), null)
  assert.ok(left.querySelector('[data-dde-history]'))
  assert.equal(source.value, content)
  assert.equal(left.querySelector('script'), null)
  button.click()
  source.value = '# 新标题'
  left.querySelector('[data-dc-compare-source]').click()
  await flush()
  const modal = app.querySelector('.dc-review')
  await modalShown(modal)
  assert.match(modal.querySelector('.diff').textContent, /新标题/)
  modal.querySelector('[data-dc-dismiss]').click()
  await flush()
  assert.equal(chat.querySelector('.diff'), null)
  assert.ok(chat.querySelector('[data-dc-preview]').disabled)
  button.click()
  button.click()
  assert.equal(source.value, '# 新标题')
  source.dispatchEvent(new Event('input'))
  assert.equal(left.querySelector('[data-dc-apply]'), null)
})

test('editor renders the intent immediately, preserves expanded messages across polling and uses the last draft on follow-up', async (t) => {
  const { app, window } = consoleDom(t)
  const events = []
  const calls = []
  let poll, release, stages = 0
  const pause = new Promise((resolve) => { release = resolve })
  t.mock.method(globalThis, 'setInterval', (callback) => { poll = callback; return 0 })
  const doc = { repo: 'docs', path: 'a/b.md' }
  const body = '# 草稿\n' + '长文'.repeat(420) + '\n```go\nexample\n```'
  const reply = '已修改。\n````md\n' + body + '\n````'
  window.__CC = { chatFaces: {
    create: async () => ({ status: 200, data: { sessionId: 's' } }),
    send: () => assert.fail('should never use ordinary chat'),
    reviseDocument: async (id, input) => {
      calls.push(input)
      await pause
      events.push(user(events.length + 1, input.text), assistant(events.length + 2, reply))
      return { status: 200 }
    },
    transcript: async () => ({ status: 200, data: { events } }),
    state: async () => ({ status: 200, data: { running: false } }),
  } }
  const opts = { mount: app, draftDoc: doc, refKey: 'doc-history-test', current: '# 原文', extractApply: extractDocBlock,
    ctx: { api: { request: async (route) => { assert.equal(route, 'v1/sessions/s/doc-edits'); stages++; return {ok:true} } } } }
  const controller = openDocChat(opts)
  const send = (text) => {
    app.querySelector('[data-dc-text]').value = text
    app.querySelector('[data-dc-send]').click()
  }
  send('我的一句话')
  assert.equal(app.querySelector('.dc-user').textContent, '我的一句话')
  assert.ok(app.querySelector('[data-dc-send]').disabled)
  await flush()
  assert.deepEqual(calls[0], { ...doc, text: '我的一句话', content: '# 原文' })
  release()
  await flush()
  assert.equal(app.querySelectorAll('.dc-user').length, 1)
  const details = app.querySelector('.dc-text details')
  details.open = true
  const box = app.querySelector('.dc-transcript')
  box.scrollTop = 88
  poll()
  await flush()
  events.push({seq:3,type:'turn/end',data:{reason:'completed'}})
  poll()
  await flush()
  assert.equal(app.querySelector('.dc-text details'), details)
  assert.ok(details.open)
  assert.equal(box.scrollTop,88)
  assert.equal(stages,1)
  send('再改')
  await flush()
  assert.equal(calls[1].content,body)
  assert.ok(details.open)
  assert.equal(app.querySelectorAll('.dc-user').length,2)
  controller.stop()
  const reopened = openDocChat(opts) // mounting again reads the same conversation
  await flush()
  assert.equal(app.querySelectorAll('.dc-user').length,2)
  assert.equal(stages,2)
  reopened.stop()
})

test('nested user messages are visible and non-user sources stay hidden', () => {
  assert.deepEqual(transcriptRows([
    {seq: 1, type:'user/message',data:{message:{text:'原话'}}},
    {seq: 2, type:'user/message',data:{source:{kind:'system'},text:'指令'}}
  ]),[{kind:'user',seq:1,text:'原话'}])
})

test('history viewer lists versions on the left, displays selected text and previous diff, and ignores a late selection', async (t) => {
  const { app } = consoleDom(t)
  let done
  const wait = new Promise((resolve) => { done = resolve })
  const versions = ['new','middle','first'].map((sha) => ({ sha, subject:sha, at:'2026-02-03T10:00:00Z' }))
  const closed = openDocumentHistory({ title:'文档历史', loadPage: async () => ({ versions, hasMore:false }),
    readText: async ({sha}) => sha === 'first' ? wait : '# ' + sha })
  const modal = app.querySelector('.modal')
  await modalShown(modal)
  await flush()
  assert.match(modal.querySelector('.diff-line.add').textContent,/new/)
  assert.match(modal.querySelector('.diff-line.del').textContent,/middle/)
  const pane = key => modal.querySelector('[data-history-pane="'+key+'"]')
  assert.deepEqual([...modal.querySelectorAll('[data-history-pane]')].map(p=>p.dataset.historyPane), ['list','diff','body'])
  modal.querySelector('[data-history-toggle="body"]').click()
  const expand = modal.querySelector('[data-history-expand="diff"]')
  expand.click()
  assert.ok(pane('body').hidden && pane('list').hidden)
  expand.click()
  assert.ok(pane('body').hidden && !pane('list').hidden)
  modal.querySelector('[data-history-index="1"]').click()
  modal.querySelector('[data-history-index="0"]').click()
  done('# first')
  await flush()
  assert.equal(pane('body').hidden,true)
  modal.querySelector('[data-history-reset]').click()
  assert.equal(pane('body').hidden,false)
  assert.match(modal.querySelector('article').textContent,/new/)
  modal.querySelector('[data-history-index="2"]').click()
  await flush()
  assert.match(modal.querySelector('article').textContent,/first/)
  assert.match(modal.querySelector('.doc-history-view').textContent,/初始版本/)
  modal.querySelector('[data-cc-modal-x]').click()
  await closed
})

test('opening an older editor extracts the original user sentence without staging its saved reply', async (t) => {
  const { app, window } = consoleDom(t)
  t.mock.method(globalThis, 'setInterval', () => 0)
  const doc = { repo:'design',path:'example.md' }
  const prompt = '请修改设计文档 design/example.md（当前全文为权威源，全文如下）。修改意图：只改这一句\n\n```\n# 旧文档\n```\n输出要求'
  const events = [user(1,prompt),assistant(2,'```md\n# 旧草稿\n```')]
  window.__CC = { chatFaces: {
    documentSession:async (d) => {assert.deepEqual(d, doc);return {status:200,data:{sessionId:'old'}}},
    create:async () => assert.fail(), reviseDocument:async () => assert.fail(),
    transcript:async (sid) => {assert.equal(sid,'old');return {status:200,data:{events}}},
    state:async () => ({status:200,data:{running:false}})
  }}
  const ctrl = openDocChat({mount:app,draftDoc:doc,baseSha:'new',current:'# 新文档',extractApply:extractDocBlock,
    ctx:{api:{request:async()=>assert.fail('must not re-stage')}}})
  await flush()
  assert.equal(app.querySelector('.dc-user').textContent,'只改这一句')
  assert.equal(app.querySelector('[data-dc-preview]').disabled,true)
  ctrl.stop()
})

test('document sessions restore only an allowed id and keep drafts and late events in their originating chat', async t => {
  const { app, window } = consoleDom(t)
  let poll, finish, dirty = false
  t.mock.method(globalThis, 'setInterval', fn => { poll = fn; return 0 })
  const doc = {repo:'design',path:'a.md'}
  const items = ['one','two'].map(sessionId=>({sessionId,baseSha:'base',title:sessionId}))
  const requests = []
  window.__CC = {chatFaces:{
    documentSession:async ()=>({status:200,data:{items,sessionId:'one'}}),
    create:async ()=>assert.fail(), reviseDocument:async ()=>assert.fail(),
    transcript:async id=>{
      requests.push(id)
      return {status:200,data:{sessionSeq:2,events:[user(1,id),assistant(2,'```md\n# '+id+'\n```')]}}
    },
    transcriptSince:async (id, seq)=>seq ? new Promise(resolve=>{finish=resolve}) : window.__CC.chatFaces.transcript(id),
    state:async ()=>({status:200,data:{running:false}})
  }}
  const open = () => openDocChat({mount:app,draftDoc:doc,baseSha:'base',current:'# x',extractApply:extractDocBlock,
    group:{many:()=>false,saving:()=>false,changed:()=>dirty},ctx:{api:{request:async()=>assert.fail('no staging on restore')}}})
  const key = 'doc-session:'+JSON.stringify(['design','a.md'])
  window.sessionStorage.setItem(key,'somebody-else')
  const ctrl=open()
  await flush()
  assert.deepEqual(requests,['one'])
  const picker=app.querySelector('[data-dc-sessions]')
  const text=app.querySelector('[data-dc-text]')
  const select=async value=>{
    picker.value=value
    picker.dispatchEvent(new window.Event('change'))
    await flush()
  }
  text.value='留在会话一'
  dirty=true
  await select('two')
  assert.equal(ctrl.sessionId(),'one')
  dirty=false
  poll()
  await select('two')
  assert.equal(text.value,'')
  assert.equal(ctrl.sessionId(),'two')
  finish({status:200,data:{events:[user(3,'late')],transcriptSince:2}})
  await flush()
  assert.equal(app.querySelector('.dc-user').textContent,'two')
  assert.doesNotMatch(app.querySelector('[data-dc-transcript]').textContent,/one|late/)
  text.value='第二条'
  await select('one')
  assert.equal(text.value,'留在会话一')
  await select('two')
  assert.equal(text.value,'第二条')
  ctrl.stop()
  const reopened=open()
  await flush()
  assert.equal(reopened.sessionId(),'two')
  reopened.stop()
})

test('a new named session is bound before messaging and survives a null transcript',async t=>{
  const {app,window}=consoleDom(t)
  t.mock.method(globalThis,'setInterval',()=>0)
  const doc={repo:'design',path:'b.md'}
  const mount=document.createElement('div')
  app.append(mount)
  let sent
  window.__CC={chatFaces:{
    documentSession:async ()=>({status:200,data:{items:[],sessionId:''}}),
    create:async body=>{sent=body;return {status:200,data:{sessionId:'named'}}},
    reviseDocument:async ()=>assert.fail(),
    transcript:async ()=>({status:200,data:{events:null}}),
    state:async ()=>({status:200,data:{running:false}})
  }}
  const chat=openDocChat({mount,draftDoc:doc,baseSha:'sha',current:'# a'})
  await flush()
  mount.querySelector('[data-dc-new]').click()
  await flush()
  await modalShown(app.querySelector('.modal'))
  app.querySelector('input[id^="cc-prompt-input"]').value='发布范围'
  app.querySelector('[data-cc-prompt-ok]').click()
  await flush()
  assert.deepEqual(sent,{editor:{...doc,baseSha:'sha',title:'发布范围'}})
  assert.equal(chat.sessionId(),'named')
  assert.equal(mount.querySelector('[data-dc-sessions]').value,'named')
  assert.equal(mount.querySelector('[data-dc-send]').disabled,false)
  chat.stop()
})

test('doc-edit keeps the last draft over questions, explicit saves, and version changes', async t => {
  const { app, window } = consoleDom(t)
  t.mock.method(globalThis, 'setInterval', () => 0)
  const events = [], inputs = [], stages = [], applied = []
  const drafts = ['# Access', null, null, '# Access\n\nAudit', null, '# Saved\n\nSSO']
  const doc = { repo: 'docs', path: 'admin.md' }
  window.__CC = { chatFaces: {
    create: async () => ({ status: 200, data: { sessionId: 'edits' } }),
    reviseDocument: async (id, input) => {
      assert.equal(id, 'edits')
      const text = drafts[inputs.length]
      inputs.push(input)
      events.push(user(events.length + 1, input.text),
        assistant(events.length + 2, text ? '```md\n' + text + '\n```' : '是否按刚才的定义继续？'))
      return { status: 200 }
    },
    transcript: async () => ({ status: 200, data: { events } }),
    state: async () => ({ status: 200, data: { running: false, policy: { plan: { designApply: 'direct' } } } }),
  } }
  const ctrl = openDocChat({mount: app, draftDoc: doc, baseSha: 'a', current: '# Start', extractApply: extractDocBlock,
    ctx: { api: { request: async (_, {body}) => { stages.push(body.content); return {ok:true} } } },
    applyModified: async text => { applied.push(text); return {ok:true, data:{sha:'b'}} },
  })
  t.after(() => ctrl.stop())
  const preview = app.querySelector('[data-dc-preview]')
  async function send(text) {
    app.querySelector('[data-dc-text]').value = text
    app.querySelector('[data-dc-send]').click()
    await flush()
  }
  await send('add operations')
  async function reviewThenCancel() {
    preview.click()
    await flush()
    const modal = app.querySelector('.dc-review')
    await modalShown(modal)
    assert.match(modal.querySelector('.diff').textContent, /Access/)
    modal.querySelector('[data-dc-dismiss]').click()
    await flush()
  }
  await reviewThenCancel()
  await send('add audit')
  assert.equal(inputs[1].content, '# Access')
  assert.equal(preview.disabled, false)
  assert.equal(app.querySelector('[data-dc-apply]'), null)
  await reviewThenCancel()
  await send('确认')
  assert.equal(inputs[2].text, '确认')
  assert.equal(inputs[2].content, '# Access')
  assert.deepEqual(applied, [])
  assert.deepEqual(stages, ['# Access'])
  await send('system log')
  assert.equal(inputs[3].content, '# Access')
  assert.deepEqual(stages, ['# Access', '# Access\n\nAudit'])
  await send('Apply')
  await shownToast(app)
  assert.deepEqual(applied, ['# Access\n\nAudit'])
  assert.equal(preview.disabled, true)
  ctrl.updateBase('# Saved', 'c')
  await send('which client?')
  assert.equal(preview.disabled, true)
  await send('SSO')
  assert.equal(inputs[5].content, '# Saved')
  assert.equal(inputs[5].baseSha, 'c')
})
