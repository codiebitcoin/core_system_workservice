import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import yaml from 'js-yaml';
import { Window } from 'happy-dom';
import { workflowStudioHtml, bindWorkflowStudio } from '../src/screens/workflow-studio.js';
import { NODE_UNITS, defaultLoopSpec, buildWorkflowYaml } from '../src/screens/workflow-spec.js';

const setup = yaml.load(readFileSync(new URL('../../internal/setup/default_scheme.yaml', import.meta.url), 'utf8'));
const units = /unit: ([\w|]+)/.exec(setup.spec.kinds.find(k => k.kind === 'ConnectorOps').spec.flow)[1].split('|');
const sample = { name: 'check', phase: 'Verify', title: 'check', unit: 'nodeExecute',
  nodeExecute: 'NodeExecuteOps/global/check', op: 'run', params: { path: 'a, b: #1', enabled: false } };

function studio(node = sample, choices = units) {
  const window = new Window();
  const host = window.document.body;
  const spec = { phases: [node], custom: { flag: false } };
  const wf = { spec, rawYaml: yaml.dump({ kind: 'Workflow', metadata: { name: 'test' }, spec }) };
  host.innerHTML = workflowStudioHtml(wf, 'test');
  bindWorkflowStudio(host, {}, wf, 'test', null, choices);
  // The settings dialog takes only the data-wf-studio subtree.
  const dialog = host.querySelector('[data-wf-studio]');
  const get = selector => dialog.querySelector(selector);
  const field = key => get('[data-nm="' + key + '"]');
  const select = unit => {
    field('unit').value = unit;
    field('unit').dispatchEvent(new window.Event('change'));
  };
  const doc = () => yaml.load(get('[data-wf-yaml]').value);
  return { get, field, select, doc };
}

test('legacy choices and all six components agree with the bundled Scheme', () => {
  assert.deepEqual(NODE_UNITS, units);
  const { get, field, select } = studio(sample, null);
  get('[data-node-edit]').click();
  assert.deepEqual([...field('unit').options].map(o => o.value), units);
  const keys = { connectops: 'connector', nodeExecute: 'nodeExecute', agent: 'agentRef',
    service: 'service', workflow: 'workflow', gate: 'op' };
  for (const unit of units) {
    select(unit);
    assert.ok(field(keys[unit]), unit);
    if (unit === 'gate') assert.equal(field('op').value, 'approval-check');
  }
});

test('server order, unsupported unit and explicitly empty choices', () => {
  const { get, field, select } = studio(sample, ['workflow', 'future', 'gate']);
  get('[data-node-edit]').click();
  assert.equal(field('unit').value, 'nodeExecute');
  assert.equal(get('[data-nm-save]').disabled, true);
  assert.deepEqual([...field('unit').options].filter(o => !o.disabled).map(o => o.value), ['workflow', 'gate']);
  assert.equal(field('op'), null);
  select('workflow');
  assert.equal(get('[data-nm-save]').disabled, false);
  assert.equal(studio(sample, []).get('[data-node-add]').disabled, true);
});

test('switch and cancel without modifying the node, then save a single nested workflow', () => {
  const { get, field, select, doc } = studio();
  get('[data-node-edit]').click();
  select('workflow');
  field('workflow').value = 'child';
  get('[data-nm-cancel]').click();
  get('[data-node-add]').click();
  get('[data-nm-cancel]').click();
  assert.deepEqual(doc().spec.phases, [sample]);
  get('[data-node-edit]').click();
  select('workflow');
  field('workflow').value = 'child';
  field('entryNode').value = 'start';
  field('requireChildSuccess').checked = true;
  select('gate');
  select('workflow');
  get('[data-nm-save]').click();
  assert.deepEqual(doc().spec.phases, [{ name: 'check', title: 'check', phase: 'Verify',
    unit: 'workflow', workflow: 'child', entryNode: 'start', requireChildSuccess: true }]);
  assert.equal(doc().spec.custom.flag, false);
});

test('nodeExecute params, fanout and quotes survive editor and YAML round trips', () => {
  for (const node of [sample, { name: 'all', phase: 'Child', title: 'a, b: "quoted"', unit: 'workflow',
    fanout: { from: 'plan', key: 'items', entry: 'sub:plan-item', workflow: 'check' } }]) {
    const { get, doc } = studio(node);
    get('[data-node-edit]').click();
    get('[data-nm-save]').click();
    assert.deepEqual(doc().spec.phases, [node]);
    const cfg = defaultLoopSpec('test', { phases: [node] });
    assert.deepEqual(yaml.load(buildWorkflowYaml(cfg)).spec.phases, [node]);
  }
});

test('a hand edit to YAML after opening the form cannot be silently overwritten', () => {
  const { get, doc } = studio();
  get('[data-node-edit]').click();
  get('[data-wf-yaml]').value = get('[data-wf-yaml]').value.replace('op: run', 'op: inspect');
  get('[data-nm-save]').click();
  assert.ok(get('[role=alert]').textContent);
  assert.equal(doc().spec.phases[0].op, 'inspect');
});

test('scalar phases keep their names and only become nodes on explicit save', () => {
  const { get, field, doc } = studio('Ready', ['gate']);
  get('[data-node-edit]').click();
  assert.equal(field('name').value, 'Ready');
  assert.equal(field('phase').value, 'Ready');
  assert.equal(field('unit').value, 'gate');
  get('[data-nm-cancel]').click();
  assert.deepEqual(doc().spec.phases, ['Ready']);
  get('[data-node-edit]').click();
  get('[data-nm-save]').click();
  assert.deepEqual(doc().spec.phases, [{ name: 'Ready', phase: 'Ready', unit: 'gate', title: '', op: 'approval-check' }]);
});

test('incomplete declarations show a unit-specific error and leave YAML untouched', () => {
  for (const [unit, pattern] of [['connectops', /connector/], ['nodeExecute', /nodeExecute/],
    ['service', /service/], ['workflow', /fanout/], ['agent', /WorkScheme/]]) {
    const { get, field, doc } = studio(sample, [unit]);
    get('[data-node-add]').click();
    if (unit === 'agent') field('agentWorkRef').value = 'broken';
    get('[data-nm-save]').click();
    assert.match(get('[role=alert]').textContent, pattern);
    assert.deepEqual(doc().spec.phases, [sample]);
  }
});

test('a title edit does not persist display defaults and a no-op retains YAML comments', () => {
  for (const node of [{ name: 'job', unit: 'service', service: 'worker' },
    { name: 'job', unit: 'connectops', connector: 'source', op: 'read' },
    { name: 'job', unit: 'agent', imports: ['context,with,commas'], agentRef: 'Agent/a', agentWorkRef: 'WorkScheme/w' }]) {
    const { get, field, doc } = studio(node);
    const box = get('[data-wf-yaml]');
    box.value += '# local comment\n';
    const source = box.value;
    get('[data-node-edit]').click();
    get('[data-nm-save]').click();
    assert.equal(box.value, source);
    get('[data-node-edit]').click();
    field('title').value = 'Updated';
    get('[data-nm-save]').click();
    assert.deepEqual(doc().spec.phases, [{ ...node, title: 'Updated' }]);
  }
});

test('generated agent nodes enable questions and explicit opt-outs survive editing', () => {
  const agents = defaultLoopSpec().phases.filter(n => n.unit === 'agent');
  assert.ok(agents.length && agents.every(n => n.params?.agentQuestions === true));
  const fresh = studio();
  fresh.get('[data-node-edit]').click();
  fresh.select('agent');
  fresh.get('[data-nm-save]').click();
  assert.equal(fresh.doc().spec.phases[0].params?.agentQuestions, true);
  const existing = studio({ ...agents[0], params: { agentQuestions: false } });
  existing.get('[data-node-edit]').click();
  existing.get('[data-nm-save]').click();
  assert.equal(existing.doc().spec.phases[0].params.agentQuestions, false);
});
