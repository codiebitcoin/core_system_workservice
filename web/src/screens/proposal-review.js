import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { designDocRoute } from './design-navigation.js';
import { safeLink } from '../render/chips.js';
import { loadYaml, renderMarkdown, splitFrontmatter } from '../render/md.js';

export function proposalRef(key) {
  const parts = String(key || '').split('|');
  return parts.length === 3 && parts[0] === 'proposal' && parts[1] && parts[2]
    ? { scope: parts[1], name: parts[2] } : null;
}

// Proposal objects may be YAML, flow-style YAML (including JSON), or Markdown
// with a YAML header. Only the authored Markdown belongs in the reading pane.
export function proposalReviewOf(p) {
  const { fm, body } = splitFrontmatter(p.content);
  const declaration = loadYaml(fm || body);
  const spec = p.spec || declaration?.spec;
  return {
    ...spec, ...p,
    body: (!fm && (declaration?.kind === 'Proposal' || declaration?.spec) ? '' : body).trim(),
  };
}

const section = (label, html) => html
  ? '<section class="mt-3"><h3 class="h6">' + esc(tr(label)) + '</h3>' + html + '</section>' : '';

export function proposalReviewHtml(p) {
  const review = proposalReviewOf(p);
  const acceptance = Array.isArray(review.acceptance) ? review.acceptance : [];
  const ref = String(review.landing?.ref || '');
  const doc = /^DesignDoc\/([^/]+)\/(.+)$/.exec(ref);
  const target = doc
    ? '<a href="#/' + esc(designDocRoute({ repo: doc[1], path: doc[2] })) + '">' + esc(doc[2]) + '</a>'
    : (/^https?:\/\//i.test(ref) ? safeLink(ref, ref) : esc(ref));
  return (review.summary ? '<p class="pre-line">' + esc(review.summary) + '</p>' : '') +
    (review.body && review.body !== review.summary ? '<div class="md-body">' + renderMarkdown(review.body) + '</div>' : '') +
    section('验收要求', acceptance.length ? '<ol>' + acceptance.map(line => '<li class="mb-2 pre-line">' + esc(line) + '</li>').join('') + '</ol>' : '') +
    section('影响范围', review.impact && '<p class="pre-line">' + esc(review.impact) + '</p>') +
    section('目标文档或产物', target);
}
