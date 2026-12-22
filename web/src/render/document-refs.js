import { objRoute } from './chips.js';

export function documentRefRenderer(ref) {
  if (!ref?.name || !ref?.scope) return undefined;
  const query = new URLSearchParams({ scope: ref.scope });
  if (Number(ref.rv) > 0) query.set('rv', String(ref.rv));
  return (href, type) => {
    const media = /^media:([a-f0-9]{64})$/.exec(href);
    if (media) return '/v1/objects/Doc/' + encodeURIComponent(ref.name) + '/media/' + media[1] + '?' + query;
    const doc = /^doc:([a-z0-9](?:[a-z0-9_.-]*[a-z0-9])?)$/.exec(href);
    if (doc && type === 'link') return '#/' + objRoute('Doc', ref.scope, doc[1]);
    const provider = /^provider:Provider\/(.+)\/([a-z0-9](?:[a-z0-9_.-]*[a-z0-9])?)$/.exec(href);
    if (provider && type === 'link' && provider[1] === ref.scope) return '#/' + objRoute('Provider', provider[1], provider[2]);
    return type === 'image' ? '' : href;
  };
}
