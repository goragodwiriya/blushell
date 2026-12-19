'use strict';
const $ = id => document.getElementById(id);
const api = window.go?.main?.Desktop;
// Without a connection there is no server data at all, not even an example.
const idle=()=>({Services:[],Systemd:false});
const idleText='เลือกเครื่องที่บันทึกไว้ทางซ้าย หรือเพิ่มเซิร์ฟเวอร์ใหม่';
let current=null, data=idle(), filter='all', draft=null, busy=false, picked=false;
// The profile the connect dialog was opened for, and the host keys it read.
let formProfile=null, trustKeys={};
const storage='blu-ssh-profiles-v1';
let profiles=[];
async function loadProfiles(){
  if(!api)return;
  try{
    let legacy=[];
    try{
      const stored=JSON.parse(localStorage.getItem(storage));
      if(Array.isArray(stored))legacy=stored.filter(p=>p?.Target?.Host&&p.Fingerprint)
        .map(p=>({...p,rememberKey:p.rememberKey!==false}));
    }catch{}
    profiles=await api.Profiles(legacy)||[];
    sidebar();
    if(legacy.length)localStorage.removeItem(storage);
  }catch{notify('ไม่สามารถโหลดโปรไฟล์ที่บันทึกไว้');}
}
function notify(message=''){
  $('notice').textContent=message;
  $('notice').hidden=!message;
}
async function save(){
  try { await api.SaveProfiles(profiles); }
  catch { notify('บันทึกรายการเครื่องในอุปกรณ์นี้ไม่ได้'); }
}
function element(tag,text,cls){
  const e=document.createElement(tag);
  if(text!=null)e.textContent=text;
  if(cls)e.className=cls;
  return e;
}
function address(t){return t.User+'@'+(t.Host.includes(':')?'['+t.Host+']':t.Host)+':'+t.Port;}
function sidebar(){
  $('servers').replaceChildren();
  $('noServers').hidden=profiles.length>0;
  for(const p of profiles){
    const b=$('serverItem').content.firstElementChild.cloneNode(true);
    b.classList.toggle('selected',current===p);
    const facts=[p.Target.User+' · '+p.Target.Port];
    if(p.Jump?.Target?.Host)facts.push('ผ่าน '+p.Jump.Target.Host);
    if(!p.Fingerprint)facts.push('รอยืนยัน Host Key');
    b.querySelector('span').replaceChildren(p.name||p.Target.Host,element('small',facts.join(' · ')));
    if(p.name)b.title=address(p.Target);
    b.classList.toggle('pending',!p.Fingerprint);
    b.onclick=()=>openForm(p,true);
    const menu=element('button','•••','more');
    menu.setAttribute('aria-label','จัดการ '+address(p.Target));menu.title='เปลี่ยนกุญแจหรือลบโปรไฟล์';
    menu.onclick=()=>openForm(p);
    const group=element('div',null,'profile');
    group.append(b,menu);$('servers').append(group);
  }
}
function services(){
  const q=$('query').value.toLowerCase().trim();
  const rows=document.querySelector('#dashboard tbody');
  rows.replaceChildren();
  if(showProcesses)return processList(q,rows);
  for(const s of data.Services||[]){
    const state=['active','failed'].includes(s.State)?s.State:'other';
    if((filter!=='all'&&filter!==state)||!s.Name.toLowerCase().includes(q))continue;
    const tr=element('tr'),td=element('td');
    td.append(element('span',s.State,'badge '+state));
    const cell=element('td');
    const title=s.Name.replace(/\.service$/,'');
    if(current)cell.append(linkButton(title,()=>serviceActions(s.Name)));
    else cell.textContent=title;
    tr.append(cell,td,element('td',s.Detail));
    rows.append(tr);
  }
  $('empty').textContent=!data.Systemd?'อ่านข้อมูล systemd ไม่ได้':rows.children.length?'':'ไม่พบบริการ';
  for(const b of document.querySelectorAll('[data-state]'))b.classList.toggle('active',filter===b.dataset.state);
}
function render(reset=true){
  const t=current?.Target;
  $('crumb').textContent=t?.Host||'ยังไม่ได้เชื่อมต่อ';
  $('host').textContent=current?data.Hostname:'ยังไม่ได้เชื่อมต่อเซิร์ฟเวอร์';
  $('sub').textContent=current?address(t):idleText;
  $('dashboard').classList.toggle('offline',!current);
  $('disconnect').hidden=$('refresh').hidden=!current;
  if(current&&!data.TerminalOnly)readings();
  setMode();
  $('count').textContent=data.Systemd?data.Services.length:'–';
  if(reset){resetAccounts();filter='all';tab(false);}else services();
  sidebar();
}
function usage(used,total){return (used/1048576).toFixed(1)+' / '+(total/1048576).toFixed(1)+' GiB';}
function readings(){
  const t=current?.Target;
  $('meters').replaceChildren();
  function meter(title,value,desc,color){
    const panel=element('div',null,'panel meter'),col=element('div'),ring=element('div',null,'ring');
    col.append(element('strong',title),element('b',value.toFixed(1)+'%'),element('div',desc,'muted'));
    ring.style.setProperty('--color',color);
    ring.style.setProperty('--value',value+'%');
    panel.append(col,ring);
    $('meters').append(panel);
  }
  meter('CPU',data.CPU,(data.Cores||'–')+' vCPU · เฉลี่ย 1 วินาที','#3273ee');
  meter('หน่วยความจำ',100*data.MemoryUsed/data.Memory,usage(data.MemoryUsed,data.Memory),'#11b4a1');
  meter('ดิสก์ /',100*data.DiskUsed/data.Disk,usage(data.DiskUsed,data.Disk),'#8b65ee');
  const mins=Math.floor(data.Uptime/60);
  $('info').replaceChildren();
  for(const [key,value] of [
    ['ระบบปฏิบัติการ',data.OS],['Kernel',data.Kernel],
    ['เปิดใช้งานมาแล้ว',Math.floor(mins/1440)+' วัน '+Math.floor(mins/60)%24+' ชม. '+mins%60+' นาที'],
    ['ปลายทาง SSH',address(t)]
  ]){
    const group=element('div');
    group.append(element('dt',key),element('dd',value));
    $('info').append(group);
  }
  mainReadingTime=new Date();
  updateFleetMain();
  $('stamp').textContent='อ่านล่าสุด '+mainReadingTime.toLocaleTimeString('th-TH');
}
// Jump host field: [user@]host[:port], the user defaulting to the server's.
function parseJump(text,user){
  text=text.trim();
  if(!text)return null;
  const m=/^(?:([^@\s]+)@)?(\[[0-9a-fA-F:.]+\]|[^\s:@\[\]]+)(?::(\d{1,5}))?$/.exec(text);
  if(!m)throw Error('Jump host ต้องอยู่ในรูป ผู้ใช้@ชื่อเครื่อง:พอร์ต');
  return {Host:m[2].replace(/^\[|\]$/g,'').toLowerCase(),Port:Number(m[3]||22),User:m[1]||user};
}
function hasJump(p){return !!p?.Jump?.Target?.Host;}
function showKnown(id,key){
  const known=$(id);
  known.className='known '+(key?.Known||'');
  known.hidden=!key?.Known;
  known.textContent=key?.Known==='match'?'✓ ตรงกับ Host Key ที่เครื่องนี้เชื่อถือใน '+key.Source:
    key?.Known==='other'?key.Source+' บันทึก Host Key อื่นไว้สำหรับที่อยู่นี้ เครื่องอาจถูกติดตั้งใหม่หรือมีผู้ดักกลางทาง ตรวจกับผู้ดูแลก่อนยืนยัน':'';
}
// Keys trusted before, in known_hosts or PuTTY, need no second confirmation.
function showTrust(saved){
  const jump=hasJump(draft),waiting=jump&&!draft.Fingerprint;
  $('target').disabled=true;
  $('trust').hidden=false;updateAuth();
  $('jumpPrint').hidden=!jump;
  if(jump){
    $('jumpAddress').textContent=address(draft.Jump.Target);
    $('jumpFingerprint').textContent=draft.Jump.Fingerprint;
  }
  $('fingerprint').textContent=waiting?'อ่านได้หลังยืนยันตัวตนกับ Jump host':draft.Fingerprint;
  showKnown('jumpKnown',saved?null:trustKeys.jump);showKnown('known',saved||waiting?null:trustKeys.target);
  const trusted=[jump&&trustKeys.jump,!waiting&&trustKeys.target].filter(k=>k!==false).every(k=>k?.Known==='match');
  $('confirmed').required=!saved&&!trusted;
  $('confirmRow').hidden=saved||trusted;
  $('next').textContent=nextLabel();
}
function nextLabel(){
  return !draft?'ตรวจสอบ SSH':hasJump(draft)&&!draft.Fingerprint?'ตรวจสอบผ่าน Jump host':'เชื่อมต่อ';
}
async function restoreKey(p,profile=p){
  $('rememberKey').checked=p.rememberKey!==false;
  if(p.passwordLogin)return;
  const file=await api.SavedKey(profile);
  if(file){
    picked=true;
    $('file').textContent=file+' · เปลี่ยนไฟล์';
  }
}
function openForm(p,quick=false){
  if(busy)return;
  $('connect').reset();$('error').textContent='';$('file').textContent='เลือกไฟล์ Private Key';
  // An imported server has no pin yet: it goes through the new-server steps.
  const pending=p&&!p.Fingerprint;
  formProfile=p||null;trustKeys={};
  picked=false;draft=pending?null:p||null;$('rememberKeyRow').hidden=false;hidePassphrase();
  $('dialogTitle').textContent=pending?'ยืนยันเครื่องที่นำเข้า':p?'เชื่อมต่อเซิร์ฟเวอร์':'เพิ่มเซิร์ฟเวอร์';
  $('target').disabled=false;$('confirmed').required=false;
  $('trust').hidden=true;$('remove').hidden=!p;$('rememberRow').hidden=!!p;
  $('jumpPrint').hidden=true;
  $('next').textContent='ตรวจสอบ SSH';
  if(p){
    $('method').value=p.passwordLogin?'password':'key';$('direct').checked=!!p.direct;
    $('address').value=p.Target.Host;$('user').value=p.Target.User;$('port').value=p.Target.Port;
    $('jump').value=hasJump(p)?address(p.Jump.Target):'';
    if(!pending)showTrust(true);
  }
  if(!p||pending){$('dialog').showModal();return;}
  run(async()=>{
    try{
      await restoreKey(p);
      if(quick&&picked){
        $('sub').textContent='กำลังเชื่อมต่อ '+address(p.Target);
        try{await connect();}finally{
          $('sub').textContent=current?address(current.Target):idleText;
        }
      }else $('dialog').showModal();
    }catch(err){$('dialog').showModal();throw err;}
  },true);
}
function lock(value){
  busy=value;
  // The server's questions arrive while a login runs: their dialog stays usable.
  document.querySelectorAll('button:not(#promptDialog button)').forEach(b=>b.disabled=value);
  updateArrows();
  $('next').textContent=value?'กำลังตรวจสอบ…':nextLabel();
}
async function run(action,modal=false){
  if(busy)return;
  $('error').textContent='';notify();lock(true);
  try {
    if(!api)throw Error('เปิดไฟล์โปรแกรม BluPanel Desktop เพื่อใช้ SSH');
    await action();
  } catch(err) {
    if(modal)$('error').textContent=String(err.message||err);
    else notify(String(err.message||err));
  } finally {lock(false);}
}
$('connect').onsubmit=e=>{
  e.preventDefault();
  run(async()=>{
    if(!draft){
      const t={Host:$('address').value.trim().toLowerCase(),User:$('user').value.trim(),Port:Number($('port').value)};
      const j=parseJump($('jump').value,t.User);
      // A pinned profile for the address is compared with, by its key type.
      const pinned=h=>profiles.find(p=>p.Fingerprint&&p.Target.Host===h.Host&&p.Target.Port===h.Port);
      const existing=pinned(t);
      $('target').disabled=true;
      try{
        if(j){
          const hop=pinned(j);
          trustKeys={jump:await api.Inspect(hop?{Target:j,Fingerprint:hop.Fingerprint,KeyType:hop.KeyType||''}:{Target:j})};
          if(hop&&hop.Fingerprint!==trustKeys.jump.Fingerprint)throw Error('ลายนิ้วมือของ Jump host เปลี่ยนไป โปรดตรวจสอบกับผู้ดูแล');
          draft={Target:t,Fingerprint:'',KeyType:existing?.KeyType||'',Jump:{Target:j,Fingerprint:trustKeys.jump.Fingerprint,KeyType:trustKeys.jump.KeyType}};
        }else{
          trustKeys={target:await api.Inspect(existing?{Target:t,Fingerprint:existing.Fingerprint,KeyType:existing.KeyType||''}:{Target:t})};
          if(existing&&existing.Fingerprint!==trustKeys.target.Fingerprint)throw Error('ลายนิ้วมือของเครื่องนี้เปลี่ยนไป โปรดตรวจสอบกับผู้ดูแล');
          draft={Target:t,Fingerprint:trustKeys.target.Fingerprint,KeyType:trustKeys.target.KeyType};
        }
      }catch(err){$('target').disabled=false;throw err;}
      showTrust(!!existing&&!j);
      const saved=profiles.find(p=>address(p.Target)===address(t));
      if(saved){$('method').value=saved.passwordLogin?'password':'key';updateAuth();await restoreKey(saved,draft);}
      return;
    }
    if(!picked&&$('method').value==='key')throw Error('กรุณาเลือกไฟล์ Private Key');
    if(hasJump(draft)&&!draft.Fingerprint){
      // Log in to the jump host to read the server's key; the dialog keeps
      // the password or passphrase for the login that follows.
      const password=$('method').value==='password'?$('password').value:'',passphrase=password?'':$('passphrase').value;
      if($('method').value==='password'&&!password)throw Error('กรุณากรอกรหัสผ่าน SSH');
      const existing=profiles.find(p=>p.Fingerprint&&p.Target.Host===draft.Target.Host&&p.Target.Port===draft.Target.Port);
      try{trustKeys.target=await api.InspectVia(draft,password,passphrase);}
      catch(err){
        if(!password&&keyErrors.includes(String(err?.message||err)))askPassphrase();
        throw err;
      }
      if(existing&&existing.Fingerprint!==trustKeys.target.Fingerprint)throw Error('ลายนิ้วมือของเครื่องนี้เปลี่ยนไป โปรดตรวจสอบกับผู้ดูแล');
      draft={...draft,Fingerprint:trustKeys.target.Fingerprint,KeyType:trustKeys.target.KeyType};
      $('confirmed').checked=false;
      showTrust(false);
      return;
    }
    await connect();
  },true);
};
// Login reports an encrypted key with these exact messages (signer.go).
const keyErrors=['กุญแจนี้เข้ารหัสอยู่ กรุณาใส่รหัสผ่านของกุญแจ','รหัสผ่านของกุญแจไม่ถูกต้อง'];
function askPassphrase(){
  $('passphraseRow').hidden=false;
  // The quick-connect path opens the dialog after this returns.
  setTimeout(()=>$('passphrase').focus());
}
function hidePassphrase(){
  $('passphraseRow').hidden=true;
  $('passphrase').value='';
}
async function connect(){
  const passwordLogin=$('method').value==='password',direct=$('direct').checked;
  const remember=$('remember').checked,rememberKey=!passwordLogin&&remember&&$('rememberKey').checked;
  if(passwordLogin&&!$('password').value)throw Error('กรุณากรอกรหัสผ่าน SSH');
  if(!await confirmLeave())return;
  const password=passwordLogin?$('password').value:'',passphrase=passwordLogin?'':$('passphrase').value;
  $('password').value=$('passphrase').value='';
  let snapshot;
  try{snapshot=await api.Login(draft,rememberKey,password,direct,passphrase);}
  catch(err){
    if(!passwordLogin&&keyErrors.includes(String(err?.message||err)))askPassphrase();
    throw err;
  }
  hidePassphrase();
  clearWorkspace();
  stopLoop();
  data=snapshot;
  const match=profiles.find(p=>(!p.Fingerprint||p.Fingerprint===draft.Fingerprint)&&address(p.Target)===address(draft.Target));
  current={Target:draft.Target,Fingerprint:draft.Fingerprint,KeyType:draft.KeyType||'',rememberKey,passwordLogin,direct,customers:match?.customers||[],tunnels:match?.tunnels||[]};
  if(hasJump(draft))current.Jump=draft.Jump;
  if(match?.name)current.name=match.name;
  if(remember){
    profiles=profiles.filter(p=>address(p.Target)!==address(current.Target));
    profiles.unshift(current);
    await save();
    if(!rememberKey){
      try{await api.ForgetKey(current);}catch(err){notify(String(err));}
    }
  }
  if($('dialog').open)$('dialog').close();
  draft=null;
  render();
  openSavedTunnels();
  if(data.TerminalOnly){
    page('consolePage');
    try{await newTerminal();}catch(e){notify(String(e.message||e));}
  }else startLoop(true);
  if(data.Warning)notify(data.Warning);
}
function updateAuth(){
  const password=$('method').value==='password';
  $('passwordRow').hidden=!password;
  $('choose').hidden=password;
  $('rememberKeyRow').hidden=password||!$('remember').checked;
  if(!password)$('password').value='';
  else hidePassphrase();
}
$('method').onchange=$('remember').onchange=updateAuth;
$('choose').onclick=()=>run(async()=>{
  const file=await api.ChooseKey(draft);
  if(file){picked=true;$('file').textContent=file;hidePassphrase();}
},true);
$('dialog').oncancel=e=>{if(busy)e.preventDefault();};
$('dialog').onclose=()=>{draft=formProfile=null;trustKeys={};$('password').value=$('passphrase').value='';};
$('cancel').onclick=()=>$('dialog').close();
$('add').onclick=()=>openForm();
$('pause').onclick=()=>run(async()=>{
  if(running){stopLoop();await api.Pause();}
  else startLoop();
});
$('refresh').onclick=()=>{
  if(!$('accounts').hidden)return showAccounts(true);
  if(!$('filePage').hidden)return openFiles(folderPath);
  if(running){clearTimeout(timer);poll(++generation,true);}
  else run(async()=>{data=await api.Refresh();data.Receive=data.Transmit=null;processes=null;drawTelemetry();render(false);});
};
$('process').onclick=()=>{if(!showProcesses){saveView();tab(true);}};
$('units').onclick=()=>{if(showProcesses){saveView();tab(false);}};
async function disconnect(){
  if(!await confirmLeave())return false;
  clearWorkspace();
  stopLoop();
  await api?.Disconnect();
  current=null;data=idle();historyPoints=[];mainReadingTime=null;notify();render();return true;
}
$('disconnect').onclick=()=>run(disconnect);
$('welcomeAdd').onclick=()=>openForm();
wireImport();
wirePrompt();
$('welcomeTools').onclick=()=>$('toolTab').click();
$('welcomeHosting').onclick=()=>$('hostingTab').click();
$('remove').onclick=()=>run(async()=>{
  const p=formProfile;
  if(!p||!await ask('ลบโปรไฟล์',address(p.Target)+' · ไฟล์กุญแจต้นฉบับจะยังอยู่','ลบโปรไฟล์'))return;
  if(current&&address(current.Target)===address(p.Target)&&!await disconnect())return;
  await api.ForgetKey(p);
  profiles=profiles.filter(x=>x!==p);await save();sidebar();$('dialog').close();
},true);
$('query').oninput=services;
for(const b of document.querySelectorAll('[data-state]'))b.onclick=()=>{if(filter!==b.dataset.state)saveView();filter=b.dataset.state;services();};
$('users').onclick=()=>showAccounts();
$('overview').onclick=()=>viewAccounts(false);
$('findUser').oninput=renderAccounts;
wireWorkspace();
render();
loadProfiles();
