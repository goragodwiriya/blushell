'use strict';
// Read-only log viewer. Lines live in memory for the current host only.
const logLimit=5000,logLevels=['EMERG','ALERT','CRIT','ERR','WARN','NOTICE','INFO','DEBUG'];
const logRank={err:3,warning:4,notice:5,info:6};
let logEntries=[],logPending='',logUsed=null,logCursor='',logOffset=0,logInode='',logEnded=false;
let logPartial=false,logWarning='',logReadAt=null,logFilesLoaded=false;
let following=false,followTimer=null,followGen=0,logGen=0;

function logTime(us){
  const d=new Date(us/1000),p=n=>String(n).padStart(2,'0');
  return d.getFullYear()+'-'+p(d.getMonth()+1)+'-'+p(d.getDate())+' '+p(d.getHours())+':'+p(d.getMinutes())+':'+p(d.getSeconds());
}
function logSize(n){
  const i=Math.min(3,Math.floor(Math.log2(Math.max(n,1))/10));
  return (n/1024**i).toFixed(i?1:0)+' '+['B','KiB','MiB','GiB'][i];
}
function syncLogControls(){
  const source=$('logSource').value;
  $('logUnitRow').hidden=source!=='journal';
  $('logFileRow').hidden=$('logFiles').hidden=source!=='file';
  $('logSinceRow').hidden=source==='file';
}
function logControls(){
  const source=$('logSource').value;
  let unit=source==='journal'?$('logUnit').value.trim():'';
  if(unit&&!/\.(service|socket|timer|mount|scope|path|target)$/.test(unit))unit+='.service';
  return {Source:source,Unit:unit,Path:source==='file'?$('logFile').value:'',
    Since:source==='file'?'':$('logSince').value,Priority:source==='file'?'':$('logLevel').value,
    Lines:Number($('logLines').value),Sudo:$('logSudo').checked,Cursor:'',Offset:0,Inode:''};
}
function logLabel(q=logUsed){
  if(!q)return '';
  if(q.Source==='file')return q.Path;
  return q.Source==='kernel'?'Kernel':q.Unit?'Journal · '+q.Unit:'Journal ทั้งระบบ';
}
// Journal levels are filtered by journalctl. File levels are guessed from
// keywords, so the same choice filters them here instead.
function logMax(){
  return logUsed?.Source==='file'&&$('logLevel').value?logRank[$('logLevel').value]:null;
}
function logVisible(e,q,max){
  if(e.marker)return true;
  if(max!=null&&!(e.Level>=0&&e.Level<=max))return false;
  return !q||!$('logOnly').checked||(e.Text+' '+(e.Source||'')).toLowerCase().includes(q);
}
function highlight(node,text,q){
  if(!q){node.textContent=text;return 0;}
  const lower=text.toLowerCase();
  let at=0,found=0,i;
  while((i=lower.indexOf(q,at))>=0){
    if(i>at)node.append(text.slice(at,i));
    node.append(element('mark',text.slice(i,i+q.length)));
    at=i+q.length;found++;
  }
  if(at<text.length)node.append(text.slice(at));
  return found;
}
function logRow(e,q){
  const row=element('div',null,'logLine');
  if(e.marker){row.classList.add('marker');row.textContent='— '+e.marker+' —';return row;}
  if(e.Level>=0)row.classList.add('lv'+e.Level);
  if(e.Time){
    row.append(element('time',logTime(e.Time)));
    row.append(element('b',e.Level>=0?logLevels[e.Level]:'—','lvl'));
  }
  if(e.Source)row.append(element('span',e.Source,'src'));
  const text=element('span',null,'msg');
  if(highlight(text,e.Text,q))row.classList.add('hit');
  row.append(text);
  return row;
}
function pendingRow(){
  const row=element('div',null,'logLine pending');
  row.append(element('span',logPending,'msg'));
  row.title='บรรทัดที่ยังเขียนไม่จบ จะแสดงเต็มเมื่ออ่านรอบถัดไป';
  return row;
}
function atBottom(){
  const out=$('logOutput');
  return out.scrollTop+out.clientHeight>=out.scrollHeight-24;
}
function renderLogs(scroll=false){
  const out=$('logOutput'),q=$('logQuery').value.trim().toLowerCase(),max=logMax();
  const stick=scroll||atBottom();
  const rows=document.createDocumentFragment();
  for(const e of logEntries)if(logVisible(e,q,max))rows.append(logRow(e,q));
  if(logPending)rows.append(pendingRow());
  out.replaceChildren(rows);
  if(!logEntries.length&&!logPending)out.append(element('p',logUsed?'ไม่มีบรรทัดในช่วงที่เลือก':'เลือกแหล่งแล้วกดอ่าน Log','logEmpty'));
  if(stick)out.scrollTop=out.scrollHeight;
  logStatus();
}
// Following appends rows instead of rebuilding up to 5,000 of them.
function appendLogs(added){
  const out=$('logOutput'),q=$('logQuery').value.trim().toLowerCase(),max=logMax(),stick=atBottom();
  out.querySelector('.pending,.logEmpty')?.remove();
  for(const e of added)if(logVisible(e,q,max))out.append(logRow(e,q));
  if(logPending)out.append(pendingRow());
  while(out.childElementCount>logLimit+1)out.firstElementChild.remove();
  if(stick)out.scrollTop=out.scrollHeight;
  logStatus();
}
function logStatus(){
  const q=$('logQuery').value.trim().toLowerCase(),max=logMax();
  const lines=logEntries.filter(e=>!e.marker);
  const shown=lines.filter(e=>logVisible(e,q,max)).length;
  $('logCount').textContent=logUsed?(shown===lines.length?lines.length+' บรรทัด':'แสดง '+shown+' / '+lines.length+' บรรทัด'):'';
  const parts=[logLabel()];
  if(logReadAt)parts.push('อ่านล่าสุด '+logReadAt.toLocaleTimeString('th-TH'));
  parts.push(following?'ติดตามทุก 2 วินาที':logEnded?'ไฟล์บีบอัด · ติดตามไม่ได้':'');
  if(logPartial)parts.push(logUsed?.Source==='file'?'แสดงเฉพาะส่วนท้ายไฟล์':'อาจมีบรรทัดเก่ากว่านี้ · เพิ่มจำนวนบรรทัดได้');
  if(logWarning)parts.push(logWarning);
  $('logStatus').textContent=parts.filter(Boolean).join(' · ');
  $('logFollow').textContent=following?'หยุดติดตาม':'ติดตาม';
  $('logFollow').setAttribute('aria-pressed',String(following));
  $('logFollow').classList.toggle('following',following);
}
function applyLog(r,fresh){
  const added=[];
  if(!fresh&&r.Rotated)added.push({marker:'ไฟล์เริ่มใหม่ · ถูกหมุนเวียนหรือล้างข้อมูล'});
  if(!fresh&&r.Partial)added.push({marker:'ข้ามบางบรรทัด · มีข้อมูลใหม่มากเกินหนึ่งรอบ'});
  added.push(...r.Entries);
  logEntries=fresh?added:logEntries.concat(added);
  if(logEntries.length>logLimit)logEntries.splice(0,logEntries.length-logLimit);
  logCursor=r.Cursor||logCursor;logOffset=r.Offset;logInode=r.Inode;logEnded=!!r.Ended;
  logPending=r.Pending||'';logWarning=r.Warning||'';logReadAt=new Date();
  if(fresh)logPartial=!!r.Partial;
  return added;
}
function loadLogs(){
  if(busy||!needServer())return;
  const q=logControls();
  if(q.Source==='file'&&!q.Path){notify('เลือกไฟล์ Log ก่อน');return;}
  const resume=following,gen=++logGen,host=current;
  stopFollow();
  run(async()=>{
    $('logStatus').textContent='กำลังอ่าน '+logLabel(q)+'…';
    let r;
    try{r=await api.ReadLog(q);}
    catch(err){if(gen===logGen)logStatus();throw err;}
    if(gen!==logGen||host!==current)return;
    logUsed=q;logCursor='';
    applyLog(r,true);
    renderLogs(true);
    if(resume&&!logEnded)startFollow();
  });
}
function startFollow(){
  if(following||!logUsed||!current)return;
  if(logEnded){notify('ไฟล์บีบอัดไม่มีบรรทัดใหม่ให้ติดตาม');return;}
  following=true;
  logStatus();
  const gen=++followGen;
  followTimer=setTimeout(()=>followTick(gen),0);
}
function stopFollow(){
  followGen++;
  clearTimeout(followTimer);
  if(!following)return;
  following=false;
  logStatus();
}
async function followTick(gen){
  if(!following||gen!==followGen)return;
  const host=current,used=logUsed;
  // Without a journal cursor a follow would repeat the last lines.
  const fresh=used.Source!=='file'&&!logCursor;
  try{
    const r=await api.ReadLog({...used,Lines:used.Source==='file'||fresh?used.Lines:1000,Cursor:logCursor,Offset:logOffset,Inode:logInode});
    if(!following||gen!==followGen||host!==current||used!==logUsed)return;
    const before=logPending;
    const added=applyLog(r,fresh);
    if(fresh)renderLogs();
    else if(added.length||before!==logPending)appendLogs(added);
    else logStatus();
  }catch(err){
    if(gen!==followGen)return;
    stopFollow();
    notify('หยุดติดตาม Log · '+String(err.message||err));
    return;
  }
  followTimer=setTimeout(()=>followTick(gen),2000);
}
function listLogFiles(then){
  if(!needServer())return;
  const host=current;
  run(async()=>{
    const files=await api.LogFiles($('logSudo').checked);
    if(host!==current)return;
    const select=$('logFile'),chosen=select.value||logUsed?.Path;
    select.replaceChildren();
    for(const f of files){
      const name=f.Path.slice('/var/log/'.length)||f.Path;
      select.append(new Option(name+' · '+logSize(f.Size)+(f.Readable?'':' · ต้องใช้ sudo'),f.Path));
    }
    if(!files.length)select.append(new Option('ไม่พบไฟล์ที่เปิดได้',''));
    const preferred=['syslog','messages','auth.log','nginx/error.log'].map(n=>'/var/log/'+n);
    select.value=files.some(f=>f.Path===chosen)?chosen:
      (files.find(f=>f.Readable&&preferred.includes(f.Path))||files.find(f=>f.Readable)||files[0])?.Path||'';
    logFilesLoaded=true;
    if(then&&select.value)setTimeout(loadLogs);
  });
}
function openLogs(options={}){
  if(!needServer())return;
  if(activePage!=='logPage')page('logPage');
  fillUnits();
  if(options.unit){
    $('logSource').value='journal';
    $('logUnit').value=options.unit;
  }
  syncLogControls();
  if(options.unit||!logUsed)loadLogs();
}
function fillUnits(){
  $('logUnits').replaceChildren(...(data.Services||[]).map(s=>new Option(s.Name)));
}
function resetLogs(){
  stopFollow();
  logGen++;
  logEntries=[];logPending='';logUsed=null;logCursor='';logOffset=0;logInode='';logEnded=false;
  logPartial=false;logWarning='';logReadAt=null;logFilesLoaded=false;
  $('logUnit').value='';$('logQuery').value='';
  $('logFile').replaceChildren(new Option('กดรายการไฟล์',''));
  $('logOutput').replaceChildren();
  logStatus();
  $('logStatus').textContent='';
}
async function saveLogs(){
  const q=$('logQuery').value.trim().toLowerCase(),max=logMax();
  const lines=logEntries.filter(e=>!e.marker&&logVisible(e,q,max)).map(e=>
    [e.Time?logTime(e.Time):'',e.Time&&e.Level>=0?logLevels[e.Level]:'',e.Source,e.Text].filter(Boolean).join('  '));
  if(!lines.length){notify('ไม่มีบรรทัดให้บันทึก');return;}
  const base=logUsed.Source==='file'?logUsed.Path.split('/').pop():logUsed.Source+(logUsed.Unit?'-'+logUsed.Unit:'');
  const name=base.replace(/\.gz$/,'')+'-'+current.Target.Host+'.log';
  run(async()=>{if(await api.SaveLog(name,lines.join('\n')+'\n'))notify('บันทึก '+lines.length+' บรรทัดแล้ว');});
}
function wireLogs(){
  $('logTab').onclick=()=>openLogs();
  $('logLoad').onclick=loadLogs;
  $('logFollow').onclick=()=>{
    if(following)stopFollow();
    else if(!logUsed)notify('กดอ่าน Log ก่อนเริ่มติดตาม');
    else startFollow();
  };
  $('logSource').onchange=()=>{
    syncLogControls();
    if($('logSource').value==='file'&&!logFilesLoaded)listLogFiles(true);
    else loadLogs();
  };
  $('logFiles').onclick=()=>listLogFiles(false);
  for(const id of ['logFile','logSince','logLines','logSudo','logUnit'])$(id).onchange=loadLogs;
  $('logLevel').onchange=()=>{if(logUsed?.Source==='file')renderLogs();else loadLogs();};
  $('logQuery').oninput=$('logOnly').onchange=()=>renderLogs();
  $('logWrap').onchange=()=>$('logOutput').classList.toggle('wrap',$('logWrap').checked);
  $('logBottom').onclick=()=>{$('logOutput').scrollTop=$('logOutput').scrollHeight;};
  $('logClear').onclick=()=>{logEntries=[];logPending='';logPartial=false;renderLogs();};
  $('logSave').onclick=()=>{if(logUsed)saveLogs();else notify('ยังไม่มี Log ให้บันทึก');};
  syncLogControls();
}
