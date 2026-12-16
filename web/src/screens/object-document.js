import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { dumpYaml, loadYaml, rawDisclosure, renderMarkdown, splitFrontmatter, yamlToCards } from '../render/md.js';

const proseKeys = new Map([
  ['summary', '摘要'], ['description', '说明'], ['body', '内容'], ['acceptance', '验收条件'], ['impact', '影响'],
]);

export function objectDocumentOf(content, preferMarkdown = false) {
  const raw = String(content || '');
  const front = splitFrontmatter(raw.trimStart());
  if (front.fm) return { raw, metadata: loadYaml(front.fm), markdown: front.body };
  const tree = loadYaml(raw);
  const yaml = tree && !Array.isArray(tree) && (!preferMarkdown ||
    typeof tree.kind === 'string' || typeof tree.apiVersion === 'string' || !!tree.spec);
  return yaml ? { raw, metadata: tree, tree } : { raw, markdown: raw };
}

export function objectTitleOf(document, fallback) {
  const root = document.metadata || {};
  const title = root.spec?.title || root.metadata?.title || root.title;
  return typeof title === 'string' && title.trim() ? title.trim() : fallback;
}

export function objectDocumentHtml(document, resolveRef) {
  if (!document.raw.trim()) return '<p class="small faint">' + esc(tr('本文档暂无正文。')) + '</p>';
  const { tree, markdown, raw } = document;
  let html;
  if (tree) {
    const { apiVersion, kind, metadata, spec, ...values } = tree;
    const prose = [];
    const remaining = spec && typeof spec === 'object' && !Array.isArray(spec) ? { ...spec } : null;
    if (remaining) {
      if (typeof remaining.title === 'string') delete remaining.title;
      for (const [key, label] of proseKeys) {
        const value = remaining[key];
        let body;
        if (typeof value === 'string' && value.trim()) body = renderMarkdown(value, resolveRef, { codeBlocks: true });
        else if (Array.isArray(value) && value.length && value.every((item) => typeof item === 'string')) {
          body = '<ul>' + value.map((item) => '<li>' + esc(item) + '</li>').join('') + '</ul>';
        }
        if (!body) continue;
        prose.push('<section class="object-document-prose"><h3>' + esc(tr(label)) + '</h3>' + body + '</section>');
        delete remaining[key];
      }
      Object.assign(values, remaining);
    } else if (spec !== undefined) {
      values.spec = spec;
    }
    const fields = Object.keys(values).length ? yamlToCards(dumpYaml(values)) : '';
    html = prose.join('') + fields;
  } else {
    html = renderMarkdown(markdown, resolveRef, { codeBlocks: true });
  }
  return (html ? '<div class="run-config-document object-document-content">' + html + '</div>' : '') +
    rawDisclosure(tr('查看原文'), raw);
}
