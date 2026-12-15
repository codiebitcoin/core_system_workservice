import { esc } from '../core/format.js';
import { t } from '../core/i18n.js';
import { button, fail, feedback, field, formAction, link, panel, select, state, tx } from './user-ui.js';

const userId = ['用户 ID', 'userId', true];
const groupId = ['用户组 ID', 'groupId', true];
const departmentIds = ['部门 ID（逗号分隔）', 'departmentIds', true];
const forms = {
  'directory-user-get': ['查询用户', [userId]],
  'directory-user-create': ['创建用户', [['姓名', 'name', true], ['手机号', 'mobile', true], departmentIds, ['邮箱', 'email']]],
  'directory-user-update': ['更新用户', [userId, ['姓名', 'name'], ['手机号', 'mobile'], ['邮箱', 'email']]],
  'directory-group-get': ['查询用户组', [groupId]],
  'directory-group-create': ['创建用户组', [['组名称', 'name', true], ['说明', 'description']]],
  'directory-member-add': ['添加组成员', [groupId, userId]],
  'directory-member-remove': ['移除组成员', [groupId, userId]],
};

function resultView(data) {
  const row = data?.user || data?.group || data;
  const facts = [
    ['名称', row?.name], ['用户 ID', row?.user_id || row?.open_id || row?.union_id],
    ['用户组 ID', row?.group_id || row?.id], ['邮箱', row?.email],
    ['说明', row?.description], ['部门 ID', row?.department_ids?.join('、')],
  ].filter(([, value]) => value);
  return (facts.length ? '<dl class="user-facts">' + facts.map(([label, value]) =>
    '<div><dt>' + tx(label) + '</dt><dd>' + esc(value) + '</dd></div>').join('') + '</dl>' : '') +
    (data && Object.keys(data).some((key) => key !== 'ok') ? '<details class="user-connector-response"><summary>' +
      tx('查看接口回执') + '</summary><pre>' + esc(JSON.stringify(data, null, 2)) + '</pre></details>' : '');
}

export function renderFeishu(el, ctx, config) {
  const connector = config.directoryConnector;
  const operations = Object.entries(forms).filter(([op]) => config.directoryOps?.includes(op));
  if (!connector || !operations.length || config.canCallDirectory === false) {
    el.innerHTML = panel('通讯录连接', connector || '', state(!connector ? '尚未接入飞书通讯录' : config.canCallDirectory === false ? '当前账号没有调用此 ConnectOps 的权限' : '连接器没有可用的通讯录操作') +
      (config.canConfigure ? '<div class="user-actions">' + link('user/sources', '配置 ConnectOps', true) + '</div>' : ''));
    return;
  }
  el.innerHTML = '<div class="user-detail-grid">' + panel('目录操作', connector,
    '<form class="user-form" data-feishu-directory>' + select('操作', 'op', operations.map(([op, [label]]) => [op, t(label)])) +
    '<div class="user-form-grid" data-feishu-fields></div><div class="user-actions">' + button(operations[0][1][0]) +
    '</div>' + feedback() + '</form>') + panel('结果', '', '<div data-feishu-result>' +
    state('运行查询或提交操作后，结果会显示在这里') + '</div>') + '</div>';
  const form = el.querySelector('[data-feishu-directory]');
  const fields = form.querySelector('[data-feishu-fields]');
  const output = el.querySelector('[data-feishu-result]');
  function paint() {
    const [label, inputs] = forms[form.elements.op.value];
    fields.innerHTML = inputs.map(([title, name, required]) =>
      field(title, name, { required, type: name === 'email' ? 'email' : name === 'mobile' ? 'tel' : 'text' })).join('') +
      (inputs.includes(userId) ? select('用户 ID 类型', 'idType', ['user_id', 'open_id', 'union_id'].map((id) => [id, id])) : '') +
      (form.elements.op.value === 'directory-member-remove' ? '<label class="user-confirm"><input type="checkbox" required>' +
        '<span>' + tx('确认从指定飞书组移除该用户') + '</span></label>' : '');
    form.querySelector('button').textContent = t(label);
    output.innerHTML = state('等待操作结果');
  }
  form.elements.op.addEventListener('change', paint);
  paint();
  formAction(form, async (values) => {
    const op = values.get('op');
    const body = Object.fromEntries([...values].filter(([key, value]) => key !== 'op' && value.trim())
      .map(([key, value]) => [key, value.trim()]));
    for (const [label, key, required] of forms[op][1]) {
      if (required && !body[key]) return { ok: false, error: t('请填写') + ' ' + t(label) };
    }
    if (body.departmentIds) body.departmentIds = body.departmentIds.split(/[,，]/).map((value) => value.trim()).filter(Boolean);
    if (op === 'directory-user-create' && !body.departmentIds?.length) return fail('请填写至少一个部门 ID');
    if (op === 'directory-user-update' && !body.name && !body.mobile && !body.email) return fail('请填写至少一项要更新的资料');
    output.innerHTML = state('正在等待飞书返回结果');
    const reply = await ctx.api.request('v1/connectops/' + encodeURIComponent(connector) + '/' + encodeURIComponent(op),
      { method: 'POST', body });
    output.innerHTML = reply.ok ? '<p class="user-result-title">' + tx(forms[op][0]) + ' · ' + tx('成功') +
      '</p>' + resultView(reply.data) : state('飞书操作失败', String(reply.error || reply.status));
    return reply;
  });
}
