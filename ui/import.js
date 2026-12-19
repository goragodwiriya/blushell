'use strict';
// Import servers from ~/.ssh/config and PuTTY's saved sessions. Go reads
// them and keeps key paths; the page shows names and basenames only.
let importRows=[];
function importBoxes(){return [...document.querySelectorAll('#importList input:not(:disabled)')];}
function syncImport(){
  const boxes=importBoxes(),n=boxes.filter(b=>b.checked).length;
  $('importApply').textContent=n?'นำเข้า '+n+' เครื่อง':'นำเข้า';
  $('importAll').checked=!!boxes.length&&boxes.every(b=>b.checked);
  $('importAll').indeterminate=!$('importAll').checked&&n>0;
}
function renderImport(){
  const have=new Set(profiles.map(p=>address(p.Target)));
  $('importList').replaceChildren();
  for(const h of importRows){
    const exists=!!h.Target.Host&&have.has(address(h.Target));
    const usable=h.Ready&&!exists;
    const row=element('label',null,'importRow'+(usable?'':' unusable'));
    const box=element('input');
    box.type='checkbox';box.value=h.ID;box.disabled=!usable;box.checked=usable&&h.Suggest;
    box.onchange=syncImport;
    const text=element('div');
    const title=element('div',null,'importTitle');
    title.append(element('strong',h.Name),element('span',h.Source,'importSource'));
    const facts=[];
    if(h.Target.Host&&h.Target.User)facts.push(address(h.Target));
    else if(h.Target.Host)facts.push(h.Target.Host+':'+h.Target.Port);
    if(h.Jump?.Host)facts.push('ผ่าน '+address(h.Jump));
    if(h.Ready)facts.push(h.Key?'กุญแจ '+h.Key:'ใช้รหัสผ่าน');
    text.append(title,element('small',facts.join(' · ')));
    const note=exists?'มีในรายการแล้ว':h.Note;
    if(note)text.append(element('small',note,'importNote'));
    row.append(box,text);
    $('importList').append(row);
  }
  $('importEmpty').hidden=importRows.length>0;
  $('importAllRow').hidden=!importRows.some(h=>h.Ready);
  syncImport();
}
function openImport(){
  if(busy)return;
  run(async()=>{
    importRows=await api.ImportSources()||[];
    $('importError').textContent='';
    renderImport();
    $('importDialog').showModal();
  });
}
async function applyImport(){
  const ids=importBoxes().filter(b=>b.checked).map(b=>b.value);
  if(!ids.length){$('importError').textContent='เลือกเครื่องที่ต้องการนำเข้า';return;}
  const added=await api.ImportHosts(ids)||[];
  const have=new Set(profiles.map(p=>address(p.Target)));
  const fresh=added.filter(p=>!have.has(address(p.Target)));
  profiles.push(...fresh);
  await save();
  sidebar();
  $('importDialog').close();
  notify('นำเข้า '+fresh.length+' เครื่องแล้ว · เลือกเครื่องทางซ้ายเพื่อยืนยัน Host Key และเชื่อมต่อครั้งแรก');
}
function wireImport(){
  $('importOpen').onclick=$('welcomeImport').onclick=openImport;
  $('importCancel').onclick=()=>$('importDialog').close();
  $('importDialog').oncancel=e=>{if(busy)e.preventDefault();};
  $('importAll').onchange=()=>{
    for(const b of importBoxes())b.checked=$('importAll').checked;
    syncImport();
  };
  $('importForm').onsubmit=e=>{
    e.preventDefault();
    $('importError').textContent='';
    run(async()=>{
      try{await applyImport();}
      catch(err){$('importError').textContent=String(err?.message||err);}
    });
  };
}
