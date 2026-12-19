'use strict';
// Background transfer queue (transfers.go) and the SFTP page's selection.
// Go owns the batches; this page polls them while any is unfinished.
let transferList=[],transferTimer=0,transferGen=0;
const picks=new Set(),openErrors=new Set();
function activeTransfers(){return transferList.filter(b=>b.State==='queued'||b.State==='running').length;}
// Overwrite applies to one action only, then the safe choice returns.
function takeOverwrite(){
  const overwrite=$('conflict').value==='overwrite';
  $('conflict').value='skip';
  $('conflict').classList.remove('danger');
  return overwrite;
}
function queued(what){
  notify('เพิ่มในคิวโอนไฟล์แล้ว · '+what);
  refreshTransfers();
}
function clearPicks(){
  picks.clear();
  for(const box of document.querySelectorAll('#fileRows .pick input')){box.checked=false;box.closest('tr').classList.remove('picked');}
  syncPicks();
}
function pickBox(name,row){
  const box=element('input');
  box.type='checkbox';box.checked=picks.has(name);box.setAttribute('aria-label','เลือก '+name);
  row.classList.toggle('picked',box.checked);
  box.onchange=()=>{
    if(box.checked)picks.add(name);else picks.delete(name);
    row.classList.toggle('picked',box.checked);
    syncPicks();
  };
  return box;
}
function syncPicks(){
  const n=picks.size;
  $('downloadSelected').hidden=$('clearSelection').hidden=!n;
  $('downloadSelected').textContent='ดาวน์โหลดที่เลือก ('+n.toLocaleString()+')';
  const boxes=[...document.querySelectorAll('#fileRows .pick input')];
  $('selectAll').checked=!!boxes.length&&boxes.every(b=>b.checked);
  $('selectAll').indeterminate=!$('selectAll').checked&&boxes.some(b=>b.checked);
}
function rateText(bytes,ms){
  return ms>500?logSize(bytes/(ms/1000))+'/s':'';
}
function etaText(seconds){
  if(!isFinite(seconds)||seconds<1)return '';
  if(seconds<90)return 'เหลือราว '+Math.ceil(seconds)+' วินาที';
  if(seconds<5400)return 'เหลือราว '+Math.ceil(seconds/60)+' นาที';
  return 'เหลือราว '+(seconds/3600).toFixed(1)+' ชั่วโมง';
}
function transferRow(b){
  const row=element('div',null,'transferRow '+b.State);
  const head=element('div',null,'transferTitle');
  head.append(element('span',b.Upload?'↑':'↓','transferDir'),element('b',b.Label),
    element('span',(b.Upload?'ไปยัง ':'จาก ')+(b.Upload?b.To:b.From)+(b.Upload?'':' → '+b.To),'muted transferPath'));
  if(b.Overwrite)head.append(element('span','เขียนทับ','transferFlag'));
  const status={queued:'รอคิว',running:b.Upload?'กำลังอัปโหลด':'กำลังดาวน์โหลด',done:'เสร็จ',failed:'จบแล้ว มีรายการล้มเหลว',canceled:'ยกเลิกแล้ว'}[b.State]||b.State;
  head.append(element('span',status,'transferState'));
  if(b.State==='queued'||b.State==='running'){
    const stop=linkButton('ยกเลิก',async()=>{
      try{await api.CancelTransfer(b.ID);}catch(err){notify(String(err?.message||err));}
      refreshTransfers();
    });
    head.append(stop);
  }
  const percent=b.Bytes?Math.min(100,b.Done/b.Bytes*100):b.Files?b.Finished/b.Files*100:b.State==='done'?100:0;
  const bar=element('div',null,'transferProgress'),fill=element('span');
  fill.style.width=percent.toFixed(1)+'%';
  bar.append(fill);
  bar.setAttribute('role','progressbar');bar.setAttribute('aria-valuenow',Math.round(percent));
  const elapsed=b.Started?((b.Ended||Date.now())-b.Started):0;
  const speed=rateText(b.Moved,elapsed);
  const facts=[Math.floor(percent)+'%',logSize(b.Done)+' / '+logSize(b.Bytes),'ไฟล์ '+b.Finished.toLocaleString()+'/'+b.Files.toLocaleString()];
  if(speed)facts.push(speed);
  if(b.State==='running'&&b.Moved&&elapsed>1000)facts.push(etaText((b.Bytes-b.Done)/(b.Moved/(elapsed/1000))));
  if(b.Skipped)facts.push('ข้าม '+b.Skipped.toLocaleString());
  if(b.Failed)facts.push('ล้มเหลว '+b.Failed.toLocaleString());
  row.append(head,bar,element('div',facts.join(' · '),'transferFacts'));
  if(b.Current)row.append(element('div',b.Current,'transferCurrent'));
  if(b.Errors?.length){
    const details=element('details',null,'transferErrors');
    details.open=openErrors.has(b.ID);
    details.ontoggle=()=>{if(details.open)openErrors.add(b.ID);else openErrors.delete(b.ID);};
    details.append(element('summary','รายละเอียด '+b.Errors.length+' รายการ'));
    const list=element('ul');
    for(const e of b.Errors)list.append(element('li',e));
    details.append(list);
    row.append(details);
  }
  return row;
}
function renderTransfers(){
  const active=activeTransfers();
  $('transferCount').textContent=active?String(active):'';
  $('transferPanel').hidden=!transferList.length;
  $('clearTransfers').hidden=transferList.length===active;
  $('transferSummary').textContent=active?'กำลังทำ '+active+' งาน':'';
  $('transferList').replaceChildren(...[...transferList].reverse().map(transferRow));
}
// An upload into the folder on screen shows its files once it ends.
function afterTransfers(before){
  const ended=transferList.filter(b=>b.Upload&&!['queued','running'].includes(b.State)&&['queued','running'].includes(before.get(b.ID)));
  if(!ended.length||activePage!=='filePage'||busy||!folderPath)return;
  if(!ended.some(b=>folderPath===b.To||folderPath.startsWith(b.To.replace(/\/$/,'')+'/')))return;
  const pane=document.querySelector('.fileTable'),top=pane.scrollTop;
  api.Files(folderPath,asRoot()).then(folder=>{
    if(activePage!=='filePage'||folder.Path!==folderPath)return;
    renderFolder(folder);pane.scrollTop=top;
  }).catch(()=>{});
}
async function refreshTransfers(){
  clearTimeout(transferTimer);
  if(!current||!api)return;
  const gen=transferGen;
  try{
    const list=await api.Transfers()||[];
    if(gen!==transferGen)return;
    const before=new Map(transferList.map(b=>[b.ID,b.State]));
    transferList=list;
    renderTransfers();
    afterTransfers(before);
  }catch{}
  if(gen===transferGen&&activeTransfers())transferTimer=setTimeout(refreshTransfers,document.hidden?5000:1000);
}
function resetTransfers(){
  transferGen++;
  clearTimeout(transferTimer);
  transferList=[];openErrors.clear();
  $('conflict').value='skip';
  $('conflict').classList.remove('danger');
  renderTransfers();
}
// Go keeps the dropped paths; the page only learns the names and confirms.
async function onFileDrop(drop){
  if(busy||document.querySelector('dialog[open]'))return;
  if(!current){notify('เชื่อมต่อเซิร์ฟเวอร์ก่อน แล้วลากไฟล์มาวางในหน้าไฟล์ SFTP');return;}
  if(activePage!=='filePage'||!folderPath){notify('เปิดหน้าไฟล์ SFTP ที่โฟลเดอร์ปลายทาง แล้วลากไฟล์มาวางอีกครั้ง');return;}
  const overwrite=$('conflict').value==='overwrite';
  const names=drop.Names.join(', ')+(drop.Count>drop.Names.length?' และอีก '+(drop.Count-drop.Names.length)+' รายการ':'');
  if(!await ask('อัปโหลด '+drop.Count+' รายการ',names+' → '+folderPath+(overwrite?' · ชื่อซ้ำจะถูกเขียนทับ':' · ชื่อซ้ำจะข้าม'),'อัปโหลด'))return;
  run(async()=>{
    const n=await api.UploadDropped(drop.ID,folderPath,takeOverwrite());
    if(n)queued(drop.Count===1?drop.Names[0]:drop.Count+' รายการ');
  });
}
function wireTransfers(){
  $('upload').onclick=()=>run(async()=>{
    if(!needServer())return;
    const n=await api.UploadFiles(folderPath,takeOverwrite());
    if(n)queued(n+' ไฟล์ไปยัง '+folderPath);
  });
  $('uploadFolder').onclick=()=>run(async()=>{
    if(!needServer())return;
    const n=await api.UploadFolder(folderPath,takeOverwrite());
    if(n)queued(n.toLocaleString()+' ไฟล์ไปยัง '+folderPath);
  });
  $('downloadSelected').onclick=()=>run(async()=>{
    const names=[...picks];
    const n=await api.DownloadSelected(folderPath,names,takeOverwrite());
    if(n){clearPicks();queued(n+' รายการจาก '+folderPath);}
  });
  $('clearSelection').onclick=clearPicks;
  $('selectAll').onchange=()=>{
    for(const box of document.querySelectorAll('#fileRows .pick input')){
      if(box.checked!==$('selectAll').checked){box.checked=$('selectAll').checked;box.onchange();}
    }
    syncPicks();
  };
  $('clearTransfers').onclick=async()=>{
    try{await api.ClearTransfers();}catch{}
    openErrors.clear();
    refreshTransfers();
  };
  $('conflict').onchange=()=>$('conflict').classList.toggle('danger',$('conflict').value==='overwrite');
  window.runtime?.EventsOn?.('blu:drop',onFileDrop);
  document.addEventListener('visibilitychange',()=>{if(!document.hidden&&activeTransfers())refreshTransfers();});
  renderTransfers();
}
