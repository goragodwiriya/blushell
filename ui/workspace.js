'use strict';
const sections={overview:'dashboard',users:'accounts',hostingTab:'hostingPage',fileTab:'filePage',toolTab:'toolPage',termTab:'consolePage'};
let folderPath='',modalDone=null;
function page(section){
  if(section!=='consolePage')document.body.classList.remove('wideTerminal');
  for(const [tab,body] of Object.entries(sections)){
    $(body).hidden=body!==section;
    $(tab).classList.toggle('active',body===section);
  }
  $('overview').hidden=$('users').hidden=!!data.TerminalOnly;
  $('newUser').hidden=!current;
  $('refresh').hidden=!current||!['accounts','dashboard','filePage'].includes(section);
  $('expand').textContent=document.body.classList.contains('wideTerminal')?'ย่อ':'ขยาย';
  if(section==='consolePage')requestAnimationFrame(()=>selectShell(activeShell));
}
function clearWorkspace(){
  for(const shell of [...shells])discard(shell);
  resetHosting();
  resetTools();
  folderPath='';$('fileRows').replaceChildren();$('location').value='';$('fileStatus').textContent='';
  $('preview').textContent='';
  document.body.classList.remove('wideTerminal');
}
function linkButton(label,handler){
  const b=element('button',label,'linkButton');
  b.type='button';b.onclick=handler;return b;
}
function modal(title,body,ok,input=null){
  const dialog=$('actionDialog');
  if(dialog.open)return Promise.resolve(false);
  $('options').replaceChildren();
  $('actionTitle').textContent=title;
  $('actionHost').textContent=current?address(current.Target):'ข้อมูลตัวอย่าง';
  $('explain').textContent=body;
  $('adminRow').hidden=true;$('admin').checked=false;
  $('preview').textContent='';
  $('apply').hidden=!ok;$('apply').disabled=false;$('apply').textContent=ok||'';
  $('valueRow').hidden=!input;$('value').value=input?.value||'';$('valueLabel').textContent=input?.label||'';
  $('value').required=!!input;
  $('dismiss').disabled=false;
  dialog.showModal();
  if(input)$('value').focus();else $('dismiss').focus();
  return new Promise(resolve=>{modalDone=resolve;});
}
function finishModal(value){
  const done=modalDone;modalDone=null;
  $('actionDialog').close();
  $('preview').textContent='';
  done?.(value);
}
function ask(title,body,ok){return modal(title,body,ok);}
function needServer(){
  if(current)return true;
  notify('เพิ่มเซิร์ฟเวอร์หรือเลือกเครื่องที่บันทึกไว้ก่อนใช้งาน');
  return false;
}
function choices(title,items){
  modal(title,'เลือกงานเพื่อตรวจสอบรายละเอียด',null);
  for(const [label,fn] of items)$('options').append(linkButton(label,()=>{finishModal(false);fn();}));
}
const elevated=['nginx','apache','certs','firewall','errors','follow','logins','start','stop','restart','reload','enable','disable','status','logs','tail','id','passwd','create-user','lock','unlock','expiry','user-jobs','terminate','process'];
const writes=['start','stop','restart','reload','enable','disable','passwd','create-user','lock','unlock','terminate','edit','edit-cron'];
async function action(label,code,target='',operation=null){
  if(busy||!api)return;
  const host=current;
  let sudo=false,revision=0;
  const warning=code==='lock'?'ล็อกเฉพาะรหัสผ่าน Linux ผู้ที่มีกุญแจ SSH อาจยังเข้าใช้ได้':
    (operation?.Write||writes.includes(code))?'คำสั่งนี้อาจเปลี่ยนแปลงระบบจริง ตรวจสอบเครื่องและเป้าหมายก่อนยืนยัน':'เปิดแท็บใหม่เพื่อแสดงผลและรับคำสั่งต่อใน Terminal';
  const prompt=modal(label,host?[warning,operation?.note].filter(Boolean).join(' · '):'ตัวอย่างคำสั่ง · เชื่อมต่อเครื่องก่อนเรียกใช้งาน',host?'เรียกคำสั่ง':null);
  $('adminRow').hidden=operation?!operation.Sudo:!elevated.includes(code);
  async function preview(){
    const id=++revision;
    sudo=$('admin').checked;
    $('apply').disabled=true;
    try{
      const command=await api.Preview(code,target,sudo);
      if(id!==revision)return;
      $('preview').textContent=command;
      $('apply').disabled=false;
    }catch(err){if(id===revision)$('preview').textContent=String(err.message||err);}
  }
  $('admin').onchange=preview;
  preview();
  const confirmed=await prompt;
  revision++;
  if(confirmed&&host&&host===current)run(()=>newTerminal(code,target,sudo,label));
}
function serviceActions(name){
  const options=[['สถานะ','status'],['Log ล่าสุด','logs'],['ติดตาม Log','tail'],['เริ่ม','start'],['หยุด','stop'],['เริ่มใหม่','restart'],['โหลดค่าใหม่','reload'],['เปิดเมื่อบูต','enable'],['ยกเลิกเปิดเมื่อบูต','disable']];
  choices(name,options.map(([label,code])=>[label,()=>action(label,code,name)]));
}
function processActions(p){
  const id=String(p.PID);
  choices(p.Name+' · PID '+id,[['ตรวจสอบโปรเซส',()=>action('รายละเอียด PID '+id,'process',id)],['ขอให้หยุด (SIGTERM)',()=>action('ส่ง SIGTERM ไปยัง PID '+id,'terminate',id)]]);
}
function userActions(a){
  const options=[['ตรวจกลุ่ม','id'],['อายุรหัสผ่าน','expiry'],['Cron','user-jobs'],['เปลี่ยนรหัสผ่าน','passwd']];
  if(a.UID>0&&a.Name!==directory.Self)options.push(['ล็อกรหัสผ่าน','lock'],['ปลดล็อกรหัสผ่าน','unlock']);
  choices(a.Name+' · Linux',options.map(([label,code])=>[label,()=>action(label,code,a.Name)]));
}
const toolbox=[
 ['ระบบและพื้นที่',[['CPU','hardware'],['หน่วยความจำ','memory'],['ดิสก์','space'],['Inode','inodes'],['อุปกรณ์จัดเก็บ','volumes'],['เวลาเครื่อง','time'],['top','top']]],
 ['เครือข่าย',[['IP ของเครื่อง','addresses'],['เส้นทาง','routes'],['การรับส่ง','traffic'],['UFW','firewall']]],
 ['บริการและบันทึก',[['บริการขัดข้อง','failed'],['ข้อผิดพลาด','errors'],['ติดตาม Log','follow'],['ผู้ใช้ออนไลน์','sessions'],['ประวัติเข้าใช้','logins']]],
 ['งานตามเวลาและแพ็กเกจ',[['Systemd timers','timers'],['ดู Cron','jobs'],['แก้ไข Cron','edit-cron'],['อัปเดตที่มี','packages']]],
 ['เว็บและ Runtime',[['โปรแกรมที่ติดตั้ง','versions'],['PHP','php'],['ตรวจ Nginx','nginx'],['ตรวจ Apache','apache'],['ใบรับรอง SSL','certs']]],
 ['ฐานข้อมูลและ Container',[['MariaDB','mysql'],['PostgreSQL','postgres'],['Docker','docker'],['Podman','containers']]]
];
let toolsChecked=false;
function resetTools(){
  toolsChecked=false;
  $('toolStatus').textContent='เลือกงานเพื่อดูตัวอย่างคำสั่ง';
  for(const b of document.querySelectorAll('[data-tool]')){
    delete b.dataset.available;
    b.title='';
  }
}
function checkTools(){
  run(async()=>{
    resetTools();
    const result=await api.Tools();
    let count=0;
    const buttons=document.querySelectorAll('[data-tool]');
    for(const button of buttons){
      const found=!!result[button.dataset.tool];
      if(found)count++;
      button.dataset.available=String(found);
      button.title=found?'พบคำสั่ง · สิทธิ์ขึ้นกับบัญชี SSH':'ไม่พบคำสั่งใน PATH ของบัญชีนี้';
    }
    toolsChecked=true;
    $('toolStatus').textContent='พบคำสั่งสำหรับ '+count+'/'+buttons.length+' งาน · สิทธิ์ขึ้นกับบัญชี SSH';
  });
}
function wireWorkspace(){
  for(const [title,items] of toolbox){
    const card=element('section',null,'panel tool');
    card.append(element('h2',title));
    for(const [label,code] of items){
      const button=linkButton(label,()=>action(label,code));
      button.dataset.tool=code;
      card.append(button);
    }
    $('toolGrid').append(card);
  }
  wireHosting();
  $('newUser').onclick=async()=>{
    const name=await modal('สร้างผู้ใช้ Linux','สร้างบัญชีระบบพร้อม Home แยกจากบัญชีลูกค้า BluPanel','ดูคำสั่ง',{label:'ชื่อผู้ใช้'});
    if(name)action('สร้างบัญชี '+name,'create-user',name);
  };
  $('actionForm').onsubmit=e=>{e.preventDefault();finishModal($('valueRow').hidden?true:$('value').value);};
  $('dismiss').onclick=()=>finishModal(false);
  $('actionDialog').oncancel=e=>{e.preventDefault();finishModal(false);};
  $('fileTab').onclick=()=>openFiles(folderPath);
  $('checkTools').onclick=checkTools;
  $('toolTab').onclick=()=>{
    page('toolPage');
    $('checkTools').hidden=!current;
    if(current&&!data.TerminalOnly&&!toolsChecked)checkTools();
  };
  $('termTab').onclick=()=>{
    if(!needServer())return;
    if(shells.size)page('consolePage');else run(()=>newTerminal());
  };
  $('newShell').onclick=()=>run(()=>newTerminal());
  $('copy').onclick=copyText;$('paste').onclick=pasteText;
  $('expand').onclick=()=>{document.body.classList.toggle('wideTerminal');page('consolePage');};
  new ResizeObserver(fitCurrent).observe($('screens'));
  $('homeDir').onclick=()=>openFiles('');
  $('upDir').onclick=()=>openFiles(folderPath.split('/').slice(0,-1).join('/')||'/');
  $('location').onkeydown=e=>{if(e.key==='Enter')openFiles($('location').value);};
  $('goDir').onclick=()=>openFiles($('location').value);
  $('upload').onclick=()=>run(async()=>{
    const name=await api.Upload(folderPath);
    if(name){await listFiles(folderPath);notify('อัปโหลดแล้ว · '+name);}
  });
  $('mkdir').onclick=()=>changeFile('mkdir','','สร้างโฟลเดอร์','ชื่อโฟลเดอร์');
}
function joinFile(name){return (folderPath==='/'?'':folderPath)+'/'+name;}
function openFiles(dir){
  if(!needServer())return;
  page('filePage');
  run(()=>listFiles(dir));
}
async function listFiles(dir){
  const folder=await api.Files(dir);
  folderPath=folder.Path;$('location').value=folderPath;
  $('fileRows').replaceChildren();
  $('fileStatus').textContent=folder.Entries.length+' รายการ';
  for(const entry of folder.Entries){
    const name=entry.Name,file=joinFile(name);
    const tr=element('tr'),cell=element('td');
    const label=entry.Directory?'▰ '+name:entry.Link?'↗ '+name:name;
    cell.append(linkButton(label,()=>entry.Directory||entry.Link?openFiles(file):showText(file)));
    const size=entry.Directory?'—':entry.Size.toLocaleString()+' B';
    const controls=element('td');
    controls.append(linkButton('จัดการ',()=>fileActions(entry,file)));
    tr.append(cell,element('td',size),element('td',entry.Mode),element('td',new Date(entry.Modified*1000).toLocaleString('th-TH')),controls);
    $('fileRows').append(tr);
  }
  document.querySelector('.fileTable').scrollTop=0;
}
function showText(file){
  run(async()=>{
    const text=await api.ReadText(file);
    modal(file,'ตัวอย่างไฟล์ข้อความ UTF-8',null);
    $('preview').textContent=text||'(ไฟล์ว่าง)';
  });
}
function fileActions(entry,file){
  const actions=[];
  if(entry.Regular){
    actions.push(['ดูข้อความ',()=>showText(file)],['แก้ไขด้วย vi',()=>action('แก้ไขไฟล์','edit',file)],
      ['ดาวน์โหลด',()=>run(async()=>{if(await api.Download(file))notify('ดาวน์โหลดแล้ว · '+entry.Name);})]);
  }
  actions.push(['เปลี่ยนชื่อ',()=>changeFile('rename',file,'เปลี่ยนชื่อ','ชื่อใหม่',entry.Name)]);
  if(!entry.Link)actions.push(['เปลี่ยนสิทธิ์',()=>changeFile('chmod',file,'เปลี่ยนสิทธิ์','เลขฐานแปด 3 หลัก เช่น 640')]);
  actions.push(['ลบ',()=>changeFile('remove',file,'ลบถาวร')]);
  choices(entry.Name,actions);
}
async function changeFile(op,file,title,label,initial=''){
  const value=await modal(title,(file||folderPath)+(op==='remove'?' · ลบเฉพาะไฟล์ ลิงก์ หรือโฟลเดอร์ว่าง กู้คืนจากแอปไม่ได้':''),title,label?{label,value:initial}:null);
  if(!value)return;
  if(op==='mkdir'&&(!/^[^/\r\n]+$/.test(value)||['.','..'].includes(value))){notify('กรุณาระบุชื่อโฟลเดอร์เดียว');return;}
  run(async()=>{
    await api.FileAction(op,op==='mkdir'?joinFile(value):file,label?value:'');
    await listFiles(folderPath);
  });
}
