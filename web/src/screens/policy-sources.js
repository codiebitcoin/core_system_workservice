import { esc } from '../core/format.js';
import { t as tr } from '../core/i18n.js';
import { policyLink } from './session-policy.js';
import { diffLines, renderDiff } from '../render/diff.js';

const t = (key) => esc(tr(key));
export function sourceRows(spec, raw = spec) {
  return [['designRef','设计文档'],['refRules','规则'],['refDocs','参考资料'],['workflows','可委派工作流'],['tools','工具']].map(([key,label]) => {
    const items = [].concat(spec[key] || []);
    return '<div class="policy-refs"><b>' + t(label) + '</b>' + (items.map((item)=>key==='tools'?'<code>'+esc(item)+'</code>':policyLink(item)).join('') || t('无')) +
      (!Object.hasOwn(raw,key) && items.length ? '<small>' + t('继承') + '</small>' : '') + '</div>';
  }).join('');
}
export function turnSources(events) {
  const start = events?.findLast((e) => e.type==='turn/start' || e.type==='assistant/task' || e.type==='assistant/object');
  const refs = start?.data?.sources || [];
  const memory = start?.data?.memory;
  return (refs.length ? '<details open><summary>' + t('本轮注入资料') + ' · ' + refs.length + '</summary>' +
    refs.map((item) => '<div class="policy-refs">' + policyLink(item.ref) + '<small>' + esc(item.revision?.slice(0,8) || '') + '</small></div>').join('') + '</details>' : '') +
    (memory?.ref ? '<p class="small faint">' + esc(memory.ref) + ' · ' + t('本轮记忆') + ' ' + esc(memory.chars) + ' ' + t('字') + ' ' + esc(memory.warning || '') + '</p>' : '');
}

export function draftEvidence(ref,read,content) {
  const d=read?.ok?read.data:null;
  const key=[ref.kind,ref.scope,ref.name].join('/');
  const state=read?.status===404?'暂无待审草稿':read?.status===403?'无权查看草稿':'草稿暂不可读';
  const stale=d?.stale || (d?.baseResourceVersion!=null && Number(d.baseResourceVersion)!==Number(ref.rv));
  return '<section class="workspace-surface scheme-design-section" data-mode-drafts><h2>'+t('相关草稿')+'</h2>'+
    (!d?'<p class="small faint">'+t(state)+'</p>':'<p>'+esc(d.summary||tr('待审草稿'))+' · '+esc(d.updatedAt||'')+' · r'+esc(d.baseResourceVersion||0)+'</p>'+
      (stale?'<p role="alert">'+t('草稿已被替代或基线已变化')+'</p>':'<a class="lk" href="#/approvals/'+encodeURIComponent(key)+'">'+t('去审批')+'</a>')+
      '<details><summary>'+t('查看差异')+'</summary>'+renderDiff(diffLines(content,d.content||''))+'</details>')+'<div data-linked-drafts></div></section>';
}
export async function showModeSources(el,ctx,ref,raw) {
  const host=el.querySelector('[data-mode-sources]');
  if (!host) return;
  const response=await ctx.api.request('v1/chat/modes/design?scope='+encodeURIComponent(ref.scope),{signal:ctx.signal}).catch(()=>null);
  if(!host.isConnected || ctx.signal?.aborted)return;
  const mode=response?.data?.chatMode?.modes?.find((item)=>item.name===raw.mode && item.ref===[ref.kind,ref.scope,ref.name].join('/'));
  const spec=mode||raw;
  host.innerHTML='<h2>'+t(mode?'生效引用与工具':'已声明的引用与工具')+'</h2>'+sourceRows(spec,raw);
  const refs=new Set([spec.designRef,...(spec.refDocs||[]),...(spec.refRules||[]),...(spec.workflows||[])]);
  const linked=el.querySelector('[data-linked-drafts]');
  if(!linked || !ctx.api.drafts)return;
  const listing=await ctx.api.drafts().catch(()=>null);
  if(!linked.isConnected || ctx.signal?.aborted)return;
  const items=listing?.data?.drafts?.filter((d)=>refs.has([d.kind,d.scope,d.name].join('/')));
  if(items?.length)linked.innerHTML='<b>'+t('关联资料草稿')+'</b>'+items.map((d)=>'<p>'+policyLink([d.kind,d.scope,d.name].join('/'))+' '+esc(d.summary||'')+'</p>').join('');
  else if(!listing?.ok)linked.textContent=tr('关联资料草稿暂不可读');
}
