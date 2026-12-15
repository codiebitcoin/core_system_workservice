import { esc } from '../core/format.js';
import { getLocale, t } from '../core/i18n.js';
import { screenHead } from '../render/chips.js';

const tx = (label) => esc(t(label));
const systemText = (system, scope) => system === '*' ? t('所有系统')
  : system || (scope === 'global' || scope === 'builtin' ? t('全局') : '—');
const machine = (text) => '<span class="user-access-mono">' + esc(text || '—') + '</span>';
const cell = (label, html) => '<td data-label="' + tx(label) + '">' + html + '</td>';
const link = (href, label) => '<a class="user-access-link" href="' + href + '">' + tx(label) + '</a>';
const statusLabels = {
  recorded: '已记忆', legacy: '旧记录 · 不参与放行', expired: '已过期',
  stale: '流程已改版', unverified: '待核实',
};

function dateText(value) {
  const date = new Date(value);
  if (!value || !Number.isFinite(date.getTime())) return '—';
  return new Intl.DateTimeFormat(getLocale() === 'en' ? 'en' : 'zh-CN', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
  }).format(date);
}

function actionText(action) {
  if (action === 'approve-resume') return t('批准恢复');
  if (action === 'approve') return t('批准继续');
  if (action === 'workflow.trigger') return t('工作流触发');
  if (action?.startsWith('workflow.trigger:')) return t('触发') + ' · ' + action.slice('workflow.trigger:'.length);
  return action || '—';
}

function table(labels, rows, emptyText) {
  if (!rows.length) return '<div class="user-access-empty" role="status">' + tx(emptyText) + '</div>';
  return '<table class="user-access-table"><thead><tr>' +
    labels.map((label) => '<th scope="col">' + tx(label) + '</th>').join('') +
    '</tr></thead><tbody>' + rows.join('') + '</tbody></table>';
}

function permissionsTable(permissions) {
  const labels = ['System', 'Scope', '动作', '授权角色'];
  const rows = permissions.map((row) => '<tr>' +
    cell(labels[0], esc(systemText(row.system, row.scope))) +
    cell(labels[1], machine(row.scope)) +
    cell(labels[2], esc((row.actions || []).map((action) => action === '*' ? t('全部动作') : action).join(' · ') || '—')) +
    cell(labels[3], machine(row.role)) + '</tr>');
  return table(labels, rows, '当前账号暂无角色授权');
}

function grantsTable(grants, emptyText) {
  const labels = ['工作流 / 动作', 'System', 'Scope', '状态 / 有效期', '授权人 / 时间'];
  const rows = grants.map((row) => {
    const active = row.status === 'recorded' ? ' is-recorded' : '';
    const expiry = row.expiresAt ? dateText(row.expiresAt) : t('无到期时间');
    return '<tr>' + cell(labels[0], '<strong>' + esc(row.workflow || '—') + '</strong>' +
      '<small>' + esc(actionText(row.action)) + '</small>') +
      cell(labels[1], esc(systemText(row.system, row.scope))) +
      cell(labels[2], machine(row.scope)) +
      cell(labels[3], '<span class="user-access-status' + active + '">' +
        tx(statusLabels[row.status] || '待核实') + '</span>' + (row.status === 'legacy' ? '' : '<small>' + esc(expiry) + '</small>')) +
      cell(labels[4], esc(row.grantedBy || '—') + '<small>' + esc(dateText(row.grantedAt)) + '</small>') + '</tr>';
  });
  return table(labels, rows, emptyText);
}

function paintAuthorizations(panel, data) {
  const { grants, permissions } = data;
  panel.querySelector('[data-user-role-permissions]').innerHTML = permissionsTable(permissions);
  const summary = panel.querySelector('[data-user-account]');
  if (data.subject) summary.textContent = data.subject;
  const scope = panel.querySelector('[data-user-grant-scope]');
  scope.textContent = t(data.allGrants ? '全部工作流' : '当前账号批准的记录');
  const ledger = panel.querySelector('[data-user-grants]');
  if (!data.grantsAvailable || !grants.length) {
    ledger.innerHTML = grantsTable([], data.grantsAvailable ? '暂无工作流授权记忆' : '授权记忆存储未启用');
    return;
  }
  const systems = [...new Set(grants.map((row) => systemText(row.system, row.scope)))].sort();
  ledger.innerHTML = '<div class="user-access-filters"><label>' + tx('筛选工作流授权') +
    '<input class="inp" type="search" data-user-grant-search placeholder="' + tx('工作流、Scope、动作或授权人') + '"></label>' +
    '<label>System<select class="inp" data-user-grant-system><option value="">' + tx('全部') + '</option>' +
    systems.map((system) => '<option value="' + esc(system) + '">' + esc(system) + '</option>').join('') +
    '</select></label></div><div data-user-grant-results></div>';
  const search = ledger.querySelector('[data-user-grant-search]');
  const system = ledger.querySelector('[data-user-grant-system]');
  const results = ledger.querySelector('[data-user-grant-results]');
  function filter() {
    const query = search.value.trim().toLowerCase();
    const matching = grants.filter((row) =>
      (!system.value || systemText(row.system, row.scope) === system.value) &&
      (!query || [row.workflow, row.scope, row.action, actionText(row.action), row.grantedBy]
        .some((value) => String(value || '').toLowerCase().includes(query))));
    results.innerHTML = grantsTable(matching, '没有符合条件的授权记录');
  }
  search.addEventListener('input', filter);
  system.addEventListener('change', filter);
  filter();
}

export async function renderUserHome(el, ctx, renderConfig) {
  el.innerHTML = '<div class="view-inner user-access">' +
    screenHead(t('用户系统'), t('查看账号权限和工作流授权，管理用户目录与登录方式。'),
      link('#/designdoc/core_design/concepts%2FScopeDevelopment.md', 'Scope 开发指南')) +
    '<p class="small" role="status" data-user-status></p><div class="user-access-layout">' +
    '<div class="user-access-main">' +
    '<section class="user-access-panel" aria-labelledby="user-access-role-title">' +
    '<header><h2 id="user-access-role-title">' + tx('已授权的系统与 Scope') + '</h2>' +
    '<p>' + tx('当前账号直接或通过用户组获得的角色权限。') + '</p></header>' +
    '<div data-user-role-permissions class="user-access-data"><p class="user-access-empty">' + tx('正在加载权限') + '</p></div></section>' +
    '<section class="user-access-panel" aria-labelledby="user-access-grant-title">' +
    '<header><h2 id="user-access-grant-title">' + tx('工作流授权表') + '</h2>' +
    '<p>' + tx('查看每条授权记忆对应的工作流、动作、范围和有效期。') +
    ' <span class="user-access-view-scope" data-user-grant-scope></span></p></header>' +
    '<div data-user-grants class="user-access-data"><p class="user-access-empty">' + tx('正在加载授权记忆') + '</p></div></section>' +
    '</div><aside class="user-access-side">' +
    '<section class="user-access-panel" aria-labelledby="user-access-account-title"><header>' +
    '<h2 id="user-access-account-title">' + tx('当前账号') + '</h2></header>' +
    '<dl class="user-access-account"><div><dt>' + tx('账号') + '</dt><dd data-user-account>—</dd></div>' +
    '<div><dt>' + tx('登录方式') + '</dt><dd data-user-method>—</dd></div></dl>' +
    link('#/user/credentials', '管理个人凭据') + '</section>' +
    '<section class="user-access-panel" aria-labelledby="user-access-directory-title"><header>' +
    '<h2 id="user-access-directory-title">' + tx('用户目录') + '</h2></header>' +
    '<div class="user-access-nav">' + link('#/user/directory', '用户与组') +
    link('#/user/feishu', '飞书通讯录') + '</div></section>' +
    '<div data-user-connection></div></aside></div></div>';
  const panel = el.querySelector('.user-access');
  await Promise.all([
    ctx.api.request('v1/authorizations', { signal: ctx.signal }).then((reply) => {
      if (!panel.isConnected) return;
      if (reply.ok) paintAuthorizations(panel, reply.data);
      else {
        for (const attr of ['data-user-role-permissions', 'data-user-grants']) {
          panel.querySelector('[' + attr + ']').innerHTML = '<p class="user-access-empty" role="status">' +
            tx('无法读取授权，请刷新后重试') + '</p>';
        }
      }
    }),
    ctx.api.request('v1/user-system', { signal: ctx.signal }).then(async (reply) => {
      if (!panel.isConnected) return;
      if (!reply.ok) {
        panel.querySelector('[data-user-method]').textContent = t('读取失败');
        return;
      }
      const data = reply.data;
      const type = data.portal?.type;
      panel.querySelector('[data-user-method]').textContent = ({ ldap: 'LDAP', sso: 'SSO', builtin: t('内置') })[type] || type || '—';
      if (!data.canConfigure) return;
      const connection = panel.querySelector('[data-user-connection]');
      connection.innerHTML = '<details class="user-access-panel user-access-connection"><summary>' +
        tx('接入设置') + '</summary><div data-user-setup-body></div></details>';
      await renderConfig(connection.querySelector('[data-user-setup-body]'), ctx, data, true);
    }),
  ]);
}
