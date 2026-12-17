'use strict';
const $ = id => document.getElementById(id);
const api = window.go?.main?.Desktop;
const sample = {
  Hostname:'web-01', OS:'Ubuntu 24.04 LTS', Kernel:'6.8.0-55-generic', Uptime:1075100,
  CPU:24.8, Cores:4, Memory:8388608, MemoryUsed:4739564,
  Disk:83886080, DiskUsed:26214400, Systemd:true,
  Services:['nginx','mariadb','php8.3-fpm','redis-server','ssh','cron','fail2ban','systemd-resolved']
    .map((name,i)=>({Name:name+'.service',State:i===3?'failed':i===6?'inactive':'active',Detail:i===3?'failed':i===6?'dead':'running'}))
};
let current=null, data=sample, filter='all', draft=null, busy=false, picked=false;
const storage='blu-ssh-profiles-v1';
let profiles=[];
try {
  const stored=JSON.parse(localStorage.getItem(storage));
  if(Array.isArray(stored)) profiles=stored.filter(p=>p?.Target?.Host && p.Fingerprint);
} catch { notify('ไม่สามารถอ่านรายการเครื่องที่บันทึกไว้'); }
function notify(message=''){
  $('notice').textContent=message;
  $('notice').hidden=!message;
}
function save(){
  try { localStorage.setItem(storage,JSON.stringify(profiles)); }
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
  for(const p of profiles){
    const b=$('demo').cloneNode(true);
    b.removeAttribute('id');
    b.classList.toggle('selected',current===p);
    b.querySelector('span').replaceChildren(p.Target.Host,element('small',p.Target.User+' · '+p.Target.Port));
    b.onclick=()=>openForm(p);
    $('servers').append(b);
  }
  $('demo').classList.toggle('selected',!current);
}
function services(){
  const q=$('query').value.toLowerCase().trim();
  const rows=document.querySelector('tbody');
  rows.replaceChildren();
  for(const s of data.Services){
    const state=['active','failed'].includes(s.State)?s.State:'other';
    if((filter!=='all'&&filter!==state)||!s.Name.toLowerCase().includes(q))continue;
    const tr=element('tr'),td=element('td');
    td.append(element('span',s.State,'badge '+state));
    tr.append(element('td',s.Name.replace(/\.service$/,'')),td,element('td',s.Detail));
    rows.append(tr);
  }
  $('empty').textContent=!data.Systemd?'อ่านข้อมูล systemd ไม่ได้':rows.children.length?'':'ไม่พบบริการ';
  for(const b of document.querySelectorAll('[data-state]'))b.classList.toggle('active',filter===b.dataset.state);
}
function render(reset=true){
  const t=current?.Target;
  $('crumb').textContent=t?.Host||'web-01';
  $('mode').textContent=current?'SSH · อ่านอย่างเดียว':'ข้อมูลตัวอย่าง';
  $('host').textContent=data.Hostname;
  $('sub').textContent=current?address(t):'ลองสำรวจหน้าจอ หรือเพิ่มเซิร์ฟเวอร์เพื่อดูข้อมูลจริง';
  $('disconnect').hidden=$('refresh').hidden=!current;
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
  const usage=(used,total)=>(used/1048576).toFixed(1)+' / '+(total/1048576).toFixed(1)+' GiB';
  meter('หน่วยความจำ',100*data.MemoryUsed/data.Memory,usage(data.MemoryUsed,data.Memory),'#11b4a1');
  meter('ดิสก์ /',100*data.DiskUsed/data.Disk,usage(data.DiskUsed,data.Disk),'#8b65ee');
  const mins=Math.floor(data.Uptime/60);
  $('info').replaceChildren();
  for(const [key,value] of [
    ['ระบบปฏิบัติการ',data.OS],['Kernel',data.Kernel],
    ['เปิดใช้งานมาแล้ว',Math.floor(mins/1440)+' วัน '+Math.floor(mins/60)%24+' ชม. '+mins%60+' นาที'],
    ['ปลายทาง SSH',t?address(t):'ubuntu@192.0.2.10:22']
  ]){
    const group=element('div');
    group.append(element('dt',key),element('dd',value));
    $('info').append(group);
  }
  $('stamp').textContent=current?'อ่านล่าสุด '+new Date().toLocaleTimeString('th-TH'):'ยังไม่ได้เชื่อมต่อเครื่องจริง';
  $('count').textContent=data.Systemd?data.Services.length:'–';
  if(reset){filter='all';$('query').value='';}
  services();sidebar();
}
function showTrust(saved){
  $('target').disabled=true;
  $('trust').hidden=false;
  $('fingerprint').textContent=draft.Fingerprint;
  $('confirmed').required=!saved;
  $('confirmRow').hidden=saved;
  $('next').textContent='เชื่อมต่อ';
}
async function restoreKey(p){
  $('rememberKey').checked=p.rememberKey!==false;
  const file=await api.SavedKey(p);
  if(file){
    picked=true;
    $('file').textContent=file+' · เปลี่ยนไฟล์';
  }
}
function openForm(p){
  if(busy)return;
  $('connect').reset();$('error').textContent='';$('file').textContent='เลือกไฟล์ Private Key';
  picked=false;draft=p||null;$('rememberKeyRow').hidden=false;
  $('dialogTitle').textContent=p?'เชื่อมต่อเซิร์ฟเวอร์':'เพิ่มเซิร์ฟเวอร์';
  $('target').disabled=false;$('confirmed').required=false;
  $('trust').hidden=true;$('remove').hidden=!p;$('rememberRow').hidden=!!p;
  $('next').textContent='ตรวจสอบ SSH';
  if(p){
    $('address').value=p.Target.Host;$('user').value=p.Target.User;$('port').value=p.Target.Port;
    showTrust(true);
  }
  $('dialog').showModal();
  if(p)run(()=>restoreKey(p),true);
}
function lock(value){
  busy=value;
  document.querySelectorAll('button').forEach(b=>b.disabled=value);
  $('next').textContent=value?'กำลังตรวจสอบ…':draft?'เชื่อมต่อ':'ตรวจสอบ SSH';
}
async function run(action,modal=false){
  if(busy)return;
  $('error').textContent='';notify();lock(true);
  try {
    if(!api)throw Error('เปิดไฟล์โปรแกรม BluPanel Desktop เพื่อใช้ SSH');
    await action();
  } catch(err) {
    if(modal)$('error').textContent=String(err.message||err);
    else notify('แสดงข้อมูลครั้งล่าสุด · '+String(err.message||err));
  } finally {lock(false);}
}
$('connect').onsubmit=e=>{
  e.preventDefault();
  run(async()=>{
    if(!draft){
      const t={Host:$('address').value.trim().toLowerCase(),User:$('user').value.trim(),Port:Number($('port').value)};
      const existing=profiles.find(p=>p.Target.Host===t.Host&&p.Target.Port===t.Port);
      $('target').disabled=true;
      let fp;
      try {fp=await api.Inspect(t);
        if(existing&&existing.Fingerprint!==fp)throw Error('ลายนิ้วมือของเครื่องนี้เปลี่ยนไป โปรดตรวจสอบกับผู้ดูแล');
      }catch(err){$('target').disabled=false;throw err;}
      draft={Target:t,Fingerprint:fp};
      showTrust(!!existing);
      const saved=profiles.find(p=>address(p.Target)===address(t));
      if(saved)await restoreKey(saved);
      return;
    }
    if(!picked)throw Error('กรุณาเลือกไฟล์ Private Key');
    const pass=$('pass').value;$('pass').value='';
    const remember=$('remember').checked;
    const rememberKey=remember && $('rememberKey').checked;
    data=await api.Connect(draft,pass,rememberKey);
    current={Target:draft.Target,Fingerprint:draft.Fingerprint,rememberKey};
    if(remember){
      profiles=profiles.filter(p=>address(p.Target)!==address(current.Target));
      profiles.unshift(current);save();
    }
    $('dialog').close();render();
    if(data.Warning)notify(data.Warning);
    if(remember&&!rememberKey){
      try {await api.ForgetKey(current);}catch(err){notify(String(err));}
    }
  },true);
};
$('remember').onchange=()=>{$('rememberKeyRow').hidden=!$('remember').checked;};
$('choose').onclick=()=>run(async()=>{
  const file=await api.ChooseKey(draft);
  if(file){picked=true;$('file').textContent=file;}
},true);
$('dialog').oncancel=e=>{if(busy)e.preventDefault();};
$('dialog').onclose=()=>{$('pass').value='';draft=null;};
$('cancel').onclick=()=>$('dialog').close();
$('add').onclick=()=>openForm();
$('refresh').onclick=()=>run(async()=>{data=await api.Refresh();render(false);});
async function disconnect(){
  await api?.Disconnect();
  current=null;data=sample;notify();render();
}
$('disconnect').onclick=$('demo').onclick=()=>run(disconnect);
$('remove').onclick=()=>run(async()=>{
  await api.ForgetKey(draft);
  if(current===draft)await disconnect();
  profiles=profiles.filter(p=>p!==draft);save();sidebar();$('dialog').close();
},true);
$('query').oninput=services;
for(const b of document.querySelectorAll('[data-state]'))b.onclick=()=>{filter=b.dataset.state;services();};
render();
