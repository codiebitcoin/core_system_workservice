import { esc } from '../core/format.js';
import { kv } from '../render/chips.js';
import { bindDesignLinks } from '../render/design-links.js';
import { documentRefRenderer } from '../render/document-refs.js';
import { splitFrontmatter } from '../render/md.js';
import { bindDesignPreview, designPreviewHtml } from './design-preview.js';
import { htmlModal } from './modal.js';

function section(title, rows) {
  const items = rows.filter(([, value]) => value != null && value !== '' && value.length !== 0);
  if (!items.length) return '';
  const display = v => esc(typeof v === 'object' ? JSON.stringify(v) : v);
  return `<h3>${esc(title)}</h3>` + kv(items.map(([key, v]) =>
    [key, Array.isArray(v) ? v.map(display).join('、') : display(v)]));
}

function registration(data, kind) {
  const k = data.kinds?.find(k => k.name === kind);
  const d = data.docTypes?.find(d => d.name === kind);
  if (!k) return '';
  const fields = k.widgets?.length ? k.widgets.map(f =>
    [f.name, [f.label === f.name ? '' : f.label, f.rawDecl || f.type, f.required ? '必填' : '可选'].filter(Boolean).join(' · ')]) :
    Object.entries({ ...k.spec, ...k.fields });
  return section('注册信息', [['存储', k.storage], ['呈现方式', k.presentation], ['规则', k.rules]]) +
    (d ? section('文档要求', [['适用范围', d.appliesTo], ['必选性', d.mandatory], ['章节', d.sections],
      ['编写者', d.writers], ['准入条件', d.admission]]) : '') +
    section('字段说明', fields) + section('状态', Object.entries(k.status || {})) +
    section('关联声明', Object.entries(k.relations || {}));
}

function description(data, node, tab) {
  const { row, kind } = node;
  const links = (label, edges) => section(label, edges.map(e => [e.label, e.id]));
  const references = links('被引用', node.incoming) + links('依赖与下属对象', node.outgoing);
  if (tab === 'registry') return registration(data, node.title) + references;
  if (tab === 'events') {
    return (kind === '事件' ? section('事件定义', [['来源', row.source], ['默认级别', row.defaultLevel],
      ['事件层级', row.tier], ['可见性', row.visibility], ['去重', row.dedup], ['路由', row.route],
      ['唤醒', row.wake ? '启用' : '']]) : '') +
      links('触发事件', node.incoming) + links('处理入口', node.outgoing);
  }
  if (kind === '未解析') return '<p>当前依赖图中没有找到目标对象。可根据下方引用核对名称和作用域。</p>' + references;
  return section('当前登记', [['来源', row.source], ['对象', row.id || row.root], ['作用域', row.scope],
    ['版本', row.revision && 'r' + row.revision], ['声明', row.facts]]) + references;
}

async function readDocument(ctx, ref) {
  const { kind, scope, name } = ref;
  const result = await ctx.api.object(kind, scope, name, { signal: ctx.signal });
  if (!result.ok) throw new Error('document');
  const doc = result.data;
  if (!splitFrontmatter(doc?.content).body.trim()) return { empty: true };
  const resolveRef = kind === 'Doc' ? documentRefRenderer({ scope, name, rv: doc.resourceVersion }) : undefined;
  return { doc, resolveRef };
}

// Resolve by the actual owner and machine topic. Translated labels and file names are presentation only.
export async function conceptDocument(ctx, data, node, tab) {
  const { row } = node;
  const topic = (owner, key) => owner && data.nodes?.find(n =>
    n.kind === 'Doc' && n.managed && n.owner === owner && n.topicKey === key);
  if (node.kind === '未解析' || node.kind === '事件') return {};
  if (node.kind === 'System') {
    const overview = topic(row.name, 'Overview') || data.nodes?.find(n => n.id === row.root && n.kind === 'Doc');
    return overview ? readDocument(ctx, overview) : {};
  }
  const registry = tab === 'registry';
  let target = row;
  if (tab === 'events') {
    const match = /^workflows\/([^/]+)$/.exec(node.id);
    if (!match) return {};
    const workflows = data.nodes?.filter(n => n.kind === 'Workflow' && n.name === match[1]) || [];
    target = workflows.find(n => n.scope === 'global') || (workflows.length === 1 ? workflows[0] : null);
    if (!target) return {};
  }
  const kind = registry ? node.title : target.kind;
  const definition = data.kinds?.find(k => k.name === kind);
  const docType = definition?.storage?.startsWith('docType/');
  if (!registry && (kind === 'Doc' || docType || definition?.presentation === 'markdown')) return readDocument(ctx, target);
  const facet = await ctx.api.schemeDesignFacet(kind, registry ? undefined : target.name, target.scope);
  const specific = facet.data?.object?.designDoc;
  if (facet.ok && specific?.content) return { doc: specific };
  const page = !registry && topic(target.owner, kind);
  if (page && !ctx.signal?.aborted) return { ...await readDocument(ctx, page), anchor: target.id };
  if (!facet.ok) throw new Error('design');
  const doc = facet.data?.design?.designDoc;
  return doc?.content ? { doc, general: !registry } : {};
}

export function openConceptDocument(ctx, data, node, tab) {
  const host = document.createElement('div');
  host.className = 'design-doc-reader cg-document';
  const title = node.row.managed ? [node.row.owner, node.title].join(' · ') : node.title;
  const closed = htmlModal({ title, node: host, wide: true });
  if (!host.isConnected) return closed;
  const current = () => host.isConnected && !ctx.signal?.aborted;
  async function read() {
    host.innerHTML = '<p role="status">正在读取文档…</p>';
    let result;
    try {
      result = await conceptDocument(ctx, data, node, tab);
    } catch {
      if (!current()) return;
      host.innerHTML = '<p role="alert">暂时无法读取文档。 <button type="button" class="btn btn-ghost sm">重试</button></p>' +
        description(data, node, tab);
      host.querySelector('button').onclick = read;
      return;
    }
    if (!current()) return;
    const { doc, resolveRef, general, empty, anchor } = result;
    if (!doc) {
      const note = empty ? '本文档暂无正文。' : tab === 'registry' ? '当前没有独立设计正文，以下内容来自已注册的 Scheme。' : '';
      host.innerHTML = (note ? `<p class="faint">${note}</p>` : '') + description(data, node, tab);
      return;
    }
    host.innerHTML = (general ? `<p class="faint">${esc(node.row.kind || 'Workflow')} 通用设计说明</p>` : '') +
      designPreviewHtml(doc, { reader: true, resolveRef }) +
      (tab === 'registry' || general ? `<details><summary>查看当前登记与依赖</summary>${description(data, node, tab)}</details>` : '');
    bindDesignLinks(host, doc.repo, doc.path);
    bindDesignPreview(host);
    if (anchor) {
      const link = [...host.querySelectorAll('h2 a')].find(a => a.textContent === anchor);
      const heading = link?.closest('h2');
      const modal = host.closest('[data-cc-modal]');
      const reveal = () => heading?.scrollIntoView({ block: 'start' });
      if (modal?.classList.contains('show')) reveal();
      else modal?.addEventListener('shown.bs.modal', reveal, { once: true });
    }
  }
  void read();
  return closed;
}
