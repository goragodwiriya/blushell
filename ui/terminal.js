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
  showHistoryKeys();
  for(const item of shells){
    item.node.hidden=item!==p;
    item.tab.classList.toggle('selected',item===p);
  }
  if(p){
    fitCurrent();
    scheduleColors(p);
    p.tab.scrollIntoView({inline:'nearest',block:'nearest'});
    p.term.focus();
  }else $('shellStatus').textContent='กด + Shell เพื่อเปิด Terminal';
  if(!$('findBar').hidden)$('findCount').textContent='';
}
function discard(p){
  p.disposed=true;
  clearColors(p);
  shells.delete(p);
  p.term.dispose();p.tab.remove();p.node.remove();
  if(activeShell===p)selectShell([...shells].at(-1)||null);
}
function confirmLeave(){
  const open=[...shells].some(p=>!p.ended),forwards=runningTunnels(),moving=activeTransfers();
  if(!open&&!forwards&&!moving)return true;
  const lost=[open&&'แท็บ Terminal ที่ยังทำงานอยู่จะถูกปิด รวมถึงงานที่ยังไม่ได้บันทึก',forwards&&'Port forwarding ที่เปิดอยู่ '+forwards+' รายการจะถูกปิด',
    moving&&'งานโอนไฟล์ที่ยังไม่จบ '+moving+' งานจะถูกยกเลิก'];
  return ask('ออกจากเครื่องนี้',lost.filter(Boolean).join(' · '),'ปิดและดำเนินการต่อ');
}
async function closeShell(p){
  if(busy)return;
  if(!p.ended&&!await ask('ปิด '+p.label,'งานที่กำลังทำใน Terminal นี้อาจหยุดลง','ปิดแท็บ'))return;
  const id=p.id,wasActive=p===activeShell;
  forgetShell(p.key);
  discard(p);
  if(wasActive&&previousViews.length)navigate(false,true);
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
  // Leave a full-screen program's screen and modes so the history, this
  // notice and any new session start from a sane terminal. Text is kept.
  // 1049l also restores the saved cursor, so send it only from that screen.
  p.term.write((p.term.buffer.active.type==='alternate'?'\x1b[?1049l':'')+endModes);
  p.term.writeln('\r\n\x1b[90m['+status+(p.interactive?' · กด Enter หรือปุ่มเชื่อมต่อใหม่เพื่อเปิด Shell ใหม่':'')+']\x1b[0m');
  p.tab.classList.add('ended');
  if(p===activeShell){fitCurrent();showHistoryKeys();}
}
const endModes='\x1b[!p\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?25h\x1b[0m';
// Only a plain shell reopens: command tabs (restart, passwd and the like)
// must never run again by themselves. The old text stays above.
async function reconnectShell(p=activeShell){
  if(!p?.ended||!p.interactive||p.disposed||p.reconnecting)return;
  p.reconnecting=true;
  try{
    const id=await api.OpenShell(p.term.cols,p.term.rows,'','',false);
    if(p.disposed){api.CloseShell(id).catch(()=>{});return;}
    p.id=id;p.ended=false;p.queue=Promise.resolve();
    p.term.options.disableStdin=false;
    p.term.writeln('\x1b[90m[เชื่อมต่อใหม่ '+new Date().toLocaleTimeString('th-TH')+']\x1b[0m');
    p.tab.classList.remove('ended');
    if(p===activeShell){fitCurrent();showHistoryKeys();p.term.focus();}
    receive(p);
  }finally{p.reconnecting=false;}
}
async function newTerminal(action='',target='',sudo=false,label='Shell'){
  if(!current)throw Error('กรุณาเชื่อมต่อเซิร์ฟเวอร์ก่อน');
  const origin=captureView();
  page('consolePage',false);
  const node=element('div',null,'screen');
  $('screens').append(node);
  const term=new Terminal({
    fontFamily:'"DejaVu Sans Mono",Consolas,monospace',fontSize:termFont,lineHeight:1.17,
    cursorBlink:true,scrollback:5000,allowProposedApi:true,
    theme:palette(),minimumContrastRatio:4.5
  });
  const fit=new FitAddon.FitAddon();
  term.loadAddon(fit);
  term.open(node);
  const p={node,term,fit,label,interactive:!action,colors:[],tab:element('div',null,'shellTab'),queue:Promise.resolve()};
  const select=linkButton(label,()=>{if(!busy&&p!==activeShell){saveView();selectShell(p);}});
  const close=linkButton('×',()=>closeShell(p));close.title='ปิดแท็บ';
  p.tab.append(select,close);
  $('shellTabs').append(p.tab);shells.add(p);selectShell(p);
  try{
    p.id=await api.OpenShell(term.cols,term.rows,action,target,sudo);
  }catch(err){discard(p);if(origin)restoreView(origin);throw err;}
  saveView(origin);
  // The session id changes on reconnect; history refers to the first one.
  p.key=p.id;
  p.label=label+' '+p.id;select.textContent=p.label;
  term.onWriteParsed(()=>scheduleColors(p));
  term.onScroll(()=>scheduleColors(p));
  term.buffer.onBufferChange(()=>{if(p===activeShell)showHistoryKeys();scheduleColors(p);});
  term.onData(text=>sendKeys(p,new TextEncoder().encode(text)));
  term.onBinary(s=>sendKeys(p,Uint8Array.from(s,x=>x.charCodeAt(0))));
  term.onResize(({cols,rows})=>{
    scheduleColors(p);
    if(!p.disposed&&!p.ended)api.ResizeShell(p.id,cols,rows).catch(()=>{});
  });
  term.attachCustomKeyEventHandler(ev=>{
    if(p.ended&&p.interactive&&ev.key==='Enter'&&!ev.ctrlKey&&!ev.altKey&&!ev.metaKey&&!ev.shiftKey){
      if(ev.type==='keydown'&&!ev.repeat)run(()=>reconnectShell(p));
      return false;
    }
    if(!ev.ctrlKey||ev.altKey||ev.metaKey||ev.isComposing)return true;
    const normal=term.buffer.active.type==='normal';
    let handler;
    if(ev.code==='KeyC'&&(ev.shiftKey||term.hasSelection()))handler=copyText;
    else if(ev.code==='KeyV'&&(ev.shiftKey||normal))handler=pasteText;
    else if(ev.code==='KeyR'&&!ev.shiftKey)handler=()=>term.input('\x12');
    else if(ev.code==='KeyE'&&ev.shiftKey)handler=openDraft;
    if(!handler)return true;
    ev.preventDefault();
    if(ev.type==='keydown'&&!ev.repeat)handler();
    return false;
  });
  // Do not allow the remote host to change the desktop clipboard via OSC 52.
  term.parser.registerOscHandler(52,()=>true);
  // Nor open links it embeds with OSC 8; the text still shows, as plain text.
  term.parser.registerOscHandler(8,()=>true);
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
    if(p===activeShell&&!p.disposed){notify();p.term.clearSelection();p.term.focus();}
  }catch{notify('คัดลอกไม่ได้');}
}
async function safePaste(p,text){
  if(!text||!p||p.ended||p.disposed)return;
  if(text.length>262144){notify('วางได้สูงสุด 256 KiB ต่อครั้ง');return;}
  if(/[\x00-\x1f\x7f]/.test(text)&&!await ask('วางข้อความลง Terminal','มีอักขระควบคุมหรือขึ้นบรรทัดใหม่ อาจทำให้คำสั่งเริ่มทำงานทันที','วางข้อความ'))return;
  if(p===activeShell&&!p.disposed&&!p.ended&&!$('consolePage').hidden){p.term.paste(text);p.term.focus();}
}
async function pasteText(){
  const p=activeShell;
  if(!p)return;
  try{
    const text=window.runtime?.ClipboardGetText?await window.runtime.ClipboardGetText():await navigator.clipboard.readText();
    await safePaste(p,text);
  }catch{notify('อ่านคลิปบอร์ดไม่ได้ ใช้การวางของระบบแทน');}
}

// Forward readline keys only. History belongs to the remote shell, and no
// keystroke log or command collection is maintained in the desktop.
function showHistoryKeys(){
  const p=activeShell;
  $('historyKeys').hidden=!p?.interactive||!p.id||p.ended||p.term.buffer.active.type!=='normal';
  $('reconnect').hidden=!p?.interactive||!p.ended;
}
function historyKey(key){
  const p=activeShell;
  if(!p?.interactive||!p.id||p.ended||p.term.buffer.active.type!=='normal')return;
  const prefix=p.term.modes.applicationCursorKeysMode?'\x1bO':'\x1b[';
  p.term.input(key==='search'?'\x12':prefix+key);
  p.term.focus();
}
let draftShell=null;
function openDraft(){
  const p=activeShell;
  if(!p||p.ended||!p.id||$('draftDialog').open)return;
  draftShell=p;
  $('draftTarget').textContent=address(current.Target)+' · '+p.label;
  $('commandDraft').value=p.term.getSelection();
  $('draftDialog').showModal();
  $('commandDraft').focus();
}
function wireTerminal(){
  initColors();
  wireTerminalTools();
  $('reconnect').onclick=()=>run(()=>reconnectShell());
  $('copy').onclick=copyText;$('paste').onclick=pasteText;
  $('historyUp').onclick=()=>historyKey('A');
  $('historyDown').onclick=()=>historyKey('B');
  $('historySearch').onclick=()=>historyKey('search');
  $('editCommand').onclick=openDraft;
  $('draftCancel').onclick=()=>$('draftDialog').close();
  $('draftDialog').onclose=()=>{
    $('commandDraft').value='';
    draftShell=null;
    if(!$('actionDialog').open)activeShell?.term.focus();
  };
  $('draftPaste').onclick=()=>{
    const text=$('commandDraft').value,p=draftShell;
    $('draftDialog').close();
    if(p===activeShell)safePaste(p,text);
  };
}
