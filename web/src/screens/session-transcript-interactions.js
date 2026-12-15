import { t as tr } from '../core/i18n.js';
import { attachmentPath, bindMessageFiles } from './chat-files.js';
import { bindDesignPreview } from './design-preview.js';

const formats = {
  pdf: 'pdf', docx: 'office', xlsx: 'office', pptx: 'office', odt: 'office', ods: 'office', odp: 'office',
  png: 'image', jpg: 'image', jpeg: 'image', webp: 'image', gif: 'image', svg: 'image',
  txt: 'text', md: 'text', csv: 'text', tsv: 'text', json: 'text', yml: 'text', yaml: 'text',
};

function addAttachmentPreviews(el) {
  for (const link of el.querySelectorAll('.sesslog-md a[href]')) {
    const path = link.getAttribute('href');
    const name = link.textContent.trim();
    const suffix = /\.([a-z0-9]+)$/i.exec(name)?.[1].toLowerCase();
    const kind = suffix && formats[suffix];
    if (!attachmentPath(path) || !kind || link.nextElementSibling?.matches('[data-chat-file-preview]')) continue;
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'btn btn-ghost sm sesslog-link-preview';
    button.textContent = tr('预览');
    button.setAttribute('aria-label', tr('预览') + ' ' + name);
    button.dataset.chatFilePreview = path;
    button.dataset.previewKind = kind;
    button.dataset.filename = name;
    link.after(button);
  }
}

const mounted = new WeakSet();
export function bindSessionTranscript(el, ctx) {
  addAttachmentPreviews(el);
  bindMessageFiles(el);
  bindDesignPreview(el, '.sesslog-turns .md-code-block');
  if (mounted.has(el)) return;
  mounted.add(el);
  el.addEventListener('click', async (ev) => {
    const docRef = ev.target.closest('[data-session-doc]');
    if (!docRef) return;
    const ref = JSON.parse(docRef.dataset.sessionDoc);
    const { openRefDetail } = await import('./ref-detail.js');
    if (docRef.isConnected) await openRefDetail(ctx, ref);
  });
}
