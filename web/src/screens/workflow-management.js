import { wireWorkflowBindings, workflowBindingsHtml } from './workflow-bindings.js';
import { esc, trunc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { listRoute } from '../core/paged-list.js';
import { chip, emptyBox, objRoute } from '../render/chips.js';
import { dumpYaml, loadYaml, rawDisclosure, splitFrontmatter, yamlToCards } from '../render/md.js';
import { bindDesignPreview, designPreviewHtml } from './design-preview.js';
import { confirmModal, toast } from './modal.js';
import { wfApplyPayloadOf, wfDeleteGuardOf } from './workflow-manage.js';
import { workspaceHeading } from './workspace-heading.js';

const route = 'workflow-design';
const detailRoute = ({ scope, name }) => route + '/' + [scope, name].map(encodeURIComponent).join('/');
const runRoute = (row) => 'wf/' + encodeURIComponent(row.name);
function link(to, label, primary = false) {
  return '<a class="btn ' + (primary ? 'btn-secondary' : 'btn-chip') + ' sm" href="#/' + esc(to) + '">' + esc(tr(label)) + '</a>';
}

export function workflowManagementRows(data) {
  return (data?.workflows || []).flatMap((workflow) => {
    const { name, title, specSource, objects, primaryScope, spec, undeletable } = workflow;
    if (!name) return [];
    if (!objects?.length) return specSource === 'builtin'
      ? [{ name, title, scope: primaryScope || 'global', enabled: spec?.enabled !== false, phases: workflow.phases, spec, stored: false, undeletable }]
      : [];
    return objects.map((object) => {
      const primary = object.scope === primaryScope;
      return { ...object, name, title: object.title || (primary ? title : name), enabled: object.enabled !== false,
        spec: primary ? spec : null, stored: true, undeletable };
    });
  });
}

function description(row, doc) {
  const declared = row.spec?.description || row.spec?.summary || row.spec?.purpose;
  if (typeof declared === 'string' && declared.trim()) return declared;
  const { fm, body } = splitFrontmatter(doc?.content);
  const meta = loadYaml(fm) || {};
  const intro = meta.description || meta.summary || meta.digest || body.split(/\n\s*\n/).find((block) =>
    /^[\p{L}\p{N}]/u.test(block.trim()));
  if (typeof intro === 'string' && intro.trim()) return trunc(intro.replace(/\[([^\]]+)\]\([^)]+\)/g, '$1').replace(/[`*_]/g, '').replace(/\s+/g, ' ').trim(), 165);
  return row.phases?.length ? tr('阶段') + ' · ' + row.phases.slice(0, 4).map((phase) => phase?.title || phase?.name || phase).join(' → ') : '';
}

function stateChip(row) {
  return chip(row.enabled ? tr('已启用') : tr('已停用'), row.enabled ? 'ok' : 'mute', true);
}

function actions(row, from, index) {
  if (!row.stored) return '';
  const canDelete = wfDeleteGuardOf(row).deletable;
  return link(listRoute(objRoute('Workflow', row.scope, row.name) + '/edit', { from }), '编辑') +
    '<button type="button" class="btn btn-chip sm" data-wfm-action="toggle" data-wfm-index="' + index + '">' +
    esc(tr(row.enabled ? '停用' : '启用')) + '</button>' +
    (canDelete ? '<button type="button" class="btn btn-ghost sm workspace-delete" data-wfm-action="delete" data-wfm-index="' +
      index + '">' + esc(tr('删除')) + '</button>' : '');
}

function rowHtml(row, index) {
  return '<li class="workspace-list-row" data-wfm-row><div class="workspace-list-copy"><div class="workspace-row-line">' +
    '<a class="workspace-row-title" href="#/' + esc(detailRoute(row)) + '">' + esc(row.title || row.name) + '</a>' +
    stateChip(row) + '</div><p data-wfm-summary>' + esc(description(row, row.doc)) + '</p><div class="small faint">' +
    esc(row.scope === 'global' ? tr('全局') : row.scope) + (row.stored ? '' : ' · ' + esc(tr('内置'))) + '</div></div>' +
    '<div class="workspace-row-actions">' + actions(row, route, index) + '</div></li>';
}

async function confirmDelete(row) {
  const pending = confirmModal({
    title: tr('删除 Workflow'), confirmText: tr('删除'), danger: true, initialFocus: '[data-wfm-delete-name]',
    body: '<p>' + esc(tr('将永久删除此 Workflow。请输入对象名确认。')) + '</p><label class="settings-field"><code>' +
      esc(row.scope + '/' + row.name) + '</code><input class="inp" data-wfm-delete-name autocomplete="off"></label>',
  });
  const input = document.querySelector('[data-wfm-delete-name]');
  const ok = input?.closest('[data-cc-modal]')?.querySelector('[data-cc-modal-ok]');
  if (ok) {
    ok.disabled = true;
    input.addEventListener('input', () => { ok.disabled = input.value !== row.name; });
  }
  return await pending && input?.value === row.name;
}

async function mutate(ctx, row, action) {
  const deleting = action === 'delete';
  const target = !row.enabled;
  const label = tr(target ? '启用' : '停用');
  const approved = deleting ? await confirmDelete(row) : await confirmModal({
    title: label + ' Workflow', confirmText: label,
    body: '<p><b>' + esc(row.title || row.name) + '</b></p><p>' +
      esc(tr(target ? '启用后可接收新触发。' : '停用后暂停接收新触发，在途运行继续。')) + '</p>',
  });
  if (!approved || ctx.signal?.aborted) return false;
  const object = await ctx.api.object('Workflow', row.scope, row.name);
  if (!object?.ok) throw new Error(object?.error || tr('暂时无法读取对象版本'));
  if (row.resourceVersion > 0 && Number(object.data.resourceVersion) !== Number(row.resourceVersion)) {
    throw new Error(tr('对象版本已变化，请刷新后再试'));
  }
  const options = { fieldManager: 'console:workflow-management', reasonRef: 'workflow-management:' + action };
  let result;
  if (deleting) {
    result = await ctx.api.deleteObject('Workflow', row.scope, row.name, object.data.resourceVersion, options);
  } else {
    const declaration = loadYaml(object.data.content);
    if (!declaration?.spec) throw new Error(tr('Scheme 无法读取'));
    declaration.spec.enabled = target;
    result = await ctx.api.apply({ ...wfApplyPayloadOf({ ...row, resourceVersion: object.data.resourceVersion }, row.name, dumpYaml(declaration)), ...options });
  }
  if (!result?.ok) throw new Error(result?.error || tr('操作失败'));
  toast(deleting ? tr('Workflow 已删除') : tr(target ? 'Workflow 已启用' : 'Workflow 已停用'), 'accent');
  return { deleted: deleting, enabled: target, resourceVersion: result.data?.rv };
}

function bindActions(host, ctx, rows, updated) {
  let busy = false;
  host.querySelectorAll('[data-wfm-action]').forEach((button) => button.addEventListener('click', async () => {
    if (busy) return;
    const row = rows[Number(button.dataset.wfmIndex)];
    busy = true;
    button.disabled = true;
    try {
      const change = await mutate(ctx, row, button.dataset.wfmAction);
      if (change && host.isConnected && !ctx.signal?.aborted) updated(row, change);
    } catch (error) {
      toast(esc(error.message || tr('操作失败')), 'error');
    } finally {
      busy = false;
      if (button.isConnected) button.disabled = false;
    }
  }));
}

function retry(host, title, again) {
  host.innerHTML = emptyBox(tr(title), '', '<button type="button" class="btn btn-chip sm" data-wfm-retry>' + esc(tr('重试')) + '</button>');
  host.querySelector('[data-wfm-retry]').addEventListener('click', again);
}

async function renderList(host, ctx) {
  const response = await ctx.api.workflows().catch(() => null);
  if (!host.isConnected || ctx.signal?.aborted) return;
  const rows = workflowManagementRows(response?.data);
  if (!response?.ok || (response.data?.refreshing && !rows.length)) {
    retry(host, 'Workflow 列表暂不可读', () => renderList(host, ctx));
    return;
  }
  const draw = () => {
    host.innerHTML = '<section class="workspace-surface"><div class="workspace-section-heading"><h2>Workflow</h2>' +
      '<span class="small faint">' + rows.length + '</span></div>' +
      (rows.length ? '<ul class="workspace-list">' + rows.map(rowHtml).join('') + '</ul>' : emptyBox(tr('暂无 Workflow'))) + '</section>';
    bindActions(host, ctx, rows, (row, change) => {
      if (change.deleted) rows.splice(rows.indexOf(row), 1);
      else Object.assign(row, change);
      draw();
    });
  };
  draw();
  const pending = rows.filter((row) => !row.spec?.description && !row.spec?.summary && !row.spec?.purpose);
  for (let offset = 0; offset < pending.length; offset += 6) {
    if (!host.isConnected || ctx.signal?.aborted) break;
    await Promise.allSettled(pending.slice(offset, offset + 6).map(async (row) => {
      const facet = await ctx.api.schemeDesignFacet('Workflow', row.name, row.scope);
      if (!host.isConnected || ctx.signal?.aborted) return;
      row.doc = facet?.data?.object?.designDoc;
      const summary = host.querySelectorAll('[data-wfm-summary]')[rows.indexOf(row)];
      if (summary) summary.textContent = description(row, row.doc);
    }));
  }
}

async function renderDetail(el, host, ctx, scope, name) {
  const [object, facet, workflows] = (await Promise.allSettled([
    ctx.api.object('Workflow', scope, name), ctx.api.schemeDesignFacet('Workflow', name, scope), ctx.api.workflows(),
  ])).map((result) => result.value);
  if (!host.isConnected || ctx.signal?.aborted) return;
  const registered = workflowManagementRows(workflows?.data).find((row) => row.name === name && row.scope === scope);
  if (!object?.ok && !(object?.status === 404 && registered && !registered.stored)) {
    retry(host, 'Workflow 暂不可读', () => renderDetail(el, host, ctx, scope, name));
    return;
  }
  const raw = object?.data?.content || (registered?.spec ? dumpYaml({ spec: registered.spec }) : '');
  const declaration = loadYaml(raw);
  const row = { ...registered, scope, name, title: declaration?.spec?.title || declaration?.metadata?.title || registered?.title || name,
    resourceVersion: object?.data?.resourceVersion, stored: !!object?.ok, enabled: declaration?.spec?.enabled ?? registered?.enabled ?? true };
  const doc = facet?.data?.object?.designDoc || facet?.data?.design?.designDoc;
  const docRoute = doc?.repo && doc?.path ? 'designdoc/' + [doc.repo, doc.path].map(encodeURIComponent).join('/') : '';
  const pageHeading = el.querySelector('[data-wfm-heading]');
  const draw = () => {
    pageHeading.innerHTML = workspaceHeading(row.title, link(route, '返回管理') + link(runRoute(row), '查看运行', true),
      [scope === 'global' ? tr('全局') : scope, row.title !== name ? name : ''].filter(Boolean).join(' · '));
    host.innerHTML = workflowBindingsHtml(declaration?.spec,row.stored && object.data.editable!==false) + '<section class="workspace-surface" data-wfm-document><div class="workspace-section-heading"><h2>' +
      esc(tr('设计文档')) + '</h2><div class="workspace-row-actions">' +
      (docRoute ? link(docRoute, '打开文档') + (!doc.readOnly ? link(docRoute + '/edit', '编辑文档') : '') : '') +
      '</div></div><div class="workspace-document">' + designPreviewHtml(doc) + '</div></section>' +
      '<section class="workspace-surface" data-wfm-scheme><div class="workspace-section-heading"><div class="workspace-row-line"><h2>Scheme</h2>' +
      stateChip(row) + '</div><div class="workspace-row-actions">' + actions(row, detailRoute(row), 0) +
      '</div></div><div class="workspace-document">' + (raw
        ? yamlToCards(raw, { dropKeys: ['apiVersion', 'kind', 'metadata', 'status'] }) + rawDisclosure(tr('查看原文'), raw)
        : '<p class="small faint">' + esc(tr('内置声明随 cored 发布')) + '</p>') + '</div></section>';
    wireWorkflowBindings(host,ctx,declaration,raw,row.resourceVersion,()=>renderDetail(el,host,ctx,scope,name));
    bindDesignPreview(host);
    bindActions(host, ctx, [row], (_, change) => {
      if (change.deleted) ctx.go(route);
      else void renderDetail(el, host, ctx, scope, name);
    });
  };
  draw();
}

export function render(el, ctx) {
  const { scope, name } = ctx.params || {};
  el.innerHTML = '<div class="view-inner workspace-page"><div data-wfm-heading>' +
    workspaceHeading(tr('Workflow 管理'), link(scope && name ? route : 'workflows', scope && name ? '返回管理' : '查看运行')) +
    '</div><div class="workspace-stack" data-wfm-body><p class="small faint" role="status">' + esc(tr('读取中…')) + '</p></div></div>';
  const host = el.querySelector('[data-wfm-body]');
  if (scope && name) return renderDetail(el, host, ctx, scope, name);
  return renderList(host, ctx);
}
