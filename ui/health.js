'use strict';
// Server health: Go reads facts with one read-only script and judges them.
// Every fix button opens the usual command preview; nothing runs unseen.
let healthReport=null,healthHost=null,healthGen=0;
const healthLevels={critical:'วิกฤต',warning:'ควรแก้',info:'แนะนำ',ok:'ผ่าน'};
const healthGroups={system:'ระบบ',services:'บริการ',web:'เว็บ',security:'ความปลอดภัย'};
function openHealth(){
  if(!needServer())return;
  if(activePage!=='healthPage')page('healthPage');
  if(healthHost!==current)checkHealth();
}
function checkHealth(){
  if(!needServer()||busy)return;
  const host=current,id=++healthGen;
  $('healthStatus').textContent='กำลังตรวจ…';
  run(async()=>{
    try{
      const report=await api.CheckHealth($('healthSudo').checked);
      if(host!==current||id!==healthGen)return;
      healthReport=report;healthHost=host;
      renderHealth();
    }catch(err){
      if(id===healthGen)$('healthStatus').textContent='ตรวจไม่สำเร็จ';
      throw err;
    }
  });
}
function healthFix(fix){
  const back=()=>page('healthPage');
  switch(fix.Kind){
    case 'command':
      return action(fix.Label,fix.Code,fix.Target,{Write:fix.Write,Sudo:!healthReport?.Root,SudoDefault:!healthReport?.Root&&$('healthSudo').checked,
        note:fix.Write?'':'อ่านอย่างเดียว'},null);
    case 'report':
      return action(fix.Label,fix.Code);
    case 'editor':
      return openEditor(fix.Target,back);
    case 'log':
      if(fix.Unit)return openLogs({unit:fix.Unit});
      if(fix.Code==='kernel')return openLogs({kernel:true});
      return openLogs({path:fix.Target,sudo:!healthReport?.Root});
  }
}
function healthCard(h){
  const card=element('article',null,'panel healthItem '+h.Level);
  const head=element('div',null,'healthHead');
  head.append(element('span',healthLevels[h.Level],'healthLevel'),element('span',healthGroups[h.Group]||h.Group,'healthGroup'));
  card.append(head,element('h3',h.Title));
  if(h.Detail)card.append(element('p',h.Detail));
  if(h.Evidence?.length)card.append(element('pre',h.Evidence.join('\n'),'healthEvidence'));
  if(h.Fixes?.length){
    const fixes=element('div',null,'healthFixes');
    for(const fix of h.Fixes){
      const b=linkButton(fix.Label,()=>healthFix(fix));
      if(fix.Write)b.classList.add('writes');
      if(fix.Kind!=='command')b.title={log:'เปิดในหน้า Log',editor:'เปิดในตัวแก้ไขไฟล์',report:'ดูผลในแท็บ Terminal'}[fix.Kind];
      fixes.append(b);
    }
    card.append(fixes);
  }
  return card;
}
function renderHealth(){
  const r=healthReport,list=$('healthList'),passed=$('healthOk');
  list.replaceChildren();passed.replaceChildren();$('healthSummary').replaceChildren();
  $('healthCount').textContent='';$('healthCount').className='';
  $('healthPassed').hidden=$('healthSkipped').hidden=true;
  if(!r){$('healthStatus').textContent='';return;}
  const count={critical:0,warning:0,info:0,ok:0};
  for(const h of r.Findings){
    count[h.Level]++;
    (h.Level==='ok'?passed:list).append(h.Level==='ok'?element('div','✓ '+h.Title+(h.Detail?' · '+h.Detail:''),'healthPass'):healthCard(h));
  }
  for(const level of ['critical','warning','info','ok']){
    const chip=element('span',null,'healthChip '+level);
    chip.append(element('b',String(count[level])),' '+healthLevels[level]);
    $('healthSummary').append(chip);
  }
  if(!list.children.length)list.append(element('div','ไม่พบปัญหาที่ต้องแก้','panel logEmpty'));
  $('healthPassed').hidden=!count.ok;
  $('healthPassed').querySelector('summary').textContent='ผ่าน '+count.ok+' รายการ';
  if(r.Skipped?.length){
    $('healthSkipped').hidden=false;
    $('healthSkipped').textContent=(r.Root?'ตรวจไม่ได้: ':'ข้ามเพราะไม่ได้ใช้สิทธิ์ root (เลือก sudo แล้วตรวจอีกครั้ง): ')+r.Skipped.join(', ');
  }
  const issues=count.critical+count.warning;
  if(issues){$('healthCount').textContent=issues;$('healthCount').className=count.critical?'critical':'warning';}
  $('healthStatus').textContent='ตรวจเมื่อ '+new Date(r.Checked*1000).toLocaleTimeString('th-TH')+(r.Root?' · สิทธิ์ root':'');
}
function resetHealth(){
  healthGen++;healthReport=null;healthHost=null;
  renderHealth();
}
function wireHealth(){
  $('healthTab').onclick=openHealth;
  $('healthRun').onclick=checkHealth;
  $('healthSudo').onchange=checkHealth;
}
