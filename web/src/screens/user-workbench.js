import { esc } from '../core/format.js';
import { t } from '../core/i18n.js';
import { screenHead } from '../render/chips.js';
import { applyAckBodyHtml, readApplyAckOf } from './objects-create-gate.js';
import { renderUserHome } from './user-authorizations.js';
import { renderCredentials } from './user-credentials.js';
import { renderDirectory } from './user-directory.js';
import { renderFeishu } from './user-feishu.js';
import { button, configPath, fail, feedback, field, formAction, link, panel,
  renderReadError, select, state, tx } from './user-ui.js';

const pages = {
  'user/directory': ['用户管理', '查找账号、查看身份来源并管理组与角色。', 'User'],
  'user/groups': ['组管理', '查看成员并管理组授予的角色。', 'Group'],
  'user/roles': ['角色管理', '追查角色权限及用户的直接与继承授权。', 'Role'],
  'user/sources': ['身份来源', '查看当前登录来源和目录，并选择承载操作的 ConnectOps。'],
  'user/credentials': ['个人凭据', '管理登录密码与内置账号 Token。'],
  'user/feishu': ['飞书通讯录', '在已接入的飞书目录中管理用户、组和成员。'],
};

const portalNames = { ldap: 'LDAP', sso: 'SSO', builtin: '内置', inner: '内部用户系统', other: '其他认证连接器' };
function connectorChoices(connectors, op) {
  return Object.entries(connectors || {}).filter(([, ops]) => ops.includes(op))
    .map(([name]) => [name, name]).sort(([a], [b]) => a.localeCompare(b));
}

function sourceCard(el, ctx, initial) {
  let config = initial;
  function paint() {
    const p = config.portal || {};
    const auth = connectorChoices(config.connectors, 'user-auth');
    const directories = connectorChoices(config.connectors, 'directory-user-get');
    const login = '<dl class="user-facts"><div><dt>' + tx('登录方式') + '</dt><dd>' +
      esc(t(portalNames[p.type] || '尚未设置')) + '</dd></div>' +
      (p.connector ? '<div><dt>ConnectOps</dt><dd>' + esc(p.connector) + '</dd></div>' : '') +
      (config.ldapAdminGroup ? '<div><dt>' + tx('LDAP 管理员组') + '</dt><dd>' + esc(config.ldapAdminGroup) + '</dd></div>' : '') + '</dl>';
    const ldap = p.type === 'ldap' ? '<div class="user-source-capabilities"><h3>' + tx('LDAP 目录能力') + '</h3>' +
      capabilityList(config.ldapOps, { 'user-get': '查询用户', 'group-get': '查询用户组', 'user-search': '同步用户', 'group-search': '同步用户组' }) +
      '</div>' : '';
    const canEdit = config.canConfigure;
    el.innerHTML = '<div class="user-detail-grid">' +
      panel('认证来源', '', login + ldap + (canEdit ?
        '<details class="user-detail-editor"><summary>' + tx('更改认证来源') + '</summary>' +
        '<form class="user-form" data-user-setup>' +
        select('接入方式', 'action', [['attach', t('接入现有认证')], ['create', t('创建认证系统')]], p.action || 'attach') +
        '<div data-user-method-types></div><div data-portal-fields class="user-form-grid"></div>' +
        applyAckBodyHtml('Scheme') + '<div class="user-actions">' + button('保存配置') + '</div>' + feedback() +
        '</form></details>' : '') + (p.type === 'ldap' && config.ldapOps?.length ?
        '<div class="user-actions">' + link('user/directory', '打开用户目录') + '</div>' : '')) +
      panel('飞书通讯录', '', (config.directoryConnector ?
        '<dl class="user-facts"><div><dt>ConnectOps</dt><dd>' + esc(config.directoryConnector) + '</dd></div></dl>' +
        capabilityList(config.directoryOps, { 'directory-user-get': '查询用户', 'directory-user-create': '创建用户',
          'directory-user-update': '更新用户', 'directory-group-get': '查询用户组', 'directory-group-create': '创建用户组',
          'directory-member-add': '添加成员', 'directory-member-remove': '移除成员' }) +
        (config.directoryOps?.length ? '<div class="user-actions">' + link('user/feishu', '打开飞书通讯录') + '</div>' : '') :
        state('尚未接入飞书通讯录')) +
        (canEdit && directories.length ? '<details class="user-detail-editor"><summary>' + tx(config.directoryConnector ?
          '更换目录 ConnectOps' : '接入飞书通讯录') + '</summary><form class="user-form" data-user-directory-setup>' +
          select('目录 ConnectOps', 'connector', directories, config.directoryConnector) + applyAckBodyHtml('Scheme') +
          '<div class="user-actions">' + button('保存通讯录配置') + '</div>' + feedback() + '</form></details>'
          : canEdit ? '<p class="user-muted">' + tx('当前没有登记飞书目录读取能力的 ConnectOps。') + '</p>' : '')) + '</div>' +
      '<div data-source-update role="status"></div>';
    function reload(label) {
      return ctx.api.request(configPath, { signal: ctx.signal }).then((reply) => {
        if (!el.isConnected) return reply;
        if (reply.ok) {
          config = reply.data;
          paint();
          el.querySelector('[data-source-update]').innerHTML = '<p class="user-feedback">' + tx(label) + '</p>';
        }
        return reply;
      });
    }
    const setup = el.querySelector('[data-user-setup]');
    if (setup) wireSetup(setup, ctx, config, auth, reload);
    formAction(el.querySelector('[data-user-directory-setup]'), async (values, form) => {
      const reply = await ctx.api.request(configPath, {
        method: 'PUT', body: { action: 'attach', type: 'feishu', connector: values.get('connector'), designAck: readApplyAckOf(form) },
      });
      return reply.ok ? reload('通讯录配置已保存') : reply;
    });
  }
  paint();
}

function capabilityList(available, labels) {
  const enabled = (available || []).filter((op) => labels[op]);
  return enabled.length ? '<ul class="user-capabilities">' + enabled.map((op) => '<li>' + tx(labels[op]) + '</li>').join('') +
    '</ul>' : '<p class="user-muted">' + tx('当前连接器没有登记这里需要的目录能力。') + '</p>';
}

function wireSetup(form, ctx, config, auth, reload) {
  const p = config.portal || {};
  const action = form.elements.action;
  const types = form.querySelector('[data-user-method-types]');
  const fields = form.querySelector('[data-portal-fields]');
  function paintFields() {
    const type = form.elements.type.value;
    const installer = action.value === 'create' && config.installers?.[type];
    const connected = !installer && ['ldap', 'inner', 'other'].includes(type);
    const ldapChoices = type === 'ldap' ? auth.filter(([name]) => name === p.connector ||
      config.connectors[name].some((op) => op === 'user-get' || op === 'user-search')) : auth;
    form.querySelector('button[type="submit"]').textContent = t(installer ? '启动安装流程' : '保存认证配置');
    fields.innerHTML = (connected ?
      select('认证 ConnectOps', 'connector', [['', t('请选择 ConnectOps'), false], ...ldapChoices], p.type === type && p.connector || '') :
      '') + (type === 'ldap' ? field('LDAP 管理员组', 'ldapAdminGroup', { value: config.ldapAdminGroup || '', required: true,
      hint: '该组会获得 global/admin 角色。' }) : '') + (type === 'builtin' ?
      field('根管理员账号', 'admin', { value: config.builtinRoot?.account || '', required: true }) +
      field('根管理员密码', 'rootPassword', { type: 'password', required: !config.builtinRoot?.account, autocomplete: 'new-password' }) :
      !installer && type !== 'sso' ? field('已有可登录的管理员', 'admin', { required: true }) : '');
  }
  function paintTypes(preferred) {
    const create = action.value === 'create';
    const options = create ? [['builtin', t('内置')], ...['ldap', 'sso'].filter((key) => config.installers?.[key])
      .map((key) => [key, t(portalNames[key])])] : ['ldap', 'sso', 'inner', 'other'].map((key) => [key, t(portalNames[key])]);
    types.innerHTML = select('认证类型', 'type', options, preferred);
    form.elements.type.addEventListener('change', paintFields);
    paintFields();
  }
  paintTypes(p.type);
  action.addEventListener('change', () => paintTypes());
  formAction(form, async (values) => {
    const type = values.get('type');
    const install = values.get('action') === 'create' && config.installers?.[type];
    if (install) {
      const ldapAdminGroup = values.get('ldapAdminGroup');
      const reply = await ctx.api.triggerWorkflow(install, ldapAdminGroup ? { note: JSON.stringify({ ldapAdminGroup }) } : undefined);
      if (!reply.ok || !reply.data?.accepted) return { ok: false, error: reply.data?.reason || reply.error || t('安装流程未受理') };
      form.querySelector('[data-user-feedback]').innerHTML = tx('安装流程已受理') +
        (reply.data.run ? ' <a class="user-name-link" href="#/wf/' + esc(encodeURIComponent(install)) + '/r/' + esc(encodeURIComponent(reply.data.run)) + '">' +
          tx('查看运行') + '</a>' : '');
      return reply;
    }
    if (['ldap', 'inner', 'other'].includes(type) && !values.get('connector')) return fail('请选择认证 ConnectOps');
    const reply = await ctx.api.request(configPath, {
      method: 'PUT', body: { ...Object.fromEntries(values), designAck: readApplyAckOf(form) },
    });
    return reply.ok ? reload('认证配置已保存') : reply;
  });
}

export async function render(el, ctx) {
  const route = ctx.pattern || ctx.route || 'user';
  if (route === 'user/access') return renderUserHome(el, ctx);
  const base = route === 'user' ? 'user/directory' : route.split('/').slice(0, 2).join('/');
  const [title, description, kind] = pages[base] || pages['user/directory'];
  el.innerHTML = '<div class="view-inner workspace-page user-access user-workbench">' +
    screenHead(t(title), t(description), base === 'user/directory' ? link('user/access', '我的权限') :
      base === 'user/feishu' ? link('user/sources', '身份来源') : '') +
    '<div data-user-content aria-busy="true">' + state('正在加载') + '</div></div>';
  const content = el.querySelector('[data-user-content]');
  const info = await ctx.api.request(configPath, { signal: ctx.signal });
  if (!content.isConnected) return;
  content.removeAttribute('aria-busy');
  if (!info.ok) {
    renderReadError(content, info, () => render(el, ctx));
    return;
  }
  const config = info.data || {};
  if (kind) await renderDirectory(content, ctx, config, kind, ctx.params?.name);
  else if (base === 'user/sources') sourceCard(content, ctx, config);
  else if (base === 'user/credentials') await renderCredentials(content, ctx, config, ctx.params?.name);
  else if (base === 'user/feishu') renderFeishu(content, ctx, config);
}
