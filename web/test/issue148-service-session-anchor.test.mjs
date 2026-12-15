// issue148-service-session-anchor.test.mjs —— #148 执行期 service 会话可见机械锚：
// ① 纯函数：service-spawns 投影按 run+node 取锚（含宿主日志路径/状态，多条取最新 Seq，
//    缺席皆空）——执行期抽屉据此读转录、锚缺席据此示日志路径兜底；
// ② 源码锚：runScreen 注水器确实查询 serviceSpawns 且以锚 sid 为转录源、兜底词形在场；
//    api.js 暴露 service-spawns 面。
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { wfServiceSpawnAnchor } from '../src/screens/workflow-drawer.js'

const RESP = {
  ok: true,
  data: {
    records: [
      { Seq: 1, Run: 412, Node: 'developer-system', Session: 'session-old', LogPath: '/logs/old.log', Status: 'spawned' },
      { Seq: 2, Run: 412, Node: 'developer-system', Session: 'session-live', LogPath: '/logs/live.log', Status: 'spawned' },
      { Seq: 3, Run: 413, Node: 'developer-system', Session: 'session-other', LogPath: '/logs/other.log', Status: 'spawned' },
      { Seq: 4, Run: 412, Node: 'batch-judge', Session: 'session-judge', LogPath: '/logs/judge.log', Status: 'completed' },
    ],
  },
}

test('#148 按 run+node 取最新会话锚 + 宿主日志路径 + 状态', () => {
  const a = wfServiceSpawnAnchor(RESP, 412, 'developer-system')
  assert.equal(a.sid, 'session-live', '多条取 Seq 最大（执行中最新锚）')
  assert.equal(a.logPath, '/logs/live.log')
  assert.equal(a.status, 'spawned')
})

test('#148 锚缺席（仅日志路径）如实返回空 sid，供抽屉显式示缺口', () => {
  const onlyLog = { ok: true, data: { records: [{ Seq: 9, Run: 429, Node: 'developer-system', Session: '', LogPath: '/logs/run429.log', Status: 'spawned' }] } }
  const a = wfServiceSpawnAnchor(onlyLog, 429, 'developer-system')
  assert.equal(a.sid, '')
  assert.equal(a.logPath, '/logs/run429.log')
  assert.equal(a.status, 'spawned')
})

test('#148 run/node 不匹配或面缺席=空锚', () => {
  assert.deepEqual(wfServiceSpawnAnchor(RESP, 999, 'developer-system'), { sid: '', logPath: '', status: '' })
  assert.deepEqual(wfServiceSpawnAnchor(RESP, 412, 'nope'), { sid: '', logPath: '', status: '' })
  assert.deepEqual(wfServiceSpawnAnchor(null, 412, 'developer-system'), { sid: '', logPath: '', status: '' })
  assert.deepEqual(wfServiceSpawnAnchor({ ok: false }, 412, 'developer-system'), { sid: '', logPath: '', status: '' })
})


test('#148 展开节点会话按运行和节点找在途会话，读取转录或宿主日志锚', () => {
  const body = readFileSync(new URL('../src/screens/workflows.js', import.meta.url), 'utf8');
  assert.match(body, /wfServiceSpawnAnchor\(await ctx\.api\.serviceSpawns\(\), runNo, anchor\.node\)/);
  assert.match(body, /spawn\.sid \|\| anchor\.session/);
  assert.match(body, /faces\.transcript\(sid, 60\)/);
  assert.match(body, /spawn\.logPath/);
  const api = readFileSync(new URL('../src/core/api.js', import.meta.url), 'utf8');
  assert.match(api, /serviceSpawns: \(\) => request\('v1\/workflows\/service-spawns'\)/);
});
