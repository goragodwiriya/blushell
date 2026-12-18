'use strict';
// Port forwarding. Saved specs live in the profile (current.tunnels) and open
// after every login; Go owns the running tunnels and their counters.
let tunnelRows=[],tunnelGen=0,tunnelTimer=0;
const tunnelKinds={
  L:['Local','โปรแกรมบนเครื่องนี้เชื่อมต่อ 127.0.0.1:พอร์ตต้นทาง แล้วเซิร์ฟเวอร์ต่อไปยังปลายทาง ปลายทาง 127.0.0.1 หมายถึงตัวเซิร์ฟเวอร์เอง เช่น MariaDB ที่เปิดเฉพาะภายใน'],
  R:['Remote','โปรแกรมบนเซิร์ฟเวอร์เชื่อมต่อ 127.0.0.1:พอร์ตต้นทางของเซิร์ฟเวอร์ แล้วเครื่องนี้ต่อไปยังปลายทาง ปลายทาง 127.0.0.1 หมายถึงเครื่องนี้ ผู้ใช้อื่นบนเซิร์ฟเวอร์ก็เชื่อมต่อพอร์ตนี้ได้'],
  D:['SOCKS5','ตั้ง SOCKS5 proxy ในเบราว์เซอร์หรือโปรแกรมเป็นที่อยู่ที่แสดงในตาราง การเชื่อมต่อทั้งหมดจะออกจากเซิร์ฟเวอร์ และค้นหาชื่อโดเมนจากฝั่งเซิร์ฟเวอร์']
};
const tunnelPresets=[['MariaDB / MySQL',3306],['PostgreSQL',5432],['Redis',6379],['HTTP',80],['HTTPS',443]];
function sameSpec(a,b){return a.kind===b.kind&&a.listen===b.listen&&a.host===b.host&&a.port===b.port;}
function runningTunnels(){return tunnelRows.filter(r=>r.state?.Running).length;}
function tunnelSavable(){return !!current&&profiles.includes(current);}
// [where it listens, address, destination, who connects onwards]
function tunnelParts(spec,address){
  const here=address||'127.0.0.1:'+(spec.listen||'เลือกให้');
  const dest=(spec.host.includes(':')?'['+spec.host+']':spec.host)+':'+spec.port;
  if(spec.kind==='D')return ['SOCKS5 บนเครื่องนี้',here];
  if(spec.kind==='L')return ['เครื่องนี้',here,dest,'ผ่านเซิร์ฟเวอร์'];
  return ['เซิร์ฟเวอร์',here,dest,'ผ่านเครื่องนี้'];
}
function tunnelRoute(spec,address){
  const [where,here,dest,via]=tunnelParts(spec,address);
  return where+' '+here+(dest?' → '+dest+' '+via:'');
}
function routeCell(spec,address){
  const [where,here,dest,via]=tunnelParts(spec,address),cell=element('td',null,'tunnelRoute');
  cell.append(element('div',null),element('div',null));
  cell.firstChild.append(element('span',where+' ','muted'),element('span',here,'tunnelAddress'));
  if(dest)cell.lastChild.append(element('span','→ ','muted'),element('span',dest,'tunnelAddress'),element('span',' '+via,'muted'));
  return cell;
}
function lines(...text){
  const cell=element('td');
  for(const t of text)cell.append(element('div',t));
  return cell;
}
function readTunnelForm(){
  const kind=$('tunnelKind').value,dynamic=kind==='D';
  const spec={kind,listen:Number($('tunnelListen').value||0),host:dynamic?'':$('tunnelHost').value.trim(),port:dynamic?0:Number($('tunnelPort').value||0)};
  if(!dynamic&&!spec.host)throw Error('ระบุปลายทาง');
  if(!dynamic&&!spec.port)throw Error('ระบุพอร์ตปลายทาง');
  return spec;
}
async function startTunnel(row){
  const gen=tunnelGen;
  try{
    // A tunnel that stopped with its link is still listed in Go until removed.
    if(row.id!=null)await api.StopTunnel(row.id).catch(()=>{});
    const s=await api.StartTunnel(row.spec);
    if(gen!==tunnelGen)return;
    row.id=s.ID;row.state=s;row.error='';
  }catch(err){
    if(gen!==tunnelGen)return;
    row.id=null;row.state=null;row.error=String(err?.message||err);
    throw err;
  }finally{
    if(gen===tunnelGen){renderTunnels();pollTunnels();}
  }
}
// Runs in the background after login and never holds the interface.
async function openSavedTunnels(){
  const gen=tunnelGen;
  tunnelRows=(current?.tunnels||[]).map(spec=>({spec,saved:true,id:null,state:null,error:''}));
  renderTunnels();
  let failed=0;
  for(const row of tunnelRows){
    if(gen!==tunnelGen)return;
    try{await startTunnel(row);}catch{failed++;}
  }
  if(failed&&gen===tunnelGen)notify('เปิด Port forwarding ที่บันทึกไว้ไม่ได้ '+failed+' รายการ ดูรายละเอียดที่แท็บส่งต่อพอร์ต');
}
async function refreshTunnels(){
  clearTimeout(tunnelTimer);
  if(!current||!tunnelRows.some(r=>r.id!=null)){renderTunnels();return;}
  const gen=tunnelGen;
  try{
    const list=await api.Tunnels()||[];
    if(gen!==tunnelGen)return;
    for(const row of tunnelRows){
      if(row.id==null)continue;
      row.state=list.find(s=>s.ID===row.id)||null;
      if(!row.state)row.id=null;
    }
  }catch{}
  if(gen!==tunnelGen)return;
  renderTunnels();
  pollTunnels();
}
function pollTunnels(){
  clearTimeout(tunnelTimer);
  if(activePage==='tunnelPage'&&current&&tunnelRows.some(r=>r.id!=null)&&!document.hidden)tunnelTimer=setTimeout(refreshTunnels,2000);
}
async function copyTunnel(address){
  try{
    if(window.runtime?.ClipboardSetText)await window.runtime.ClipboardSetText(address);
    else await navigator.clipboard.writeText(address);
    notify('คัดลอก '+address+' แล้ว');
  }catch{notify('คัดลอกไม่ได้ · ที่อยู่คือ '+address);}
}
function removeTunnel(row){
  run(async()=>{
    if(row.saved&&!await ask('ลบ Port forwarding',tunnelRoute(row.spec,row.state?.Address)+' · เอาออกจากโปรไฟล์ของเครื่องนี้ด้วย','ลบ'))return;
    if(row.id!=null)await api.StopTunnel(row.id).catch(()=>{});
    tunnelRows=tunnelRows.filter(r=>r!==row);
    if(row.saved&&current){
      const before=current.tunnels;
      current.tunnels=(before||[]).filter(s=>!sameSpec(s,row.spec));
      try{await api.SaveProfiles(profiles);}catch(e){current.tunnels=before;throw e;}
    }
    renderTunnels();
  });
}
function renderTunnels(){
  const running=runningTunnels();
  $('tunnelCount').textContent=running?String(running):'';
  const savable=tunnelSavable();
  $('tunnelSave').disabled=!savable;
  if(!savable)$('tunnelSave').checked=false;
  $('tunnelSaveLabel').textContent=savable?'จำในโปรไฟล์ และเปิดให้ทุกครั้งที่เชื่อมต่อเครื่องนี้':'จำในโปรไฟล์ได้เมื่อบันทึกเครื่องนี้ไว้ในรายการ';
  const table=$('tunnelTable');
  table.replaceChildren();
  if(!tunnelRows.length){
    $('tunnelNote').textContent=current?'ยังไม่มี Port forwarding · เลือกชนิดและพอร์ตด้านบน แล้วกดเปิด':'เชื่อมต่อเซิร์ฟเวอร์ก่อนเปิด Port forwarding';
    return;
  }
  $('tunnelNote').textContent='';
  const head=element('tr');
  for(const h of ['ชนิด','เส้นทาง','สถานะ','การเชื่อมต่อ','ข้อมูล',''])head.append(element('th',h));
  table.append(head);
  for(const row of tunnelRows){
    const s=row.state,tr=element('tr');
    const kind=element('td',tunnelKinds[row.spec.kind][0]);
    if(row.saved)kind.append(element('small','บันทึกในโปรไฟล์','muted'));
    const route=routeCell(row.spec,s?.Address);
    const status=element('td');
    status.append(element('span',s?.Running?'เปิดอยู่':s?'หยุดแล้ว':row.error?'เปิดไม่ได้':'ยังไม่เปิด',s?.Running?'badge active':s||row.error?'badge failed':'badge'));
    const problem=s?.Error||row.error;
    if(problem)status.append(element('div',problem,'tunnelError'));
    const conns=s?lines('ใช้งาน '+s.Active,'รวม '+s.Total+' ครั้ง'):lines('—');
    const bytes=s?lines('ส่ง '+logSize(s.Sent),'รับ '+logSize(s.Received)):lines('—');
    conns.className=bytes.className='tunnelNumbers';
    const actions=element('td',null,'tunnelActions');
    if(s?.Running){
      actions.append(linkButton('คัดลอกที่อยู่',()=>copyTunnel(s.Address)));
      actions.append(linkButton('หยุด',()=>run(async()=>{await api.StopTunnel(row.id);row.id=null;row.state=null;row.error='';renderTunnels();})));
    }else actions.append(linkButton('เปิด',()=>run(()=>startTunnel(row))));
    actions.append(linkButton('ลบ',()=>removeTunnel(row)));
    tr.append(kind,route,status,conns,bytes,actions);
    table.append(tr);
  }
}
function syncTunnelForm(){
  const kind=$('tunnelKind').value,dynamic=kind==='D';
  $('tunnelHostRow').hidden=$('tunnelPortRow').hidden=$('tunnelPresets').hidden=dynamic;
  $('tunnelHint').textContent=tunnelKinds[kind][1];
}
function resetTunnels(){
  tunnelGen++;
  clearTimeout(tunnelTimer);
  tunnelRows=[];
  renderTunnels();
}
function wireTunnels(){
  $('tunnelTab').onclick=()=>{if(needServer())page('tunnelPage');};
  $('tunnelKind').onchange=syncTunnelForm;
  $('tunnelPresets').append(element('span','ใช้บ่อย','muted'));
  for(const [label,port] of tunnelPresets){
    const b=linkButton(label+' '+port,()=>{
      $('tunnelKind').value='L';$('tunnelHost').value='127.0.0.1';$('tunnelPort').value=port;
      syncTunnelForm();$('tunnelListen').focus();
    });
    $('tunnelPresets').append(b);
  }
  $('tunnelForm').onsubmit=e=>{
    e.preventDefault();
    run(async()=>{
      if(!needServer())return;
      const spec=readTunnelForm();
      if(tunnelRows.some(r=>sameSpec(r.spec,spec)))throw Error('มีรายการนี้อยู่แล้วในตาราง');
      const saved=$('tunnelSave').checked&&tunnelSavable();
      const row={spec,saved,id:null,state:null,error:''};
      tunnelRows.push(row);
      try{await startTunnel(row);}catch(err){tunnelRows=tunnelRows.filter(r=>r!==row);renderTunnels();throw err;}
      $('tunnelListen').value='';
      if(saved){
        const before=current.tunnels;
        current.tunnels=[...(before||[]),spec];
        try{await api.SaveProfiles(profiles);}
        catch{current.tunnels=before;row.saved=false;renderTunnels();notify('เปิดแล้ว แต่บันทึกลงโปรไฟล์ไม่ได้');}
      }
    });
  };
  document.addEventListener('visibilitychange',()=>{if(!document.hidden&&activePage==='tunnelPage')refreshTunnels();});
  syncTunnelForm();
  renderTunnels();
}
