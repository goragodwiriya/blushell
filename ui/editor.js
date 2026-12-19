'use strict';
let editing=null;
const configLocations=[
  ['Nginx · nginx.conf','/etc/nginx/nginx.conf'],
  ['Nginx · เว็บไซต์','/etc/nginx/sites-available/'],
  ['Apache · apache2.conf','/etc/apache2/apache2.conf'],
  ['Apache · เว็บไซต์','/etc/apache2/sites-available/'],
  ['PHP · เลือกรุ่น','/etc/php/'],
  ['SSH · sshd_config','/etc/ssh/sshd_config'],
  ['MariaDB / MySQL','/etc/mysql/'],
  ['PostgreSQL','/etc/postgresql/'],
  ['BIND · named.conf','/etc/bind/named.conf'],
  ['Postfix · main.cf','/etc/postfix/main.cf'],
  ['systemd · บริการ','/etc/systemd/system/']
];
function configMenu(){
  choices('ไฟล์ตั้งค่า · Debian / Ubuntu',configLocations.map(([label,path])=>
    [label,back=>path.endsWith('/')?openFiles(path):openEditor(path,back)]));
}
function configCheck(path){
  if(path.startsWith('/etc/nginx/'))return ['ตรวจ Nginx','nginx'];
  if(path.startsWith('/etc/apache2/'))return ['ตรวจ Apache','apache'];
  if(/^\/etc\/ssh\/sshd_config($|\.d\/)/.test(path))return ['ตรวจ SSH','host/ssh-test','{}',{Sudo:true}];
  if(path.startsWith('/etc/bind/'))return ['ตรวจ BIND','host/zone-check','{}',{Sudo:true}];
  const php=path.match(/^\/etc\/php\/(\d+\.\d+)\/fpm\//);
  if(php)return ['ตรวจ PHP-FPM','host/php-check',JSON.stringify({version:php[1]}),{Sudo:true}];
}
function editMode(path){
  if(path.startsWith('/etc/nginx/')||path.endsWith('nginx.conf'))return 'nginx';
  const ext=path.split('.').at(-1).toLowerCase();
  const modes={ini:'properties',env:'properties',service:'properties',php:'application/x-httpd-php',
    js:'javascript',json:'application/json',py:'python',css:'css',xml:'xml',html:'htmlmixed',
    yml:'yaml',yaml:'yaml',bash:'shell',sh:'shell',cnf:'properties'};
  return Object.hasOwn(modes,ext)?modes[ext]:null;
}
function editHost(){
  $('editHost').textContent=address(current.Target)+' · SFTP'+(editing.sudo?' · sudo (root)':'');
  $('editHost').classList.toggle('asRoot',editing.sudo);
}
function editNotice(message,error=false){
  $('editNotice').textContent=message;
  $('editNotice').classList.toggle('error',error);
}
function splitDocument(text){
  const bom=text.startsWith('\uFEFF')?'\uFEFF':'';
  const eol=text.includes('\r\n')?'\r\n':'\n';
  const value=text.slice(bom.length).split(eol).join('\n');
  if(value.includes('\r')||bom+value.split('\n').join(eol)!==text){
    throw Error('ไฟล์มีรูปแบบขึ้นบรรทัดใหม่แบบผสมหรือ CR โปรดใช้ vi');
  }
  return {bom,eol,value};
}
function editText(){
  const {bom,eol,cm}=editing;
  return bom+cm.getValue(eol);
}
function updateEditor(){
  if(!editing)return;
  const {doc,cm,review,waiting,dirty,bom,eol}=editing;
  $('editState').textContent=review?'ตรวจส่วนต่าง':dirty?'ยังไม่บันทึก':editing.saved?'บันทึกแล้ว':'ตรงกับฉบับที่เปิด';
  $('editState').classList.toggle('dirty',dirty);
  $('editBack').textContent=review?'← แก้ไขต่อ':'← กลับ';
  $('editSource').hidden=$('editTools').hidden=$('editReview').hidden=review;
  $('editDiff').hidden=$('editSummary').hidden=$('editSave').hidden=!review;
  $('editCheck').hidden=review||!editing.check;
  $('editCheck').disabled=waiting||dirty;
  $('editReload').disabled=$('editBack').disabled=$('editSave').disabled=waiting;
  $('editReview').disabled=waiting||!dirty;
  $('editRestore').disabled=$('editHistory').disabled=waiting||!doc.Versions.length;
  $('editUndo').disabled=waiting||!cm.historySize().undo;
  $('editRedo').disabled=waiting||!cm.historySize().redo;
  $('editFormat').textContent=['UTF-8'+(bom?' BOM':''),eol==='\n'?'LF':'CRLF',doc.Mode].join(' · ');
  $('editPosition').hidden=review;
}
function editChanged(){
  editing.dirty=editText()!==editing.doc.Text;
  editNotice('');
  updateEditor();
}
function setDocument(doc){
  const {cm}=editing;
  const parts=splitDocument(doc.Text);
  Object.assign(editing,parts,{doc,dirty:false,review:false});
  cm.setValue(parts.value);
  cm.clearHistory();
  $('editHistory').replaceChildren(...doc.Versions.map((v,i)=>
    new Option('#'+(doc.Versions.length-i)+' · '+new Date(v.Saved).toLocaleTimeString('th-TH')+' · '+v.Bytes.toLocaleString()+' B',v.ID)));
  if(!doc.Versions.length)$('editHistory').add(new Option('ยังไม่มีสำเนา',''));
  $('editDiff').replaceChildren();
  $('editSummary').replaceChildren();
  updateEditor();
}
function clearEditor(){
  if(!editing)return;
  $('editorDialog').close();
  editing.cm.swapDoc(new CodeMirror.Doc(''));
  editing=null;
  for(const id of ['editDiff','editSummary','editSource','editHistory','editPath','editHost','editNotice'])$(id).replaceChildren();
  $('editQuery').value='';
}
async function openEditor(path,back=null){
  if(busy||editing||!needServer())return;
  await run(async()=>{
    let doc;
    try{
      doc=await withRoot(path,sudo=>api.OpenEditor(path,sudo));
      splitDocument(doc.Text);
    }catch(err){
      if(!back)throw err;
      modal('เปิดไฟล์ไม่ได้',path+' · '+String(err.message||err),null,null,back);
      return;
    }
    const cm=CodeMirror($('editSource'),{lineNumbers:true,lineWrapping:true,mode:editMode(path),tabSize:4,
      indentUnit:4,undoDepth:100,screenReaderLabel:'แก้ไขไฟล์ '+path,extraKeys:{'Ctrl-F':focusEditSearch}});
    editing={cm,back,check:configCheck(path),saved:false,sudo:asRoot()};
    $('editPath').textContent=$('editPath').title=doc.Path;
    editHost();
    $('editCheck').textContent=editing.check?.[0]||'';
    $('editCheck').title='ตรวจค่าที่บริการอ่านจากดิสก์ หลังบันทึก';
    setDocument(doc);
    cm.on('change',editChanged);
    cm.on('cursorActivity',()=>{
      const p=cm.getCursor();
      $('editPosition').textContent='บรรทัด '+(p.line+1)+' · คอลัมน์ '+(p.ch+1);
    });
    $('editPosition').textContent='บรรทัด 1 · คอลัมน์ 1';
    $('editorDialog').showModal();
    cm.refresh();
    cm.focus();
    editNotice('เก็บสำเนาในหน่วยความจำ 10 รุ่นล่าสุดรวมทุกไฟล์จนตัดการเชื่อมต่อ');
  });
  updateEditor();
}
async function exitEditor(check=false){
  const {dirty,waiting,back,doc,saved,check:command}=editing;
  if(waiting)return;
  if(editing.review){resumeEdit();return;}
  if(dirty&&!await ask('ทิ้งการแก้ไข',doc.Path+' · ข้อความที่ยังไม่ได้บันทึกจะหายไป','ทิ้งร่าง'))return;
  clearEditor();
  if(saved&&activePage==='filePage'&&doc.Path.slice(0,doc.Path.lastIndexOf('/'))===(folderPath==='/'?'':folderPath)){
    const pane=document.querySelector('.fileTable'),{scrollTop,scrollLeft}=pane;
    await run(async()=>{await listFiles(folderPath);pane.scrollTo(scrollLeft,scrollTop);});
  }
  if(check){
    const [label,code,target='',op=null]=command;
    action(label,code,target,op,()=>openEditor(doc.Path,back));
  }else back?.();
}
function focusEditSearch(){
  $('editQuery').focus();
  $('editQuery').select();
}
function findInEditor(reverse){
  const query=$('editQuery').value,cm=editing.cm;
  if(!query){focusEditSearch();return;}
  const start=reverse?'from':'to';
  let cursor=cm.getSearchCursor(query,cm.getCursor(start),true);
  if(!cursor.find(reverse)){
    cursor=cm.getSearchCursor(query,reverse?CodeMirror.Pos(cm.lastLine(),Infinity):CodeMirror.Pos(0,0),true);
    if(!cursor.find(reverse)){editNotice('ไม่พบข้อความ',true);return;}
  }
  editNotice('');
  cm.setSelection(cursor.from(),cursor.to());
  cm.scrollIntoView({from:cursor.from(),to:cursor.to()},60);
}
// Limit diff computation. When many lines change show both complete versions.
function renderEditDiff(before,after){
  const patch=Diff.structuredPatch('old','new',before,after,'','',{context:3,maxEditLength:1200,timeout:160});
  const view=$('editDiff'),summary=$('editSummary');
  view.replaceChildren();
  summary.replaceChildren();
  if(!patch||patch.hunks.reduce((n,h)=>n+h.lines.length,0)>2500){
    summary.textContent='มีการเปลี่ยนแปลงมาก · แสดงทั้งสองฉบับเต็ม';
    view.append(element('div','ฉบับเดิม','chunk'),element('div',before,'removed'),
      element('div','ฉบับใหม่','chunk'),element('div',after,'added'));
    return;
  }
  let plus=0,minus=0;
  for(const h of patch.hunks){
    view.append(element('div','บรรทัดเดิม '+h.oldStart+'  →  บรรทัดใหม่ '+h.newStart,'chunk'));
    for(const line of h.lines){
      const cls=line[0]==='+'?'added':line[0]==='-'?'removed':'';
      if(cls==='added')plus++;
      if(cls==='removed')minus++;
      view.append(element('div',line,cls));
    }
  }
  summary.append(element('span','+ '+plus+' บรรทัด','added'),element('span','− '+minus+' บรรทัด','removed'),
    'แทนที่ไฟล์เดิม · ไม่มีการโหลดบริการใหม่อัตโนมัติ');
}
function reviewEdit(){
  if(!editing.dirty||editing.waiting||editing.review)return;
  const text=editText();
  if(new TextEncoder().encode(text).length>512*1024||text.includes('\0')){
    editNotice('บันทึกได้เฉพาะข้อความไม่เกิน 512 KiB และไม่มีอักขระ NUL',true);return;
  }
  renderEditDiff(editing.doc.Text,text);
  editing.review=true;
  editing.reviewText=text;
  updateEditor();
  editNotice('ตรวจสอบพาธและเนื้อหา · การแทนที่อาจทำให้ ACL, xattr และ hard link เปลี่ยนไป');
  $('editDiff').scrollTop=0;
  $('editDiff').focus();
}
function resumeEdit(){
  editing.review=false;
  editing.reviewText=null;
  $('editDiff').replaceChildren();
  updateEditor();
  editing.cm.refresh();
  editing.cm.focus();
}
async function editorTask(fn){
  if(editing.waiting)return;
  editing.waiting=true;
  editing.cm.setOption('readOnly',true);
  updateEditor();
  try{return await fn();}
  catch(err){editNotice(String(err.message||err),true);}
  finally{
    editing.waiting=false;
    editing.cm.setOption('readOnly',false);
    updateEditor();
  }
}
function saveEdit(){
  if(!editing.review)return;
  editorTask(async()=>{
    const {doc,reviewText,cm}=editing,pos=cm.getCursor();
    editNotice('กำลังตรวจไฟล์บนเซิร์ฟเวอร์และบันทึก…');
    let saved;
    try{saved=await api.SaveEditor(doc.Path,doc.Revision,reviewText,editing.sudo);}
    catch(err){
      // Like "Retry as sudo": the same revision, written by the root session.
      if(editing.sudo||String(err?.message||err)!==needRoot)throw err;
      if(!await ask('บันทึกด้วย sudo',doc.Path+' · บัญชี SSH นี้ไม่มีสิทธิ์เขียนไฟล์นี้ บันทึกด้วยสิทธิ์ root ได้ เจ้าของ กลุ่ม และสิทธิ์ของไฟล์คงเดิม','บันทึกด้วย sudo'))throw err;
      saved=await api.SaveEditor(doc.Path,doc.Revision,reviewText,true);
      editing.sudo=true;setRoot(true);editHost();
    }
    editing.saved=true;
    setDocument(saved);
    resumeEdit();
    cm.setCursor(pos);
    editNotice('บันทึกแล้ว · เก็บสำเนาก่อนแก้ไขไว้จนตัดการเชื่อมต่อ');
  });
}
async function restoreEdit(){
  if(editing.dirty&&!await ask('แทนที่ร่างด้วยสำเนา','ร่างปัจจุบันจะหายไป ไฟล์บนเซิร์ฟเวอร์ยังคงเดิม','เปิดสำเนา'))return;
  const loaded=await editorTask(async()=>{
    const text=await api.EditorVersion(editing.doc.Path,$('editHistory').value);
    const parts=splitDocument(text);
    Object.assign(editing,parts);
    editing.cm.setValue(parts.value);
    editing.cm.clearHistory();
    editChanged();
    if(!editing.dirty)editNotice('สำเนาตรงกับฉบับที่เปิด');
    return true;
  });
  if(loaded&&editing.dirty)reviewEdit();
}
function wireEditor(){
  $('configs').onclick=configMenu;
  $('editBack').onclick=()=>exitEditor();
  $('editorDialog').oncancel=e=>{e.preventDefault();exitEditor();};
  $('editorDialog').addEventListener('keydown',e=>{
    if(e.key==='Escape'){
      e.preventDefault();e.stopPropagation();
      if(!e.repeat)exitEditor();
      return;
    }
    if(e.ctrlKey||e.metaKey){
      const k=e.key.toLowerCase();
      if(k==='s'||k==='f'){
        e.preventDefault();e.stopPropagation();
        if(k==='s')reviewEdit();else if(!editing.review)focusEditSearch();
      }
    }
  },true);
  $('editQuery').onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();findInEditor(e.shiftKey);}};
  $('editNext').onclick=()=>findInEditor(false);
  $('editPrev').onclick=()=>findInEditor(true);
  $('editUndo').onclick=()=>editing.cm.undo();
  $('editRedo').onclick=()=>editing.cm.redo();
  $('editReview').onclick=reviewEdit;
  $('editSave').onclick=saveEdit;
  $('editRestore').onclick=restoreEdit;
  $('editReload').onclick=async()=>{
    if(editing.dirty&&!await ask('อ่านไฟล์ใหม่','ยืนยันการทิ้งร่างปัจจุบันและอ่านไฟล์จากเซิร์ฟเวอร์อีกครั้ง','อ่านใหม่'))return;
    editorTask(async()=>{
      setDocument(await api.OpenEditor(editing.doc.Path,editing.sudo));
      editing.cm.focus();
      editNotice('อ่านไฟล์จากเซิร์ฟเวอร์แล้ว');
    });
  };
  $('editCheck').onclick=()=>exitEditor(true);
}
