/* issue252-network-rows.test.mjs —— #252 验收：镜像源/网络代理页永「在册 0」。
 * 快照 objects 是 {Kind:[refs]} dict，refs 只带键/rv（正文懒取）。页面必须先归一化
 * 形状再判定在册；空态只能来自「归一化后确实没有行」。 */

import { test } from 'node:test';
import assert from 'node:assert/strict';

import {
  MIHOMO_PROXY, networkProviderYaml, mirrorSourceYaml, networkRowsOf, objectRowsOf,
} from '../src/screens/network-config.js';
import { createStore } from '../src/core/store.js';

const providerContent = networkProviderYaml('host-mihomo', { proxyHttp: MIHOMO_PROXY });
const mirrorContent = mirrorSourceYaml('usalong', { dockerRegistry: 'https://usalong.example.com' });

test('#252 networkRowsOf 接受 {Kind:[refs]} 快照 dict（不再当空数组）', () => {
  const snapshot = {
    Provider: [
      { kind: 'Provider', scope: 'global', name: 'host-mihomo', resourceVersion: 2, content: providerContent },
      { kind: 'Provider', scope: 'global', name: 'openai-default', resourceVersion: 3, content: 'kind: Provider\nspec: {kind: openai}\n' },
    ],
    MirrorSource: [
      { kind: 'MirrorSource', scope: 'global', name: 'usalong', resourceVersion: 4, content: mirrorContent },
    ],
  };
  const rows = networkRowsOf(snapshot);
  assert.deepEqual(rows.providers.map((r) => r.name), ['host-mihomo']);
  assert.deepEqual(rows.mirrors.map((r) => r.name), ['usalong']);
});

test('#252 networkRowsOf 接受 {key: row} 对象字典（key 可推 kind）', () => {
  const dict = {
    'Provider/global/host-mihomo': { name: 'host-mihomo', scope: 'global', resourceVersion: 5, content: providerContent },
    Provider: { name: 'openai-default', scope: 'global', content: 'kind: Provider\nspec: {kind: openai}\n' },
    'MirrorSource/global/usalong': { name: 'usalong', scope: 'global', content: mirrorContent },
  };
  const rows = networkRowsOf(dict);
  assert.deepEqual(rows.providers.map((r) => r.name), ['host-mihomo']);
  assert.deepEqual(rows.mirrors.map((r) => r.name), ['usalong']);
});

test('#252 objectRowsOf 归一化 resourceVersion→rv 且不丢 kind', () => {
  const rows = objectRowsOf({
    Provider: [{ name: 'host-mihomo', scope: 'global', resourceVersion: 7 }],
  });
  assert.equal(rows.length, 1);
  assert.equal(rows[0].kind, 'Provider');
  assert.equal(rows[0].rv, 7);
});
