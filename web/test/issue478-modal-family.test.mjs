/* issue478-modal-family.test.mjs —— #478 审批弹窗族五处塌陷修复验收：
 * ① stripHtml：上游富文本摘要纯文本化（标签剥除+实体解码），纯文本输入原样通过；
 * ② draftLastSaveNoteOf 摘要经 stripHtml（确认弹窗不再字面渲染 </div><div…>）；
 * ③ 批注 textarea 规格化：全宽 + min-height（≥3 行）+ 自动聚焦在挂载后；
 * ④ 模态互斥：confirmModal/htmlModal/remarkConfirmModal 三入口 modalBlocked 守卫在册，
 *    已有弹窗在场=拒绝开第二个（resolve 取消语义）；
 * ⑤ remarkConfirmModal：挂 modalHost（不再裸挂 body）+ ESC 关闭；
 * ⑥ 人话：批注块/按组弹窗「已决成员自动跳过」→「已处理的自动跳过」。 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { consoleDom, modalShown } from './helpers/console-dom.mjs';
import { setLocale } from '../src/core/i18n.js';

setLocale('zh');
const WEB = fileURLToPath(new URL('../', import.meta.url));
const src = (p) => readFileSync(WEB + p, 'utf8');

test('#478 stripHtml：富文本摘要→纯文本；纯文本原样通过', async () => {
  const { stripHtml } = await import('../src/core/format.js');
  const dirty = '</div><div style="line-height:1.55">摘要：改了三处\n\n<b>影响</b>：无&nbsp;副作用 &amp; 可回滚';
  const out = stripHtml(dirty);
  assert.ok(!/[<>]/.test(out), '零标签残留');
  assert.ok(out.includes('摘要：改了三处'), '正文保留');
  assert.ok(out.includes('无 副作用 & 可回滚'), '实体解码（&nbsp;/&amp;）');
  const plain = stripHtml('普通文本\n\n第二段');
  assert.equal(plain, '普通文本\n\n第二段', '纯文本零改动');
});

test('#478 draftLastSaveNoteOf 摘要经 stripHtml——弹窗/回执不再字面渲染 HTML', async () => {
  const { draftLastSaveNoteOf } = await import('../src/screens/approvals.js');
  const note = draftLastSaveNoteOf({
    summary: '</div><div style="line-height:1.55">摘要：修 #466 路由词形',
    fieldManager: 'console:revise',
  });
  assert.ok(!/[<>]/.test(note), '回执词形零标签');
  assert.match(note, /^摘要：/, '前缀词形保留');
});

test('#478 审批弹窗聚焦批注、禁止叠开、允许遮罩取消与 Esc 退出', async (t) => {
  const { window, app } = consoleDom(t);
  const { remarkConfirmModal } = await import('../src/screens/approval-remark.js');
  const { confirmModal, htmlModal, modalActive } = await import('../src/screens/modal.js');

  const remark = remarkConfirmModal({ title: '审批', decision: 'reject' });
  const dialog = app.querySelector('.modal');
  await modalShown(dialog);
  const textarea = dialog.querySelector('[data-ap-remark]');
  assert.equal(textarea.getAttribute('rows'), '3');
  assert.equal(window.document.activeElement, textarea);
  assert.equal(dialog.getAttribute('aria-modal'), 'true');
  assert.equal(modalActive(), true);
  assert.equal(await confirmModal({ title: '重复确认' }), false);
  await htmlModal({ title: '重复详情' });
  assert.equal(app.querySelectorAll('.modal').length, 1);

  dialog.querySelector('[data-cc-modal-ok]').click();
  assert.match(dialog.querySelector('[data-ap-remark-hint]').textContent, /批注必填/);
  assert.equal(modalActive(), true);
  textarea.value = '缺少回归验证';
  dialog.querySelector('[data-cc-modal-ok]').click();
  assert.deepEqual(await remark, { ok: true, note: '缺少回归验证' });

  const confirm = confirmModal({ title: '确认操作' });
  const overlay = app.querySelector('.modal');
  await modalShown(overlay);
  overlay.dispatchEvent(new window.MouseEvent('mousedown', { bubbles: true }));
  overlay.dispatchEvent(new window.MouseEvent('click', { bubbles: true }));
  assert.equal(await confirm, false);
  assert.equal(modalActive(), false);

  const detail = htmlModal({ title: '详情' });
  const content = app.querySelector('.modal');
  await modalShown(content);
  content.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  await detail;
  assert.equal(modalActive(), false);
});

test('#478 人话：批注/按组弹窗「已处理的自动跳过」——零「已决成员」黑话', () => {
  const ap = src('src/screens/approvals.js');
  assert.ok(!ap.includes('已决成员自动跳过'), '黑话清零');
  assert.match(ap, /已处理的自动跳过/, '人话词形在册');
});
