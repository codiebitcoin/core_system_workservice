import { t as tr } from '../core/i18n.js';

export function pdfName(path) {
  const stem = String(path).split('/').pop().replace(/\.md$/i, '')
    .replace(/[\\:*?"<>|\x00-\x1f]/g, '-').replace(/[. ]+$/, '');
  return (stem || 'document') + '.pdf';
}

export function bindPDFExport(container, ctx, repo, path, sha) {
  const button = container.querySelector('[data-dd-export-pdf]');
  if (!button) return;
  const status = container.querySelector('[data-dd-export-status]');
  button.addEventListener('click', async () => {
    if (button.disabled) return;
    button.disabled = true;
    button.setAttribute('aria-busy', 'true');
    button.textContent = tr('正在生成 PDF…');
    if (status) status.textContent = '';
    try {
      const r = await ctx.api.designDocPDF(repo, path, sha, ctx.signal);
      if (ctx.signal?.aborted || !button.isConnected) return;
      if (!r.ok || !r.data?.size) {
        if (status) status.textContent = r.status === 409 ? tr('文档已更新，请刷新后再导出。') : tr('PDF 导出失败，请重试。');
        return;
      }
      const href = URL.createObjectURL(r.data);
      try {
        const a = document.createElement('a');
        a.download = pdfName(path);
        a.href = href;
        document.body.append(a);
        a.click();
        a.remove();
      } finally { setTimeout(() => URL.revokeObjectURL(href), 30000); }
    } catch {
      if (status && !ctx.signal?.aborted) status.textContent = tr('PDF 导出失败，请重试。');
    } finally {
      button.disabled = false;
      button.removeAttribute('aria-busy');
      button.textContent = tr('导出 PDF');
    }
  });
}
