import { confirmModal } from './modal.js';
import { t as tr } from '../core/i18n.js';
import { esc } from '../core/format.js';
import { diffLines, renderDiff } from '../render/diff.js';

export function isApplyCommand(text) {
  return /^(?:确认(?:修改|提交|应用)?|应用修改|apply|confirm)[。!！]?$/i.test(String(text || '').trim());
}

export async function approveDesign(ctx, files, policy) {
  if (!policy) {
    const response = await ctx.api.request('v1/session-policy', {signal:ctx.signal});
    if (response.ok) policy = response.data?.effective;
  }
  if (ctx.signal?.aborted) return false;
  if (policy?.plan?.designApply === 'direct') return { designConfirmed:false };
  const confirmed = await confirmModal({
    title:tr('确认应用设计文档修改'),confirmText:tr('确认'),
    body:files.map((file) => '<h3>' + esc(file.path) + '</h3>' + renderDiff(diffLines(file.old,file.next))).join(''),
  });
  return confirmed && !ctx.signal?.aborted && { designConfirmed:true };
}
