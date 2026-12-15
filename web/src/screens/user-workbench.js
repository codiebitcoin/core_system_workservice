import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { objRoute, screenHead } from '../render/chips.js';
import { dumpYaml } from '../render/md.js';
import { applyAckBodyHtml, readApplyAckOf } from './objects-create-gate.js';

const configPath = 'v1/user-system';
const reference = (kind, name) => kind.toLowerCase() + '/global/' + name;
const bindingPath = (kind, name) => configPath + '/bindings/' + encodeURIComponent(kind) + '/' + encodeURIComponent(name);
const titles = {
  user: '用户系统', 'user/directory': '用户与组',
  'user/credentials': '个人凭据', 'user/feishu': '飞书通讯录',
};

export function portalChoices(action, installers = {}) {
  return action === 'create'
    ? [['builtin', '内置', true], ['ldap', 'LDAP', Boolean(installers.ldap)], ['sso', 'SSO', Boolean(installers.sso)]]
    : [['ldap', 'LDAP', true], ['sso', 'SSO', true], ['inner', '内部用户系统', true],
      ['feishu', '飞书通讯录', true], ['other', '其他认证连接器', true]];
}

function field(label, name, { type = 'text', value = '', required = false, autocomplete = '' } = {}) {
  return '<label>' + esc(tr(label)) + '<input class="inp" name="' + esc(name) + '" type="' + esc(type) +
    '" value="' + esc(value) + '"' + (required ? ' required' : '') +
    (autocomplete ? ' autocomplete="' + esc(autocomplete) + '"' : '') + '></label>';
}

function button(label) {
  return '<button class="btn btn-primary" type="submit">' + esc(tr(label)) + '</button>';
}

function status(el, text) {
  const node = el.querySelector('[data-user-status]') || el.parentElement?.querySelector('[data-user-status]');
  if (node) node.textContent = text || '';
}

function formAction(el, selector, fn) {
  const form = el.querySelector(selector);
  if (!form) return;
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    const btn = form.querySelector('button[type="submit"]');
    if (btn.disabled) return;
    btn.disabled = true;
    try {
      const reply = await fn(new FormData(form), form);
      if (reply && !reply.ok) status(el, String(reply.error || reply.status));
    } catch {
      status(el, tr('操作失败，请重新加载后重试'));
    } finally {
      btn.disabled = false;
    }
  });
}

async function renderConfig(el, ctx, data) {
  const p = data.portal || {};
  el.innerHTML = '<section class="card" style="padding:16px">' +
    (p.type ? '<p>' + esc(tr('当前登录方式')) + ' · ' + esc(p.type) + '</p>' : '') +
    (p.directory === 'feishu' ? '<p>' + esc(tr('已接入飞书通讯录')) + '</p>' : '') +
    (data.canConfigure ? '<form data-user-setup class="form-grid">' +
      '<label>' + esc(tr('初始化方式')) + '<select class="inp" name="action">' +
      '<option value="attach">' + esc(tr('接入已有用户系统')) + '</option>' +
      '<option value="create">' + esc(tr('创建用户系统')) + '</option></select></label>' +
      '<label>' + esc(tr('类型')) + '<select class="inp" name="type"></select></label>' +
      '<div data-portal-fields></div>' + applyAckBodyHtml('Scheme') + button('保存配置') + '</form>' : '') +
    '<p><a class="lk" href="#/user/feishu">' + esc(tr('管理飞书通讯录')) + '</a></p>' +
    '</section>';
  const form = el.querySelector('[data-user-setup]');
  if (!form) return;
  const action = form.elements.action;
  const type = form.elements.type;
  const fields = form.querySelector('[data-portal-fields]');
  function paintFields() {
    const installer = action.value === 'create' && data.installers?.[type.value];
    const connected = !installer && ['ldap', 'inner', 'other'].includes(type.value);
    form.querySelector('button[type="submit"]').textContent = tr(installer ? '启动安装流程' : '保存配置');
    fields.innerHTML = (connected ? field('认证连接器', 'connector', {
      value: p.connector || (type.value === 'ldap' ? 'connectops-ldap' : ''), required: true,
    }) : '') + (type.value === 'ldap'
      ? field('绑定 global/admin 的 LDAP 组', 'ldapAdminGroup', { value: data.ldapAdminGroup || '', required: true }) : '') +
      (type.value === 'builtin'
        ? field('根管理员账号', 'admin', { value: data.builtinRoot?.account || '', required: true }) +
          field('根管理员密码', 'rootPassword', { type: 'password', required: !data.builtinRoot?.account, autocomplete: 'new-password' })
        : !installer && !['sso', 'feishu'].includes(type.value) ? field('已有可登录的管理员', 'admin', { required: true }) : '');
  }
  function paintTypes(selected) {
    type.innerHTML = portalChoices(action.value, data.installers).map(([key, label, ready]) =>
      '<option value="' + key + '"' + (ready ? '' : ' disabled') + '>' +
      esc(tr(label) + (ready ? '' : ' · ' + tr('待接线'))) + '</option>').join('');
    if (selected) type.value = selected;
    paintFields();
  }
  action.value = p.action || 'attach';
  paintTypes(p.type);
  type.addEventListener('change', paintFields);
  action.addEventListener('change', () => paintTypes());
  formAction(el, '[data-user-setup]', async (values) => {
    if (values.get('action') === 'create' && data.installers?.[values.get('type')]) {
      const workflow = data.installers[values.get('type')];
      const ldapAdminGroup = values.get('ldapAdminGroup');
      const reply = await ctx.api.triggerWorkflow(workflow, ldapAdminGroup
        ? { note: JSON.stringify({ ldapAdminGroup }) } : undefined);
      if (reply.ok && reply.data?.accepted) {
        status(el.parentElement, tr('安装流程已受理') + (reply.data.run ? ' · ' + reply.data.run : ''));
        return reply;
      }
      return { ok: false, error: reply.data?.reason || reply.error || tr('安装流程未受理') };
    }
    const result = await ctx.api.request(configPath, {
      method: 'PUT', body: { ...Object.fromEntries(values), designAck: readApplyAckOf(form) },
    });
    if (result.ok) {
      await renderConfig(el, ctx, { ...data, portal: result.data.portal,
        ldapAdminGroup: result.data.ldapAdminGroup, builtinRoot: result.data.builtinRoot || data.builtinRoot });
      status(el.parentElement, tr('配置已保存'));
    }
    return result;
  });
}

function linkList(kind, objects) {
  return objects.map((o) => '<li><a class="lk" href="#/' +
    esc(objRoute(kind, o.scope || 'global', o.name)) + '">' + esc(o.name) + '</a></li>').join('');
}

function selectOptions(rows) {
  return rows.map((o) => '<option value="' + esc(o.name) + '">' + esc(o.name) + '</option>').join('');
}

function localRefName(kind, ref) {
  const value = String(ref);
  const prefix = kind.toLowerCase() + '/';
  const name = value.startsWith(prefix) ? value.slice(prefix.length).replace(/^global\//, '') : value;
  return name.includes('/') ? '' : name;
}

const directorySyncIssues = {
  invalid_name: 'UID 无法用于本地账号', missing_identity: '目录未返回唯一身份标识',
  reserved_name: '账号名由系统保留', ambiguous_identity: '目录返回了重复的账号或身份',
  identity_has_other_name: '目录身份已绑定到另一账号', name_conflict: '同名本地账号已保留',
  invalid_user: '本地用户对象无效', apply_failed: '写入失败或对象已更新',
};

function directorySyncReceipt(sync) {
  if (!sync) return '';
  const counts = [['新增', sync.created], ['更新', sync.updated], ['已同步', sync.unchanged], ['跳过', sync.skipped.length]];
  return '<p role="status">' + counts.map(([label, n]) => esc(tr(label)) + ' ' + esc(String(n))).join(' · ') +
    '</p>' + (sync.skipped.length ? '<ul>' + sync.skipped.map((issue) =>
      '<li>' + (issue.user ? esc(issue.user) + ' · ' : '') +
      esc(tr(directorySyncIssues[issue.reason] || '同步失败')) + '</li>').join('') + '</ul>' : '');
}

async function renderDirectory(el, ctx, canManage, ldap, sync) {
  const [users, groups, roles] = await Promise.all(
    ['User', 'Group', 'Role'].map((kind) => ctx.api.listObjects(kind, 'global')),
  );
  const failed = [users, groups, roles].find((r) => !r.ok);
  if (failed) {
    el.textContent = String(failed.error || failed.status);
    return;
  }
  const u = users.data.objects || [];
  const g = groups.data.objects || [];
  const r = roles.data.objects || [];
  el.innerHTML = '<section class="card" style="padding:16px"><h3>' + esc(tr('用户')) + '</h3><ul>' +
    linkList('User', u) + '</ul><h3>' + esc(tr('用户组')) + '</h3><ul>' + linkList('Group', g) +
    '</ul><h3>' + esc(tr('cored 角色')) + '</h3><ul>' + linkList('Role', r) + '</ul></section>' +
    (!canManage ? '' : '<section class="card" style="padding:16px"><form data-user-create class="form-grid">' +
      '<label>' + esc(tr('对象类型')) +
      '<select class="inp" name="kind"><option value="User">' + esc(tr('用户')) + '</option><option value="Group">' +
      esc(tr('用户组')) + '</option></select></label>' + field('名称', 'name', { required: true }) +
      button('创建') + '</form><form data-user-binding class="form-grid">' +
      '<label>' + esc(tr('对象类型')) + '<select class="inp" name="kind"><option value="User">' + esc(tr('用户')) +
      '</option><option value="Group">' + esc(tr('用户组')) + '</option></select></label>' +
      '<label>' + esc(tr('名称')) + '<select class="inp" name="object">' + selectOptions(u) + '</select></label>' +
      '<label>' + esc(tr('角色')) + '<select class="inp" name="roles" multiple>' + selectOptions(r) + '</select></label>' +
      '<label data-member-groups>' + esc(tr('用户组')) + '<select class="inp" name="groups" multiple>' + selectOptions(g) + '</select></label>' +
      '<button type="submit" disabled class="btn btn-primary">' + esc(tr('保存绑定')) + '</button></form></section>') +
    (ldap && canManage ? '<section class="card" style="padding:16px"><h3>LDAP ' + esc(tr('目录查询')) + '</h3>' +
      '<form data-ldap-sync>' + button('同步 LDAP 用户') + '</form>' + directorySyncReceipt(sync) +
      '<form data-ldap-lookup class="form-grid"><label>' + esc(tr('对象类型')) +
      '<select class="inp" name="kind"><option value="users">' + esc(tr('用户')) +
      '</option><option value="groups">' + esc(tr('用户组')) + '</option></select></label>' +
      field('名称', 'name', { required: true }) + button('查询') + '</form><pre data-ldap-result></pre></section>' : '');

  formAction(el, '[data-ldap-sync]', async () => {
    const reply = await ctx.api.request(configPath + '/directory/sync', { method: 'POST' });
    if (reply.ok) await renderDirectory(el, ctx, canManage, ldap, reply.data);
    return reply;
  });

  formAction(el, '[data-ldap-lookup]', async (values) => {
    const result = el.querySelector('[data-ldap-result]');
    result.textContent = '';
    const path = configPath + '/directory/' + values.get('kind') + '/' + encodeURIComponent(String(values.get('name')).trim());
    const reply = await ctx.api.request(path);
    if (reply.ok) result.textContent = JSON.stringify(reply.data.entries || [], null, 2);
    return reply;
  });

  formAction(el, '[data-user-create]', async (form) => {
    const name = String(form.get('name')).trim();
    const kind = String(form.get('kind'));
    if (!/^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$/.test(name) || !['User', 'Group'].includes(kind)) {
      return { ok: false, error: tr('名称或对象类型无效') };
    }
    const spec = kind === 'User'
      ? { display: name, roles: [], groups: [], auth: { mode: 'token', tokenRefs: ['secret:user-system/token/' + name] } }
      : { roles: [] };
    const doc = { apiVersion: 'core/v1', kind, metadata: { scope: 'global', name }, spec };
    const result = await ctx.api.apply({
      kind, scope: 'global', name, resourceVersion: 0, content: dumpYaml(doc), fieldManager: 'console:user-system',
    });
    if (result.ok) await renderDirectory(el, ctx, canManage, ldap);
    return result;
  });
  const bindings = el.querySelector('[data-user-binding]');
  if (!bindings) return;
  let current;
  const save = bindings.querySelector('button[type="submit"]');
  async function loadBindings() {
    const kind = bindings.elements.kind.value;
    const name = bindings.elements.object.value;
    current = null;
    save.disabled = true;
    if (!name) return;
    const reply = await ctx.api.request(bindingPath(kind, name));
    if (kind !== bindings.elements.kind.value || name !== bindings.elements.object.value) return;
    const doc = reply.ok && reply.data;
    if (!doc) {
      status(el.parentElement, tr('无法读取用户绑定'));
      return;
    }
    current = { kind, name, doc };
    for (const [fieldName, kind] of [['roles', 'Role'], ['groups', 'Group']]) {
      const selected = new Set((doc[fieldName] || []).map((ref) => localRefName(kind, ref)));
      for (const option of bindings.elements[fieldName].options) option.selected = selected.has(option.value);
    }
    save.disabled = false;
  }
  bindings.elements.object.addEventListener('change', loadBindings);
  bindings.elements.kind.addEventListener('change', () => {
    const users = bindings.elements.kind.value === 'User';
    bindings.elements.object.innerHTML = selectOptions(users ? u : g);
    bindings.querySelector('[data-member-groups]').hidden = !users;
    void loadBindings();
  });
  formAction(el, '[data-user-binding]', async (form) => {
    if (!current || current.kind !== form.get('kind') || current.name !== form.get('object')) {
      return { ok: false, error: tr('请先加载对象绑定') };
    }
    const { kind: objectKind, name, doc } = current;
    const body = { rv: doc.rv };
    for (const [fieldName, kind] of [['roles', 'Role'], ['groups', 'Group']]) {
      if (objectKind === 'Group' && fieldName === 'groups') continue;
      const visible = new Set([...bindings.elements[fieldName].options].map((option) => option.value));
      const retained = (doc[fieldName] || []).filter((ref) => !visible.has(localRefName(kind, ref)));
      body[fieldName] = retained.concat(form.getAll(fieldName).map((value) => reference(kind, value)));
    }
    const result = await ctx.api.request(bindingPath(objectKind, name), { method: 'PUT', body });
    if (result.ok) await loadBindings();
    return result;
  });
  await loadBindings();
}

const directoryForms = {
  'directory-user-get': ['查询用户', [['用户 ID', 'userId', true]]],
  'directory-user-create': ['创建用户', [['姓名', 'name', true], ['手机号', 'mobile', true], ['部门 ID（逗号分隔）', 'departmentIds', true], ['邮箱', 'email']]],
  'directory-user-update': ['更新用户', [['用户 ID', 'userId', true], ['姓名', 'name'], ['手机号', 'mobile'], ['邮箱', 'email']]],
  'directory-group-get': ['查询用户组', [['用户组 ID', 'groupId', true]]],
  'directory-group-create': ['创建用户组', [['用户组名称', 'name', true], ['说明', 'description']]],
  'directory-member-add': ['添加组成员', [['用户组 ID', 'groupId', true], ['用户 ID', 'userId', true]]],
  'directory-member-remove': ['移除组成员', [['用户组 ID', 'groupId', true], ['用户 ID', 'userId', true]]],
};

function renderFeishu(el, ctx) {
  el.innerHTML = '<section class="card" style="padding:16px"><form data-feishu-directory class="form-grid">' +
    '<label>' + esc(tr('操作')) + '<select class="inp" name="op">' + Object.entries(directoryForms).map(([op, [label]]) =>
      '<option value="' + op + '">' + esc(tr(label)) + '</option>').join('') + '</select></label>' +
    '<div data-feishu-fields></div>' + button('执行') + '</form><pre data-feishu-result></pre></section>';
  const form = el.querySelector('[data-feishu-directory]');
  const fields = form.querySelector('[data-feishu-fields]');
  const resultSlot = el.querySelector('[data-feishu-result]');
  const paint = () => {
    fields.innerHTML = directoryForms[form.elements.op.value][1].map(([label, name, required]) =>
      field(label, name, { required })).join('');
    resultSlot.textContent = '';
  };
  form.elements.op.addEventListener('change', paint);
  paint();
  formAction(el, '[data-feishu-directory]', async (values) => {
    const op = values.get('op');
    const body = Object.fromEntries([...values].filter(([key, value]) => key !== 'op' && value.trim()));
    if (body.departmentIds) body.departmentIds = body.departmentIds.split(',').map((value) => value.trim()).filter(Boolean);
    const reply = await ctx.api.request('v1/connectops/connectops-feishu/' + encodeURIComponent(op), { method: 'POST', body });
    resultSlot.textContent = reply.ok ? JSON.stringify(reply.data, null, 2) : String(reply.error || reply.status);
    return reply;
  });
}

function renderCredentials(el, ctx, data) {
  const ldap = data.portal?.type === 'ldap';
  const adminTarget = data.canConfigure ? field('目标用户（留空为本人）', 'user') : '';
  el.innerHTML = '<section class="card" style="padding:16px">' +
    (ldap ? '<form data-user-password class="form-grid">' +
      field('当前密码', 'current', { type: 'password', required: true, autocomplete: 'current-password' }) +
      field('新密码', 'new', { type: 'password', required: true, autocomplete: 'new-password' }) +
      button('修改 LDAP 密码') + '</form>' : '') +
    '<form data-user-token class="form-grid">' + adminTarget + button('重置 token') +
    '<output data-user-token-result></output></form></section>';
  formAction(el, '[data-user-password]', async (values, form) => {
    const reply = await ctx.api.request('v1/users/password', { method: 'POST', body: Object.fromEntries(values) });
    form.reset();
    if (reply.ok) status(el.parentElement, tr(reply.data.sessionsRevoked
      ? '密码已修改，请重新登录' : '密码已修改，其他会话的退出尚未确认'));
    return reply;
  });
  formAction(el, '[data-user-token]', async (values, form) => {
    const output = form.querySelector('[data-user-token-result]');
    output.textContent = '';
    const reply = await ctx.api.request('v1/users/token-rotate', { method: 'POST', body: Object.fromEntries(values) });
    if (reply.ok) {
      output.textContent = String(reply.data.token || '');
      status(el.parentElement, tr(reply.data.sessionsRevoked ? 'token 已更新' : 'token 已更新，其他会话的退出尚未确认'));
    }
    return reply;
  });
}

export async function render(el, ctx) {
  const route = ctx.pattern || ctx.route || 'user';
  const title = titles[route] || titles.user;
  el.innerHTML = '<div class="view-inner">' + screenHead(tr(title), '') +
    (route === 'user' ? '<a class="lk" href="#/designdoc/core_design/concepts%2FScopeDevelopment.md">' +
      esc(tr('Scope 开发指南')) + '</a>' : '') +
    '<p class="small" role="status" data-user-status></p><div data-user-content></div></div>';
  const panel = el.querySelector('[data-user-content]');
  const info = await ctx.api.request(configPath);
  if (!panel.isConnected) return;
  if (!info.ok) {
    status(panel.parentElement, String(info.error || info.status));
    return;
  }
  const data = info.data || {};
  if (route === 'user/directory') await renderDirectory(panel, ctx, data.canConfigure, data.portal?.type === 'ldap');
  else if (route === 'user/credentials') renderCredentials(panel, ctx, data);
  else if (route === 'user/feishu') renderFeishu(panel, ctx);
  else await renderConfig(panel, ctx, data);
}
