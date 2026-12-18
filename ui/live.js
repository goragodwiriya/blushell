'use strict';
let mainReadError='';
let running=false, showProcesses=false, generation=0, timer, pending=false;
let historyPoints=[], processes=null;

function setMode(){
  updateFleetMain();
  $('mode').textContent=!current?'ข้อมูลตัวอย่าง':data.TerminalOnly?'SSH · Terminal':running?'สด · SSH':'พักการอัปเดต';
  $('mode').classList.toggle('online',running);
  $('pause').textContent=running?'พัก':'เริ่ม';
  $('telemetry').hidden=!!data.TerminalOnly;
  $('pause').hidden=$('process').hidden=!current||!!data.TerminalOnly;
}
function stopLoop(message=''){
  mainReadError=message;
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
    data.Receive=data.Transmit=data.DiskIO=null;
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
    const v=await api.Tick(showProcesses && !$('dashboard').hidden && !$('fleetDialog').open,force);
    if(id!==generation)return;
    for(const field of ['CPU','Uptime','Memory','MemoryUsed','Swap','SwapUsed','Load']){
      if(v[field]!=null)data[field]=v[field];
    }
    data.Receive=v.Receive; data.Transmit=v.Transmit; data.DiskIO=v.DiskIO;
    if(v.Services){
      data.Systemd=v.Systemd; data.Services=v.Services;
      data.Disk=v.Disk;data.DiskUsed=v.DiskUsed;
      $('count').textContent=data.Systemd?data.Services.length:'–';
      if(!showProcesses)services();
    }
    if(v.Processes&&showProcesses){processes=v.Processes;services();}
    const now=performance.now();
    historyPoints=historyPoints.filter(p=>now-p.time<60000);
    historyPoints.push({time:now,cpu:data.CPU,ram:data.MemoryUsed*100/data.Memory,read:v.DiskIO?.Read,write:v.DiskIO?.Write});
    readings();drawTelemetry();
  }catch(err){
    if(id!==generation)return;
    stopLoop(String(err.message||err));
    notify('แสดงข้อมูลครั้งล่าสุด · '+mainReadError);
  }finally{
    pending=false;
    if(running&&id===generation){
      timer=setTimeout(()=>poll(id),Math.max(50,1000-(performance.now()-start)));
    }
  }
}
// The demo has its own fixed 60-second window, never mixed with SSH data.
function demoTelemetry(){
  const now=performance.now();
  historyPoints=Array.from({length:61},(_,i)=>({
    time:now-(60-i)*1000,cpu:24+8*Math.sin(i/3)+4*Math.cos(i*2),ram:54+i/20+Math.sin(i/5),
    read:1048576*(.6+.5*Math.cos(i/2)+(i%15<4?3+Math.sin(i):0)),
    write:1048576*(.18+.15*Math.sin(i)+(i%11<3?1.2+.4*Math.cos(i):0))
  }));
  const last=historyPoints.at(-1);
  data.DiskIO={Read:last.read,Write:last.write,Busy:17.2,Device:'nvme0n1'};
  data.Receive=351232;data.Transmit=128000;data.Load=['0.52','0.38','0.41'];data.Swap=2097152;data.SwapUsed=65536;
  drawTelemetry();
}
function rate(n){
  if(n==null)return '—';
  const i=Math.min(3,Math.floor(Math.log2(Math.max(n,1))/10));
  return (n/1024**i).toFixed(1)+' '+['B','KiB','MiB','GiB'][i]+'/s';
}
function drawTelemetry(){
  $('rx').textContent=rate(data.Receive);
  $('tx').textContent=rate(data.Transmit);
  $('swap').textContent=data.Swap==null?'—':data.Swap?usage(data.SwapUsed,data.Swap):'ไม่ได้เปิดใช้';
  $('load').textContent=data.Load?.join(' / ')||'—';
  const now=performance.now();
  const io=data.DiskIO;
  $('readRate').textContent=rate(io?.Read);
  $('writeRate').textContent=rate(io?.Write);
  const active=!!io&&(io.Read>0||io.Write>0||io.Busy>0);
  $('diskBusy').classList.toggle('active',active);
  $('diskBusy').textContent=!io?'รอข้อมูลดิสก์':active?
    (io.Device?io.Device+' · '+io.Busy.toFixed(1)+'% ของเวลา':'กำลังอ่านเขียน'):'ว่าง · 0%';
  const peak=Math.max(0,...historyPoints.map(p=>Math.max(p.read||0,p.write||0)));
  const scale=2**Math.ceil(Math.log2(Math.max(1024,peak)));
  $('diskScale').textContent=io||peak?'สเกล 0 – '+rate(scale):'—';
  for(const field of ['read','write']){
    let path='',prev;
    for(const p of historyPoints){
      if(!Number.isFinite(p[field])){prev=null;continue;}
      const x=600-(now-p.time)/100,y=98-96*p[field]/scale;
      const move=prev==null||p.time-prev>3500;
      path+=(move?'M':'L')+x.toFixed(1)+' '+y.toFixed(2)+(move?'h0.5':'');
      prev=p.time;
    }
    $(field+'Plot').setAttribute('d',path);
  }
  for(const field of ['cpu','ram']){
    const points=historyPoints.map(p=>(600-(now-p.time)/100)+','+(100-p[field]));
    $(field+'Plot').setAttribute('points',points.join(' '));
  }
}
function tab(process,query=''){
  showProcesses=process;
  $('query').value=query;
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
