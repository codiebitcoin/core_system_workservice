export function objectBrowseRoute(filters = {}) {
  const params = new URLSearchParams({ view: 'browse', scope: '*', category: 'design,runtime' });
  Object.entries(filters).forEach(([key, value]) => {
    if (value) params.set(key, String(value));
  });
  return 'obj?' + params.toString();
}

export function tagRoute(tag) {
  return objectBrowseRoute({ tag });
}

export const ATTENTION_OBJECT_ROUTE = 'obj/AttentionReport/global/current';
