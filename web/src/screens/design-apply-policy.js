import { confirmModal } from './modal.js';
import { t as tr } from '../core/i18n.js';
import { esc } from '../core/format.js';
import { diffLines, renderDiff } from '../render/diff.js';

export function isApplyCommand(text) {
  return /^(?:确认(?:修改|提交|应用)?|应用修改|apply|confirm)[。!！]?$/i.test(String(text || '').trim());
}

export async function approveDesign(ctx, files, policy, review) {
  if (!policy) {
    const response = await ctx.api.request('v1/session-policy', {signal:ctx.signal});
    if (response.ok) policy = response.data?.effective;
  }
  if (ctx.signal?.aborted) return false;
  const direct = policy?.plan?.designApply === 'direct';
  if (direct && !review) return { designConfirmed:false };
  // 按钮打开的预览本身就是一次人工确认。显式命令仍遵循原有的策略。
  const confirmed = review ? await review() : await confirmModal({
    title:tr('确认应用设计文档修改'),confirmText:tr('确认'),
    body:files.map((file) => '<h3>' + esc(file.path) + '</h3>' + renderDiff(diffLines(file.old,file.next))).join(''),
  });
  return confirmed && !ctx.signal?.aborted && { designConfirmed:!direct };
}
