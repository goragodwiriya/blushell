'use strict';
const sections={overview:'dashboard',healthTab:'healthPage',sizeTab:'sizePage',users:'accounts',hostingTab:'hostingPage',dbTab:'dbPage',fileTab:'filePage',logTab:'logPage',tunnelTab:'tunnelPage',toolTab:'toolPage',termTab:'consolePage'};
let folderPath='',modalDone=null;
function syncTerminalLayout(){
  const wide=document.body.classList.contains('wideTerminal');
  const parent=document.querySelector(wide?'.terminalBar':'header');
  if($('navHistory').parentElement!==parent)parent.prepend($('navHistory'));
  $('expand').textContent=wide?'ย่อ':'ขยาย';
}
function page(section,record=true){
  const changed=section!==activePage;
  if(changed&&record)saveView();
  activePage=section;
  if(changed)document.querySelector('main').scrollTop=0;
  if(section!=='consolePage')document.body.classList.remove('wideTerminal');
  if(section!=='logPage')stopFollow();
  if(changed&&section==='tunnelPage')refreshTunnels();
  if(changed&&section==='dashboard')wakeLoop();
  for(const [tab,body] of Object.entries(sections)){
    $(body).hidden=body!==section;
    $(tab).classList.toggle('active',body===section);
  }
  $('overview').hidden=!!data.TerminalOnly;
  $('users').hidden=!current||!!data.TerminalOnly;
  $('healthTab').hidden=$('sizeTab').hidden=$('dbTab').hidden=$('fileTab').hidden=$('logTab').hidden=$('tunnelTab').hidden=$('termTab').hidden=!current;
  $('newUser').hidden=!current;
  $('refresh').hidden=!current||!['accounts','dashboard','filePage'].includes(section);
  syncTerminalLayout();
  if(section==='consolePage')requestAnimationFrame(()=>{if(activePage==='consolePage')selectShell(activeShell);});
}
function clearWorkspace(){
  resetNavigation();
  clearEditor();
  $('admin').onchange=null;
  $('options').replaceChildren();
  $('value').value='';
  $('taskBack').onclick=null;
  $('taskForm').onsubmit=null;
  for(const shell of [...shells])discard(shell);
  resetHosting();
  resetTools();
  resetLogs();
  resetHealth();
  resetSizes();
  resetDatabase();
  resetTunnels();
  resetTransfers();
  setRoot(false);
  folderPath='';clearPicks();$('fileRows').replaceChildren();$('location').value='';$('fileStatus').textContent='';
  $('preview').textContent='';
  document.body.classList.remove('wideTerminal');
}
function linkButton(label,handler){
  const b=element('button',label,'linkButton');
  b.type='button';b.onclick=handler;return b;
}
function modal(title,body,ok,input=null,back=null){
  const dialog=$('actionDialog');
  if(dialog.open)return Promise.resolve(false);
  $('actionBack').hidden=!back;
  $('actionBack').onclick=back?()=>{finishModal(false);back();}:null;
  $('options').replaceChildren();
  $('actionTitle').textContent=title;
  $('actionHost').textContent=current?address(current.Target):'ยังไม่ได้เชื่อมต่อเซิร์ฟเวอร์';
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
  $('actionBack').onclick=null;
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
  for(const [label,fn] of items)$('options').append(linkButton(label,()=>{finishModal(false);fn(()=>choices(title,items));}));
}
const elevated=['nginx','apache','certs','firewall','errors','follow','logins','start','stop','restart','reload','enable','disable','status','logs','tail','id','passwd','create-user','lock','unlock','expiry','user-jobs','terminate','process'];
const writes=['start','stop','restart','reload','enable','disable','passwd','create-user','lock','unlock','terminate','edit','edit-cron'];
async function action(label,code,target='',operation=null,back=null){
  if(busy||!api)return;
  const host=current;
  let sudo=false,revision=0;
  const warning=code==='lock'?'ล็อกเฉพาะรหัสผ่าน Linux ผู้ที่มีกุญแจ SSH อาจยังเข้าใช้ได้':
    (operation?.Write||writes.includes(code))?'คำสั่งนี้อาจเปลี่ยนแปลงระบบจริง ตรวจสอบเครื่องและเป้าหมายก่อนยืนยัน':'เปิดแท็บใหม่เพื่อแสดงผลและรับคำสั่งต่อใน Terminal';
  const prompt=modal(label,host?[warning,operation?.note].filter(Boolean).join(' · '):'ดูคำสั่งได้อย่างเดียว · เชื่อมต่อเซิร์ฟเวอร์ก่อนเรียกใช้งาน',host?'เรียกคำสั่ง':null,null,back);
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
  $('admin').checked=!!operation?.SudoDefault;
  $('admin').onchange=preview;
  preview();
  const confirmed=await prompt;
  revision++;
  if(confirmed&&host&&host===current)run(()=>newTerminal(code,target,sudo,label));
}
function serviceActions(name){
  const options=[['สถานะ','status'],['Log ล่าสุด','logs'],['ติดตาม Log','tail'],['เริ่ม','start'],['หยุด','stop'],['เริ่มใหม่','restart'],['โหลดค่าใหม่','reload'],['เปิดเมื่อบูต','enable'],['ยกเลิกเปิดเมื่อบูต','disable']];
  choices(name,[...options.map(([label,code])=>[label,back=>action(label,code,name,null,back)]),['เปิดในหน้า Log',()=>openLogs({unit:name})]]);
}
function processActions(p){
  const id=String(p.PID);
  choices(p.Name+' · PID '+id,[['ตรวจสอบโปรเซส',back=>action('รายละเอียด PID '+id,'process',id,null,back)],['ขอให้หยุด (SIGTERM)',back=>action('ส่ง SIGTERM ไปยัง PID '+id,'terminate',id,null,back)]]);
}
function userActions(a){
  const options=[['ตรวจกลุ่ม','id'],['อายุรหัสผ่าน','expiry'],['Cron','user-jobs'],['เปลี่ยนรหัสผ่าน','passwd']];
  if(a.UID>0&&a.Name!==directory.Self)options.push(['ล็อกรหัสผ่าน','lock'],['ปลดล็อกรหัสผ่าน','unlock']);
  choices(a.Name+' · Linux',options.map(([label,code])=>[label,back=>action(label,code,a.Name,null,back)]));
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
  wireNavigation();
  wireEditor();
  wireFleet();
  wireHosting();
  wireLogs();
  wireHealth();
  wireSizes();
  wireDatabase();
  wireTunnels();
  wireTransfers();
  async function createUser(value=''){
    const name=await modal('สร้างผู้ใช้ Linux','สร้างบัญชีระบบพร้อม Home แยกจากบัญชีลูกค้า BluHost','ดูคำสั่ง',{label:'ชื่อผู้ใช้',value});
    if(name)action('สร้างบัญชี '+name,'create-user',name,null,()=>createUser(name));
  }
  $('newUser').onclick=()=>createUser();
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
  wireTerminal();
  $('expand').onclick=()=>{document.body.classList.toggle('wideTerminal');page('consolePage');};
  new ResizeObserver(fitCurrent).observe($('screens'));
  $('homeDir').onclick=()=>openFiles('');
  $('upDir').onclick=()=>openFiles(folderPath.split('/').slice(0,-1).join('/')||'/');
  $('location').onkeydown=e=>{if(e.key==='Enter')openFiles($('location').value);};
  $('goDir').onclick=()=>openFiles($('location').value);
  $('mkdir').onclick=()=>changeFile('mkdir','','สร้างโฟลเดอร์','ชื่อโฟลเดอร์');
  $('fileSudo').onchange=()=>{
    const on=$('fileSudo').checked;
    if(busy){$('fileSudo').checked=!on;return;}
    run(async()=>{
      let folder;
      try{folder=await api.Files(folderPath,on);}
      catch(err){
        // Turning sudo off always works: a folder only root reads gives way to home.
        if(on){$('fileSudo').checked=false;throw err;}
        setRoot(false);
        folder=await api.Files('',false);
      }
      setRoot(on);
      renderFolder(folder);
    });
  };
}
// sudo mode: files and the editor use a root SFTP session that Go starts
// through sudo. Go turns permission denied into needRoot.
const needRoot='บัญชี SSH นี้ไม่มีสิทธิ์ทำรายการนี้ · ใช้ sudo เพื่อทำด้วยสิทธิ์ root';
function asRoot(){return $('fileSudo').checked;}
function setRoot(on){
  $('fileSudo').checked=on;
  $('filePage').classList.toggle('asRoot',on);
}
// withRoot runs call(sudo); when the account lacks permission it offers to
// run it again as root, which turns sudo mode on for the file pages.
async function withRoot(what,call){
  try{return await call(asRoot());}
  catch(err){
    if(asRoot()||String(err?.message||err)!==needRoot)throw err;
    if(!await ask('ใช้สิทธิ์ root',what+' · บัญชี SSH นี้ไม่มีสิทธิ์ ทำต่อด้วย sudo ได้ หน้าไฟล์และตัวแก้ไขจะใช้สิทธิ์ root จนกว่าจะปิด sudo','ใช้ sudo'))throw err;
    const result=await call(true);
    setRoot(true);
    return result;
  }
}
function joinFile(name){return (folderPath==='/'?'':folderPath)+'/'+name;}
function openFiles(dir){
  if(!needServer())return;
  run(async()=>{
    let folder;
    try{folder=await withRoot(dir||'Home',sudo=>api.Files(dir,sudo));}
    catch(err){$('location').value=folderPath;throw err;}
    if(activePage==='filePage'&&folder.Path!==folderPath)saveView();
    page('filePage');
    renderFolder(folder);
  });
}
async function listFiles(dir){
  renderFolder(await api.Files(dir,asRoot()));
}
// Large folders render in pages of 1,000 rows so the window stays responsive.
function renderFolder(folder,shown=1000){
  if(folder.Path!==folderPath)clearPicks();
  folderPath=folder.Path;$('location').value=folderPath;
  if(shown<=1000)$('fileRows').replaceChildren();
  else $('fileRows').lastElementChild?.remove();
  const total=folder.Total||folder.Entries.length,start=$('fileRows').childElementCount;
  $('fileStatus').textContent=total.toLocaleString()+' รายการ'+(folder.Entries.length<total?' · แสดงได้ '+folder.Entries.length.toLocaleString()+' รายการแรก':'');
  for(const entry of folder.Entries.slice(start,shown)){
    const name=entry.Name,file=joinFile(name);
    const tr=element('tr'),cell=element('td'),pick=element('td',null,'pick');
    // Files and folders can be downloaded together; links are not followed.
    if(entry.Regular||entry.Directory)pick.append(pickBox(name,tr));
    const label=entry.Directory?'▰ '+name:entry.Link?'↗ '+name:name;
    cell.append(linkButton(label,()=>entry.Directory||entry.Link?openFiles(file):showText(file)));
    const size=entry.Directory?'—':entry.Size.toLocaleString()+' B';
    const controls=element('td');
    controls.append(linkButton('จัดการ',()=>fileActions(entry,file)));
    if(entry.Regular)controls.append(linkButton('แก้ไข',()=>openEditor(file)));
    // Folders stay above files whichever column sorts the table.
    tr.dataset.group=entry.Directory?'0':'1';
    const sizeCell=element('td',size),when=element('td',new Date(entry.Modified*1000).toLocaleString('th-TH'));
    sizeCell.dataset.sort=entry.Directory?'':String(entry.Size);when.dataset.sort=String(entry.Modified);
    tr.append(pick,cell,sizeCell,element('td',entry.Mode),when,controls);
    $('fileRows').append(tr);
  }
  if(folder.Entries.length>shown){
    const tr=element('tr','', 'moreRows'),cell=element('td');
    cell.colSpan=6;
    cell.append(linkButton('แสดงอีก '+Math.min(1000,folder.Entries.length-shown).toLocaleString()+' รายการ (แสดงแล้ว '+shown.toLocaleString()+')',()=>renderFolder(folder,shown+1000)));
    tr.append(cell);$('fileRows').append(tr);
  }
  if(shown<=1000)document.querySelector('.fileTable').scrollTop=0;
  syncPicks();
}
function showText(file,back=null){
  run(async()=>{
    const text=await withRoot(file,sudo=>api.ReadText(file,sudo));
    modal(file,'ตัวอย่างไฟล์ข้อความ UTF-8',null,null,back);
    $('preview').textContent=text||'(ไฟล์ว่าง)';
  });
}
function fileActions(entry,file){
  const actions=[];
  if(entry.Regular){
    actions.push(['ดูข้อความ',back=>showText(file,back)],['แก้ไขด้วย vi',back=>action('แก้ไขไฟล์','edit',file,null,back)],
      ['แก้ไขในหน้าต่าง',back=>openEditor(file,back)],
      ['ดาวน์โหลด',()=>run(async()=>{if(await api.DownloadFile(file,takeOverwrite()))queued('ดาวน์โหลด '+entry.Name);})]);
  }
  actions.push(['เปลี่ยนชื่อ',back=>changeFile('rename',file,'เปลี่ยนชื่อ','ชื่อใหม่',entry.Name,back)]);
  if(!entry.Link)actions.push(['เปลี่ยนสิทธิ์',back=>changeFile('chmod',file,'เปลี่ยนสิทธิ์','เลขฐานแปด 3 หลัก เช่น 640','',back)]);
  actions.push(['ลบ',back=>changeFile('remove',file,'ลบถาวร',null,'',back)]);
  choices(entry.Name,actions);
}
async function changeFile(op,file,title,label,initial='',back=null){
  const value=await modal(title,(file||folderPath)+(op==='remove'?' · ลบเฉพาะไฟล์ ลิงก์ หรือโฟลเดอร์ว่าง กู้คืนจากแอปไม่ได้':''),title,label?{label,value:initial}:null,back);
  if(!value)return;
  if(op==='mkdir'&&(!/^[^/\r\n]+$/.test(value)||['.','..'].includes(value))){notify('กรุณาระบุชื่อโฟลเดอร์เดียว');return;}
  run(async()=>{
    const target=op==='mkdir'?joinFile(value):file;
    await withRoot(target,sudo=>api.FileAction(op,target,label?value:'',sudo));
    await listFiles(folderPath);
  });
}
