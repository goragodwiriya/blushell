'use strict';
const shells=new Set();
let activeShell=null;
function fitCurrent(){
  const p=activeShell;
  if(!p||$('consolePage').hidden||p.node.hidden)return;
  p.fit.fit();
  $('shellStatus').textContent=p.label+' · '+(p.ended?'สิ้นสุดแล้ว':p.term.cols+' × '+p.term.rows);
}
function selectShell(p){
  activeShell=p;
  for(const item of shells){
    item.node.hidden=item!==p;
    item.tab.classList.toggle('selected',item===p);
  }
  if(p){
    fitCurrent();
    p.tab.scrollIntoView({inline:'nearest',block:'nearest'});
    p.term.focus();
  }else $('shellStatus').textContent='กด + Shell เพื่อเปิด Terminal';
}
function discard(p){
  p.disposed=true;
  shells.delete(p);
  p.term.dispose();p.tab.remove();p.node.remove();
  if(activeShell===p)selectShell([...shells].at(-1)||null);
}
function confirmLeave(){
  if(![...shells].some(p=>!p.ended))return true;
  return ask('ออกจากเครื่องนี้','แท็บ Terminal ที่ยังทำงานอยู่จะถูกปิด รวมถึงงานที่ยังไม่ได้บันทึก','ปิดและดำเนินการต่อ');
}
async function closeShell(p){
  if(!p.ended&&!await ask('ปิด '+p.label,'งานที่กำลังทำใน Terminal นี้อาจหยุดลง','ปิดแท็บ'))return;
  const id=p.id;
  discard(p);
  if(id)await api.CloseShell(id);
}
function encodeBytes(bytes){
  let s='';
  for(let n=0;n<bytes.length;n+=8192)s+=String.fromCharCode(...bytes.subarray(n,n+8192));
  return btoa(s);
}
function sendKeys(p,bytes){
  if(!p.id||p.ended||p.disposed)return;
  p.queue=p.queue.then(async()=>{
    for(let n=0;n<bytes.length;n+=32768){
      if(p.disposed||p.ended)return;
      await api.ShellWrite(p.id,encodeBytes(bytes.subarray(n,n+32768)));
    }
  }).catch(err=>{if(!p.disposed)notify(String(err.message||err));});
}
async function receive(p){
  let status='สิ้นสุดเซสชัน';
  try{
    while(!p.disposed){
      const chunk=await api.ShellRead(p.id);
      if(!chunk||p.disposed)break;
      const bytes=Uint8Array.from(atob(chunk),ch=>ch.charCodeAt(0));
      await new Promise(done=>p.term.write(bytes,done));
    }
  }catch(err){status=String(err.message||err);}
  if(p.disposed)return;
  p.ended=true;
  p.term.options.disableStdin=true;
  p.term.writeln('\r\n\x1b[90m['+status+']\x1b[0m');
  p.tab.classList.add('ended');
  if(p===activeShell)fitCurrent();
}
async function newTerminal(action='',target='',sudo=false,label='Shell'){
  if(!current)throw Error('กรุณาเชื่อมต่อเซิร์ฟเวอร์ก่อน');
  page('consolePage');
  const node=element('div',null,'screen');
  $('screens').append(node);
  const term=new Terminal({
    fontFamily:'"DejaVu Sans Mono",Consolas,monospace',fontSize:14,lineHeight:1.17,
    cursorBlink:true,scrollback:5000,allowProposedApi:false,
    theme:{background:'#0d192c',foreground:'#e3ebfd',cursor:'#6af3d2',selectionBackground:'#375791',blue:'#659bff',green:'#65d8ad'}
  });
  const fit=new FitAddon.FitAddon();
  term.loadAddon(fit);
  term.open(node);
  const p={node,term,fit,label,tab:element('div',null,'shellTab'),queue:Promise.resolve()};
  const select=linkButton(label,()=>selectShell(p));
  const close=linkButton('×',()=>closeShell(p));close.title='ปิดแท็บ';
  p.tab.append(select,close);
  $('shellTabs').append(p.tab);shells.add(p);selectShell(p);
  try{
    p.id=await api.OpenShell(term.cols,term.rows,action,target,sudo);
  }catch(err){discard(p);throw err;}
  p.label=label+' '+p.id;select.textContent=p.label;
  term.onData(text=>sendKeys(p,new TextEncoder().encode(text)));
  term.onBinary(s=>sendKeys(p,Uint8Array.from(s,x=>x.charCodeAt(0))));
  term.onResize(({cols,rows})=>{
    if(!p.disposed&&!p.ended)api.ResizeShell(p.id,cols,rows).catch(()=>{});
  });
  term.attachCustomKeyEventHandler(ev=>{
    if(ev.ctrlKey&&ev.shiftKey&&['KeyC','KeyV'].includes(ev.code)){
      ev.preventDefault();
      if(ev.type==='keydown'&&!ev.repeat)(ev.code==='KeyC'?copyText:pasteText)();
      return false;
    }
    return true;
  });
  // Do not allow the remote host to change the desktop clipboard via OSC 52.
  term.parser.registerOscHandler(52,()=>true);
  node.addEventListener('paste',e=>{
    e.stopImmediatePropagation();e.preventDefault();
    safePaste(p,e.clipboardData.getData('text/plain'));
  },true);
  selectShell(p);
  receive(p);
}
async function copyText(){
  const p=activeShell;
  if(!p)return;
  if(!p.term.hasSelection()){notify('เลือกข้อความใน Terminal ก่อนคัดลอก');return;}
  try{
    if(window.runtime?.ClipboardSetText)await window.runtime.ClipboardSetText(p.term.getSelection());
    else await navigator.clipboard.writeText(p.term.getSelection());
    notify();p.term.focus();
  }catch{notify('คัดลอกไม่ได้');}
}
async function safePaste(p,text){
  if(!text||!p||p.ended||p.disposed)return;
  if(text.length>262144){notify('วางได้สูงสุด 256 KiB ต่อครั้ง');return;}
  if(/[\x00-\x1f\x7f]/.test(text)&&!await ask('วางข้อความลง Terminal','มีอักขระควบคุมหรือขึ้นบรรทัดใหม่ อาจทำให้คำสั่งเริ่มทำงานทันที','วางข้อความ'))return;
  if(p===activeShell&&!p.disposed){p.term.paste(text);p.term.focus();}
}
async function pasteText(){
  const p=activeShell;
  if(!p)return;
  try{
    const text=window.runtime?.ClipboardGetText?await window.runtime.ClipboardGetText():await navigator.clipboard.readText();
    await safePaste(p,text);
  }catch{notify('อ่านคลิปบอร์ดไม่ได้ ใช้การวางของระบบแทน');}
}
