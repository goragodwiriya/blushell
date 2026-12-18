'use strict';
let running=false, showProcesses=false, generation=0, timer, pending=false;
let historyPoints=[], processes=null;

function setMode(){
  $('mode').textContent=!current?'ข้อมูลตัวอย่าง':data.TerminalOnly?'SSH · Terminal':running?'สด · SSH':'พักการอัปเดต';
  $('mode').classList.toggle('online',running);
  $('pause').textContent=running?'พัก':'เริ่ม';
  $('telemetry').hidden=$('pause').hidden=$('process').hidden=!current||!!data.TerminalOnly;
}
function stopLoop(){
  generation++;
  clearTimeout(timer);
  running=false;
  setMode();
}
function startLoop(reset=false){
  stopLoop();
  running=true;
  if(reset){
    historyPoints=[];
    processes=null;
    showProcesses=false;
    data.Receive=data.Transmit=null;
    drawTelemetry();
  }
  setMode();
  timer=setTimeout(()=>poll(generation),0);
}
async function poll(id,force=false){
  if(!running||id!==generation)return;
  if(pending||busy){
    timer=setTimeout(()=>poll(id,force),100);
    return;
  }
  pending=true;
  const start=performance.now();
  try{
    const v=await api.Tick(showProcesses && !$('dashboard').hidden,force);
    if(id!==generation)return;
    for(const field of ['CPU','Uptime','Memory','MemoryUsed','Swap','SwapUsed','Load']){
      if(v[field]!=null)data[field]=v[field];
    }
    data.Receive=v.Receive; data.Transmit=v.Transmit;
    if(v.Services){
      data.Systemd=v.Systemd; data.Services=v.Services;
      data.Disk=v.Disk;data.DiskUsed=v.DiskUsed;
      $('count').textContent=data.Systemd?data.Services.length:'–';
      if(!showProcesses)services();
    }
    if(v.Processes&&showProcesses){processes=v.Processes;services();}
    const now=performance.now();
    historyPoints=historyPoints.filter(p=>now-p.time<60000);
    historyPoints.push({time:now,cpu:data.CPU,ram:data.MemoryUsed*100/data.Memory});
    readings();drawTelemetry();
  }catch(err){
    if(id!==generation)return;
    stopLoop();
    notify('แสดงข้อมูลครั้งล่าสุด · '+String(err.message||err));
  }finally{
    pending=false;
    if(running&&id===generation){
      timer=setTimeout(()=>poll(id),Math.max(50,1000-(performance.now()-start)));
    }
  }
}
function drawTelemetry(){
  function rate(n){
    if(n==null)return '—';
    const i=Math.min(3,Math.floor(Math.log2(Math.max(n,1))/10));
    return (n/1024**i).toFixed(1)+' '+['B','KiB','MiB','GiB'][i]+'/s';
  }
  $('rx').textContent=rate(data.Receive);
  $('tx').textContent=rate(data.Transmit);
  $('swap').textContent=data.Swap==null?'—':data.Swap?usage(data.SwapUsed,data.Swap):'ไม่ได้เปิดใช้';
  $('load').textContent=data.Load?.join(' / ')||'—';
  const now=performance.now();
  for(const field of ['cpu','ram']){
    const points=historyPoints.map(p=>(600-(now-p.time)/100)+','+(100-p[field]));
    $(field+'Plot').setAttribute('points',points.join(' '));
  }
}
function tab(process){
  showProcesses=process;
  $('query').value='';
  $('query').placeholder=process?'ชื่อหรือ PID':'ค้นหาบริการ';
  $('query').setAttribute('aria-label',$('query').placeholder);
  $('units').classList.toggle('active',!process);
  $('process').classList.toggle('active',process);
  $('processNote').hidden=!process;
  document.querySelector('#dashboard .filters').hidden=process;
  const tr=document.querySelector('#dashboard thead tr');
  const titles=process?['ชื่อโปรเซส','PID','CPU %','RAM %']:['ชื่อบริการ','สถานะ','สถานะย่อย'];
  tr.replaceChildren(...titles.map(t=>element('th',t)));
  document.querySelector('#dashboard .scroll').scrollTop=0;
  services();
}
function processList(q,rows){
  for(const proc of processes||[]){
    if(!(proc.Name+' '+proc.PID).toLowerCase().includes(q))continue;
    const row=element('tr');
    const cell=element('td');
    cell.append(linkButton(proc.Name,()=>processActions(proc)));
    row.append(cell,...[proc.PID,proc.CPU,proc.Memory].map(x=>element('td',x)));
    rows.append(row);
  }
  $('empty').textContent=rows.children.length?'':processes===null?(running?'กำลังอ่านโปรเซส…':'กดเริ่มเพื่ออ่านโปรเซส'):'ไม่พบโปรเซส';
}
