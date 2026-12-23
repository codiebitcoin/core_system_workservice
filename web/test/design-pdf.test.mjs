import {test} from 'node:test';
import assert from 'node:assert/strict';
import {Window} from 'happy-dom';
import {designDocActionsHtml} from '../src/screens/misc.js';
import {bindPDFExport, pdfName} from '../src/screens/design-pdf.js';
import {createApi} from '../src/core/api.js';

test('export includes the document version and receives PDF bytes, not JSON',async t=>{
 const req=t.mock.method(globalThis,'fetch',async()=>new Response('%PDF-example',{headers:{'Content-Type':'application/pdf'}}));
 const pdf=await createApi('/console').designDocPDF('example','docs/file.md','v1');
 assert.equal(req.mock.calls[0].arguments[0],'/console/v1/design-docs/example/docs%2Ffile.md?format=pdf&sha=v1');
 assert.equal(await pdf.data.text(),'%PDF-example');
 req.mock.mockImplementation(async()=>new Response('{}',{headers:{'Content-Type':'application/json'}}));
 assert.equal((await createApi().designDocPDF('example','docs/file.md','v1')).ok,false);
 assert.equal(pdfName('docs/测试:01.md'),'测试-01.pdf');
});

test('PDF export remains available for read-only documents and handles version conflicts',async()=>{
 const win=new Window();
 try {
  const root=win.document.body;
  root.innerHTML=designDocActionsHtml({repo:'example',path:'a.md',readOnly:true});
  const button=root.querySelector('[data-dd-export-pdf]');
  let calls=0;
  bindPDFExport(root,{api:{designDocPDF:async()=>{calls++;return {ok:false,status:409}}}},'example','a.md','old');
  button.click();
  button.click();
  assert.equal(button.disabled,true);
  await new Promise(resolve=>setImmediate(resolve));
  assert.equal(calls,1);
  assert.equal(button.disabled,false);
  assert.match(root.querySelector('[data-dd-export-status]').textContent,/刷新/);
 } finally {win.close()}
});
