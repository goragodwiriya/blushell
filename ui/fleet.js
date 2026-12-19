'use strict';
// This modal borrows the main dashboard's readings. Each additional machine
// gets an independent timer and SSH session only after explicit confirmation.
let mainReadingTime=null,mainWatch=null,watchChoice=null,watchSequence=0;
const watches=new Map();
let closingFleet=false;
const endpoint=p=>JSON.stringify([p.Target.Host.toLowerCase(),p.Target.Port]);
function watchCard(profile,primary=false){
  const root=element('section',null,'watchCard');
  const head=element('div',null,'watchHead'),title=element('div');
  title.title=address(profile.Target);
  title.append(element('strong',profile.Target.Host),element('small',profile.Target.User+' · SSH '+profile.Target.Port));
  const state=element('span',null,'watchState');
  head.append(title,state);
  if(!primary){
    const stop=element('button','หยุด');
    stop.onclick=()=>stopWatch(profile);
    head.append(stop);
  }
  const bars=element('div',null,'watchBars'),rates=element('div',null,'watchRates');
  const meters=['CPU','RAM','ดิสก์ /'].map(label=>{
    const box=element('div'),value=element('b'),track=element('i'),fill=element('em');
    track.append(fill);
    box.append(value,element('span',label),track);
    bars.append(box);
    return n=>{
      value.textContent=Number.isFinite(n)?n.toFixed(1)+'%':'—';
      fill.style.width=(Number.isFinite(n)?Math.min(100,Math.max(0,n)):0)+'%';
    };
  });
  const readings=['อ่านดิสก์','เขียนดิสก์','รับข้อมูล','ส่งข้อมูล'].map(label=>{
    const box=element('div'),value=element('b');
    box.append(element('span',label),value);
    rates.append(box);
    return value;
  });
  const line=element('div',null,'watchLine'),services=element('span'),stamp=element('span');
  line.append(services,stamp);
  const error=element('div',null,'watchAlert');
  root.append(head,bars,rates,line,error);
  $('fleetCards').append(root);
  function draw(v,at,status,message=''){
    root.classList.toggle('live',status==='สด');
    root.classList.toggle('failed',!!message);
    state.textContent=(primary?'หลัก · ':'')+status;
    meters[0](v.CPU);
    meters[1](v.Memory?100*v.MemoryUsed/v.Memory:null);
    meters[2](v.Disk?100*v.DiskUsed/v.Disk:null);
    readings[0].textContent=rate(v.DiskIO?.Read);
    readings[1].textContent=rate(v.DiskIO?.Write);
    readings[2].textContent=rate(v.Receive);
    readings[3].textContent=rate(v.Transmit);
    const failed=v.Systemd?v.Services?.filter(s=>s.State==='failed'):null;
    services.textContent=failed?'บริการขัดข้อง '+failed.length:'บริการ · ไม่มีข้อมูล';
    services.title=failed?.map(s=>s.Name).join(', ')||'';
    services.classList.toggle('watchAlert',!!failed?.length);
    stamp.textContent=at?'ล่าสุด '+at.toLocaleTimeString('th-TH'):'รอข้อมูล';
    error.textContent=message;
  }
  return {profile,root,draw,values:{},at:null};
}
function updateFleetMain(){
  if(mainWatch)mainWatch.draw(data,mainReadingTime,running?'สด':mainReadError?'หยุดแล้ว':'พัก',mainReadError);
}
function watchCount(){
  return [...watches.values()].filter(w=>w.id).length;
}
function renderWatchList(){
  const count=watchCount();
  $('fleetCount').textContent='เครื่องเสริม '+count+' / 3';
  $('fleetStop').disabled=!watches.size;
  $('fleetList').replaceChildren();
  const query=$('fleetSearch').value.trim().toLowerCase();
  for(const p of profiles){
    const addr=address(p.Target);
    // Imported servers are pinned by their first login, not by a watch.
    if(!p.Fingerprint||!addr.toLowerCase().includes(query))continue;
    const primary=mainWatch&&endpoint(p)===endpoint(mainWatch.profile);
    const watch=watches.get(endpoint(p));
    const row=element('div',null,'watchTarget'),name=element('div');
    name.append(element('strong',p.Target.Host),element('small',addr));
    const b=element('button',primary?'เครื่องหลัก':watch?.id?'ติดตามอยู่':watch?'ลองอีกครั้ง':'ติดตาม');
    b.disabled=closingFleet||!!primary||!!watch?.id||count>=3;
    if(!b.disabled)b.classList.add('primary');
    b.onclick=()=>chooseWatch(p);
    row.append(name,b);
    $('fleetList').append(row);
  }
  if(!$('fleetList').childElementCount){
    $('fleetList').append(element('p',profiles.length?'ไม่พบโปรไฟล์ที่ค้นหา':'กดกลับ แล้วเลือก “เพิ่มเซิร์ฟเวอร์” และบันทึกโปรไฟล์ก่อนติดตาม'));
  }
}
function chooseWatch(p){
  watchChoice=p;
  $('watchAddress').textContent=address(p.Target);
  $('watchPin').textContent=p.Fingerprint;
  $('watchMethod').value=p.passwordLogin?'password':'key';
  $('watchMethod').onchange();
  $('watchDialog').showModal();
  if(p.passwordLogin)$('watchPassword').focus();
}
function dismissWatch(){
  $('watchPassword').value=$('watchPassphrase').value='';
  watchChoice=null;
  $('watchDialog').close();
}
function watching(w){
  return watches.get(endpoint(w.profile))===w;
}
async function beginWatch(p,password,passphrase){
  const key=endpoint(p);
  if(closingFleet||watchCount()>=3||watches.get(key)?.id||!$('fleetDialog').open)return;
  watches.get(key)?.root.remove();
  const w=watchCard(p),id=++watchSequence;
  w.id=id;
  watches.set(key,w);
  w.draw(w.values,null,'กำลังเชื่อมต่อ');
  renderWatchList();
  w.root.scrollIntoView({block:'nearest'});
  try{
    const started=await api.StartWatch(id,p,password,passphrase);
    if(!watching(w)){
      if(started)await api.StopWatch(id);
      return;
    }
    if(!started){stopWatch(p);return;}
    pollWatch(w);
  }catch(err){watchFailure(w,err);}
}
function watchFailure(w,err){
  if(!watching(w))return;
  w.id=null;
  w.draw(w.values,w.at,'หยุดแล้ว',String(err.message||err));
  w.root.querySelector('button').textContent='เอาออก';
  renderWatchList();
}
async function pollWatch(w){
  if(!watching(w)||!w.id)return;
  try{
    const v=await api.WatchTick(w.id);
    if(!watching(w))return;
    // Disk capacity and services arrive only in the less frequent full frame.
    const old=w.values;
    w.values=v.Services==null?{...v,Services:old.Services,Systemd:old.Systemd,Disk:old.Disk,DiskUsed:old.DiskUsed}:v;
    w.at=new Date();
    w.draw(w.values,w.at,'สด');
    w.timer=setTimeout(()=>pollWatch(w),5000);
  }catch(err){watchFailure(w,err);}
}
async function stopWatch(p){
  const w=watches.get(endpoint(p));
  if(!w)return;
  watches.delete(endpoint(p));
  clearTimeout(w.timer);
  w.root.remove();
  renderWatchList();
  if(w.id){
    try{await api.StopWatch(w.id);}
    catch(err){$('fleetMessage').textContent=String(err.message||err);}
  }
}
async function stopFleet(exit){
  if(closingFleet)return;
  closingFleet=true;
  $('fleetBack').disabled=true;
  for(const w of watches.values()){
    clearTimeout(w.timer);
    w.root.remove();
  }
  watches.clear();
  renderWatchList();
  try{
    await api.StopWatches();
    if(exit){
      mainWatch=null;
      $('fleetCards').replaceChildren();
      $('fleetList').replaceChildren();
      $('fleetDialog').close();
    }
  }catch(err){$('fleetMessage').textContent=String(err.message||err);}
  finally{
    closingFleet=false;
    $('fleetBack').disabled=false;
    if($('fleetDialog').open)renderWatchList();
  }
}
function wireFleet(){
  $('openFleet').onclick=()=>{
    if(busy||!api)return;
    $('fleetMessage').textContent='';
    $('fleetSearch').value='';
    if(current&&!data.TerminalOnly){
      mainWatch=watchCard(current,true);
      updateFleetMain();
    }
    renderWatchList();
    $('fleetDialog').showModal();
    wakeLoop();
    $('fleetScroll').scrollTop=0;
  };
  $('fleetSearch').oninput=renderWatchList;
  $('fleetBack').onclick=()=>stopFleet(true);
  $('fleetStop').onclick=()=>stopFleet(false);
  $('fleetDialog').oncancel=e=>{e.preventDefault();stopFleet(true);};
  $('watchDialog').oncancel=e=>{e.preventDefault();dismissWatch();};
  $('watchBack').onclick=dismissWatch;
  $('watchMethod').onchange=()=>{
    const key=$('watchMethod').value==='key';
    $('watchPasswordRow').hidden=key;
    $('watchPassphraseRow').hidden=!key;
    $('watchPassword').required=!key;
    $('watchPassword').value=$('watchPassphrase').value='';
    $('watchConnect').textContent=key?'เลือกกุญแจและเชื่อมต่อ':'เริ่มติดตาม';
  };
  $('watchForm').onsubmit=e=>{
    e.preventDefault();
    const key=$('watchMethod').value==='key';
    const p=watchChoice,password=key?'':$('watchPassword').value,passphrase=key?$('watchPassphrase').value:'';
    dismissWatch();
    beginWatch(p,password,passphrase);
  };
}
