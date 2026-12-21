'use strict';
// Folder sizes: a tree of the folders and biggest files under /, biggest
// first. Each level is one read (sizes.go), kept until read again, so
// opening a folder a second time is instant. Only reads; a folder opens in
// the SFTP page for anything else.
let sizeRoot='/',sizeHost=null,sizeLoading='',sizeGen=0;
const sizeCache=new Map(),sizeOpen=new Set();
function sizeJoin(dir,name){return (dir==='/'?'':dir)+'/'+name;}
function sizeParent(p){const i=p.lastIndexOf('/');return i>0?p.slice(0,i):'/';}
function sizeText(bytes){
  const u=['B','KB','MB','GB','TB'];let i=0,n=Number(bytes)||0;
  while(n>=1024&&i<u.length-1){n/=1024;i++;}
  return (i?n.toFixed(n<10?1:0):n)+' '+u[i];
}
function sizeNode(tag,cls,...kids){
  const n=document.createElement(tag);if(cls)n.className=cls;
  for(const k of kids)if(k!=null&&k!==false)n.append(k);
  return n;
}
function resetSizes(){
  if(sizeLoading)api?.CancelFolderSizes?.();
  sizeRoot='/';sizeHost=null;sizeLoading='';sizeGen++;
  sizeCache.clear();sizeOpen.clear();
  $('sizeBody')?.replaceChildren();
}
function openSizes(dir){
  if(!needServer())return;
  if(sizeHost!==current){resetSizes();sizeHost=current;}
  dir=dir||sizeRoot;
  if(activePage==='sizePage'&&dir!==sizeRoot)saveView();
  if(activePage!=='sizePage')page('sizePage');
  if(dir!==sizeRoot)sizeOpen.clear();
  sizeRoot=dir;
  renderSizes();
  if(!sizeCache.has(dir)&&sizeLoading!==dir)loadSize(dir);
}
async function loadSize(dir){
  if(!api)return;
  const host=current,id=++sizeGen;
  sizeLoading=dir;renderSizes();
  try{
    const r=await api.FolderSizes(dir);
    if(id!==sizeGen||host!==current)return;
    sizeCache.set(dir,r);
  }catch(err){
    if(id===sizeGen&&host===current){sizeOpen.delete(dir);notify(String(err.message||err));}
  }finally{
    if(id===sizeGen){sizeLoading='';renderSizes();}
  }
}
function stopSize(){
  if(!sizeLoading)return;
  sizeOpen.delete(sizeLoading);
  sizeGen++;sizeLoading='';
  api.CancelFolderSizes();
  renderSizes();
}
// Reads the shown folder again, and forgets every level under it.
function reloadSizes(){
  const under=sizeRoot==='/'?'/':sizeRoot+'/';
  for(const k of [...sizeCache.keys()])if(k===sizeRoot||k.startsWith(under))sizeCache.delete(k);
  sizeOpen.clear();
  loadSize(sizeRoot);
}
function toggleSize(dir){
  if(sizeOpen.has(dir)){sizeOpen.delete(dir);renderSizes();return;}
  sizeOpen.add(dir);
  if(sizeCache.has(dir))renderSizes();else loadSize(dir);
}
function sizeTrail(root){
  const trail=sizeNode('div','sizeTrail');
  const parts=root.split('/').filter(Boolean);
  const crumbs=[['/','/'],...parts.map((p,i)=>[p,'/'+parts.slice(0,i+1).join('/')])];
  crumbs.forEach(([label,p],i)=>{
    if(i>1)trail.append(sizeNode('span','sep','/'));
    trail.append(i===crumbs.length-1?sizeNode('b',null,label):linkButton(label,()=>openSizes(p)));
  });
  return trail;
}
function sizeRows(dir,depth,out){
  const r=sizeCache.get(dir);
  const pad=n=>{n.style.paddingLeft=(10+depth*22)+'px';return n;};
  if(!r){
    if(sizeLoading===dir)out.push(pad(sizeNode('div','sizeRow sizeNote','กำลังอ่าน '+dir+' … ',linkButton('หยุด',stopSize))));
    return;
  }
  for(const e of r.Entries){
    const p=sizeJoin(dir,e.Name),open=e.Dir&&sizeOpen.has(p);
    const pct=r.Total&&!e.Mount?Math.round(e.Size*1000/r.Total)/10:0;
    const name=sizeNode('span','sizeName');
    if(e.Dir){
      const t=element('button',open?'▾':'▸','sizeToggle');t.type='button';t.onclick=()=>toggleSize(p);
      t.title=open?'ปิด':'เปิดดูข้างใน';t.setAttribute('aria-expanded',String(open));
      name.append(t,linkButton(e.Name,()=>toggleSize(p)));
    }else name.append(sizeNode('span','sizeToggle'),sizeNode('span','sizeFile',e.Name));
    if(e.Mount)name.append(' ',sizeNode('span','sizeTag','ดิสก์อื่น'));
    const bar=sizeNode('span','sizeBar'),fill=sizeNode('i');fill.style.width=Math.min(100,pct)+'%';bar.append(fill);
    const tools=sizeNode('span','sizeTools');
    if(e.Dir)tools.append(linkButton('เปิดที่นี่',()=>openSizes(p)));
    tools.append(linkButton('ไฟล์ SFTP',()=>openFiles(e.Dir?p:dir)));
    out.push(pad(sizeNode('div','sizeRow'+(e.Dir?'':' sizeIsFile'),name,
      sizeNode('span','sizeNum',e.Mount?'—':sizeText(e.Size)),
      e.Mount?sizeNode('small','muted','ไม่รวมในขนาดนี้'):sizeNode('span','sizeUse',bar,sizeNode('b',null,pct+'%')),tools)));
    if(open)sizeRows(p,depth+1,out);
  }
  if(r.Rest>0)out.push(pad(sizeNode('div','sizeRow sizeNote',sizeNode('span','sizeName',sizeNode('span','sizeToggle'),r.Cut?'โฟลเดอร์และไฟล์อื่นในชั้นนี้':'ไฟล์เล็กอื่นในชั้นนี้'),
    sizeNode('span','sizeNum',sizeText(r.Rest)),sizeNode('span'),sizeNode('span'))));
  if(!r.Entries.length)out.push(pad(sizeNode('div','sizeRow sizeNote','ว่าง')));
}
function renderSizes(){
  const box=$('sizeBody');
  if(!box)return;
  const root=sizeRoot,r=sizeCache.get(root);
  $('sizeUp').hidden=root==='/';
  $('sizeReload').textContent=sizeLoading?'หยุดอ่าน':'อ่านใหม่';
  const notes=[];
  if(r){
    notes.push('รวม '+sizeText(r.Total)+' บนดิสก์นี้ · อ่านใช้เวลา '+(r.Seconds<1?'ไม่ถึง 1':Math.round(r.Seconds))+' วินาที');
    if(!r.Root)notes.push('บัญชีนี้ไม่ใช่ root และใช้ sudo โดยไม่ใส่รหัสผ่านไม่ได้ จึงนับได้เฉพาะโฟลเดอร์ที่อ่านได้');
    else if(r.Partial)notes.push('มีบางโฟลเดอร์ที่อ่านไม่ได้ ตัวเลขจึงอาจน้อยกว่าจริง');
    if(r.Cut)notes.push('แสดงโฟลเดอร์ที่ใหญ่ที่สุด 200 โฟลเดอร์ และไฟล์ที่ใหญ่ที่สุด 20 ไฟล์ในแต่ละชั้น');
  }
  if(sizeLoading&&sizeLoading!==root)notes.push('กำลังอ่าน '+sizeLoading+' …');
  const rows=[];
  sizeRows(root,0,rows);
  box.replaceChildren(sizeTrail(root),...notes.map(n=>sizeNode('p','muted sizeInfo',n)),
    sizeNode('div','panel sizeTree',sizeNode('div','sizeRow sizeHead',sizeNode('span',null,'ชื่อ'),sizeNode('span','sizeNum','ขนาด'),sizeNode('span',null,'สัดส่วนในชั้นนี้'),sizeNode('span')),...rows));
  $('sizeStatus').textContent=sizeLoading?'กำลังอ่าน':'';
}
function wireSizes(){
  $('sizeTab').onclick=()=>openSizes();
  $('sizeUp').onclick=()=>openSizes(sizeParent(sizeRoot));
  $('sizeReload').onclick=()=>sizeLoading?stopSize():reloadSizes();
}
