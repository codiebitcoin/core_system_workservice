import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { docRoute, chipGo } from '../render/chips.js';
import { dumpYaml, loadYaml, renderMarkdown } from '../render/md.js';
import { htmlModal } from './modal.js';
import { llmModelSummary } from './llmpanel.js';

export function runConfigButton(label, anchor) {
  return '<button class="btn btn-chip sm" type="button" data-run-config="' +
    esc(JSON.stringify(anchor)) + '">' + esc(label) + '</button>';
}

function readSpec(result) {
  try { return loadYaml(result?.data?.content || '')?.spec || {}; } catch { return {}; }
}

function yamlBlock(title, value) {
  return '<h3>' + esc(tr(title)) + '</h3><pre class="mono run-raw-text">' + esc(value) + '</pre>';
}

async function readProvider(api, agentRef) {
  const agent = /^Agent\/([^/]+)\/([^/]+)$/.exec(agentRef || '');
  if (!agent) return null;
  const ref = readSpec(await api.object('Agent', agent[1], agent[2])).defaultProvider;
  const provider = /^(?:Provider\/global\/|provider\/)?([^/]+)$/.exec(ref || '');
  if (!provider) return null;
  const config = readSpec(await api.object('Provider', 'global', provider[1])).config;
  return {
    name: provider[1],
    model: config?.defaultModel || '',
  };
}

export async function openRunConfigPreview(ctx, trigger, run) {
  const target = JSON.parse(trigger.dataset.runConfig);
  const { kind, scope, name, tab, node, agentRef } = target;
  const connector = kind === 'ConnectorOps';
  const host = document.createElement('div');
  host.textContent = tr('读取中…');
  const closed = htmlModal({ title: name, node: host, wide: true });
  if (!host.isConnected) return closed;
  const api = ctx.api;
  const results = await Promise.allSettled([
    api.object(kind, scope, name),
    api.schemeDesignFacet(kind, name, scope),
    connector && api.object('ConnectorScheme', 'global', name),
    connector && readProvider(api, agentRef),
    target.monitor && api.innerDevOpsOverview(),
  ]);
  if (!host.isConnected) return closed;
  const [object, facet, contract, provider, monitor] = results.map((row) => row.value);
  const doc = facet?.data?.object?.designDoc;
  const fallback = facet?.data?.design?.designDoc;
  const design = doc || fallback;
  const designHTML = design?.content
    ? '<div class="small faint">' + esc([design.repo, design.path].filter(Boolean).join('/')) + '</div>' +
      renderMarkdown(design.content)
    : '<p class="small faint">' + esc(tr('设计文档暂不可读')) + '</p>';
  const body = object?.data?.content;
  const archivedModels = (run.llmSnapshots || []).filter((entry) => entry.node === node && (entry.model || entry.provider));
  const model = archivedModels.at(-1);
  const current = provider?.name
    ? chipGo(provider.name, docRoute('Provider', 'global', provider.name), 'mute') +
      (provider.model ? ' <code>' + esc(provider.model) + '</code>' : ' · ' + esc(tr('使用 Codex CLI 默认模型'))) : '';
  const modelHTML = model || current ? '<h3>' + esc(tr('LLM 配置')) + '</h3>' +
    (model ? '<p>' + esc(tr('本次运行')) + ' · ' + esc(llmModelSummary(model)) + '</p>' : '') +
    (current ? '<p>' + esc(tr('当前 Provider 默认值')) + ' · ' + current + '</p>' : '') : '';
  const monitoring = monitor?.data?.monitorScheme;
  const schemeHTML = modelHTML +
    (monitoring ? yamlBlock('当前日志监听 Scheme', dumpYaml(monitoring)) : '') +
    (body ? yamlBlock('当前对象声明', body) : '<p class="small faint">' + esc(tr('对象声明暂不可读')) + '</p>') +
    (contract?.data?.content ? yamlBlock('ConnectorScheme', contract.data.content) : '') +
    (facet?.data?.design?.template ? yamlBlock('Scheme 字段模板', dumpYaml(facet.data.design.template)) : '');
  host.innerHTML = tab === 'design' ? designHTML : tab === 'scheme' ? schemeHTML
    : '<h3>' + esc(tr('设计文档')) + '</h3>' + designHTML + schemeHTML;
  host.addEventListener('click', (event) => {
    if (event.target.closest('[data-go]')) host.closest('[data-cc-modal]')?.querySelector('[data-cc-modal-x]')?.click();
  });
  await closed;
  if (trigger.isConnected) trigger.focus();
}
