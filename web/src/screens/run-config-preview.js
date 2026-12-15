import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { involvedRoute, chipGo } from '../render/chips.js';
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

export function runConfigEditorLink(target, label = tr('在对象编辑器打开'), primary = false) {
  if (!target.kind || !target.name) return '';
  const route = 'obj/' + [target.kind, target.scope || 'global', target.name].map(encodeURIComponent).join('/');
  return '<a class="btn ' + (primary ? 'btn-primary' : 'btn-secondary') +
    ' sm" data-run-config-editor href="#/' + esc(route) + '">' + esc(label) + '</a>';
}

function yamlBlock(title, value, { open = false, editor = '' } = {}) {
  return '<details class="run-config-source" name="run-config-source"' + (open ? ' open' : '') + '>' +
    '<summary><span>' + esc(tr(title)) + '</span><span class="run-config-lines">' +
    esc(tr('共 ') + value.trimEnd().split('\n').length + tr(' 行')) + '</span></summary>' +
    (editor ? '<div class="run-config-source-actions">' + editor + '</div>' : '') +
    '<pre class="mono" tabindex="0" aria-label="' + esc(tr(title)) + '"><code>' + esc(value) + '</code></pre></details>';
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

async function copyCode(source) {
  try {
    await navigator.clipboard.writeText(source.textContent);
    return true;
  } catch {
    const selection = window.getSelection();
    if (!selection) return false;
    const savedRanges = Array.from({ length: selection.rangeCount }, (_, i) => selection.getRangeAt(i));
    const range = document.createRange();
    range.selectNodeContents(source);
    selection.removeAllRanges();
    selection.addRange(range);
    try {
      return document.execCommand('copy');
    } catch {
      return false;
    } finally {
      selection.removeAllRanges();
      for (const saved of savedRanges) selection.addRange(saved);
    }
  }
}

export async function openRunConfigPreview(ctx, trigger, run) {
  const target = JSON.parse(trigger.dataset.runConfig);
  const { kind, scope, name, tab, node, agentRef } = target;
  const designOnly = tab === 'design';
  const connector = kind === 'ConnectorOps';
  const host = document.createElement('div');
  host.className = 'run-config-preview';
  host.innerHTML = '<div class="run-config-heading"><code>' + esc(kind + ' / ' + scope) + '</code>' +
    runConfigEditorLink(target, undefined, true) + '</div><div data-run-config-content role="status">' +
    esc(tr('读取中…')) + '</div>';
  const title = designOnly ? tr('设计文档') : tr('Scheme');
  const closed = htmlModal({ title: title + ' · ' + name, node: host, wide: true });
  if (!host.isConnected) return closed;
  host.addEventListener('click', (event) => {
    if (event.target.closest('[data-go], [data-run-config-editor]') &&
        !event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey) {
      host.closest('[data-cc-modal]')?.querySelector('[data-cc-modal-x]')?.click();
    }
  });
  const api = ctx.api;
  const results = await Promise.allSettled([
    !designOnly && api.object(kind, scope, name),
    api.schemeDesignFacet(kind, name, scope),
    !designOnly && connector && api.object('ConnectorScheme', 'global', name),
    !designOnly && connector && readProvider(api, agentRef),
    !designOnly && target.monitor && api.innerDevOpsOverview(),
  ]);
  if (!host.isConnected) return closed;
  const [object, facet, contract, provider, monitor] = results.map((row) => row.value);
  const doc = facet?.data?.object?.designDoc;
  const fallback = facet?.data?.design?.designDoc;
  const design = doc || fallback;
  const designHTML = design?.content
    ? '<div class="run-config-document"><div class="run-config-path">' +
      esc([design.source === 'builtin' ? tr('随 cored 发布') : '',
        [design.repo, design.path].filter(Boolean).join('/')].filter(Boolean).join(' · ')) +
      '</div>' + renderMarkdown(design.content, undefined, { codeBlocks: true }) + '</div>'
    : '<p class="small faint">' + esc(tr('设计文档暂不可读')) + '</p>';
  const body = object?.data?.content;
  const archivedModels = (run.llmSnapshots || []).filter((entry) => entry.node === node && (entry.model || entry.provider));
  const model = archivedModels.at(-1);
  const current = provider?.name
    ? chipGo(provider.name, involvedRoute('Provider/global/' + provider.name), 'mute') +
      (provider.model ? ' <code>' + esc(provider.model) + '</code>' : ' · ' + esc(tr('使用 Codex CLI 默认模型'))) : '';
  const modelHTML = model || current ? '<h3>' + esc(tr('LLM 配置')) + '</h3>' +
    (model ? '<p>' + esc(tr('本次运行')) + ' · ' + esc(llmModelSummary(model)) + '</p>' : '') +
    (current ? '<p>' + esc(tr('当前 Provider 默认值')) + ' · ' + current + '</p>' : '') : '';
  const monitoring = monitor?.data?.monitorScheme;
  const scheme = { kind: 'Scheme', scope: 'builtin', name: 'default' };
  const contractTarget = { kind: 'ConnectorScheme', scope: 'global', name };
  const schemeHTML = (modelHTML ? '<section class="run-config-model">' + modelHTML + '</section>' : '') +
    '<div class="run-config-sources">' +
    (monitoring ? yamlBlock('当前日志监听 Scheme', dumpYaml(monitoring),
      { open: true, editor: runConfigEditorLink(scheme, tr('编辑监听 Scheme')) }) : '') +
    (body ? yamlBlock('当前对象声明', body, { open: !monitoring }) : '<p class="small faint">' + esc(tr('对象声明暂不可读')) + '</p>') +
    (contract?.data?.content ? yamlBlock('ConnectorScheme', contract.data.content,
      { editor: runConfigEditorLink(contractTarget, tr('编辑 ConnectorScheme')) }) : '') +
    (facet?.data?.design?.template ? yamlBlock('Scheme 字段模板', dumpYaml(facet.data.design.template)) : '') +
    '</div>';
  const content = host.querySelector('[data-run-config-content]');
  content.removeAttribute('role');
  content.innerHTML = designOnly ? designHTML : tab === 'scheme' ? schemeHTML
    : schemeHTML + '<details class="run-config-design"><summary>' + esc(tr('设计文档')) + '</summary>' + designHTML + '</details>';
  content.querySelectorAll('.run-config-document .md-code-block').forEach((block) => {
    const wrap = block.querySelector('.md-code-wrap');
    const copy = block.querySelector('.md-code-copy');
    const source = block.querySelector('pre code');
    if (!wrap || !copy || !source) return;
    wrap.setAttribute('aria-pressed', String(block.classList.contains('wrap')));
    wrap.addEventListener('click', () => wrap.setAttribute('aria-pressed', String(block.classList.toggle('wrap'))));
    let reset;
    copy.addEventListener('click', async () => {
      copy.textContent = await copyCode(source) ? tr('复制成功') : tr('复制失败');
      clearTimeout(reset);
      reset = setTimeout(() => { copy.textContent = tr('复制'); }, 1250);
    });
  });
  await closed;
  if (trigger.isConnected) trigger.focus();
}
