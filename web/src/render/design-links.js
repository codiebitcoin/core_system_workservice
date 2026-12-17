// Resolve links inside a repository, after the Markdown renderer has sanitised the DOM.
// The router decodes each path segment exactly once, including nested file names.
export function designLink(href, repo, path) {
  if (!repo || !path || !href || /^(?:[a-z][\w+.-]*:|\/|#\/)/i.test(href)) return '';
  const [target, fragment] = href.split('#', 2);
  if ((target && !/\.md$/i.test(target)) || (!target && !fragment)) return '';
  const parts = String(path).split('/');
  try {
    if (target) {
      parts.pop();
      for (const segment of target.split('/')) {
        const name = decodeURIComponent(segment);
        if (!name || name === '.') continue;
        if (/[\\/\u0000-\u001f]/.test(name)) return '';
        if (name === '..') {
          if (!parts.length) return '';
          parts.pop();
        } else parts.push(name);
      }
    }
    const section = fragment ? new URLSearchParams({ section: decodeURIComponent(fragment) }) : '';
    return '#/designdoc/' + encodeURIComponent(repo) + '/' + encodeURIComponent(parts.join('/')) +
      (section ? '?' + section : '');
  } catch { return ''; }
}

export function bindDesignLinks(article, repo, path, section = '') {
  if (!article?.querySelectorAll) return;
  for (const link of article.querySelectorAll('a[href]')) {
    const url = designLink(link.getAttribute('href'), repo, path);
    if (url) link.setAttribute('href', url);
  }
  if (!section) return;
  const slug = (s) => s.trim().toLowerCase().replace(/[^\p{L}\p{M}\p{N}_\s-]/gu, '').replace(/\s/g, '-');
  const heading = [...article.querySelectorAll('h1,h2,h3,h4,h5,h6')]
    .find((h) => slug(h.textContent) === slug(section));
  heading?.scrollIntoView?.({ block: 'start' });
}
