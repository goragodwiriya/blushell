'use strict';
// Database manager for MariaDB and MySQL. Browsing is read-only; the SQL
// console is read-only unless "allow changes" is ticked and confirmed.
// SQL typed here stays in memory for this connection only.
let dbData=null,dbHost=null,dbName='',dbTableName='',dbMode='overview',dbTables=null,dbView=null,dbOffset=0,dbOrder='',dbDesc=false,dbGen=0;
const dbModes={tables:'ตาราง',rows:'ข้อมูล',structure:'โครงสร้าง',sql:'SQL'};
function dbSudo(){return $('dbSudo').checked;}
function dbCell(v){
  if(v===null||v===undefined)return element('i','NULL','dbNull');
  const td=document.createTextNode(v.length>400?v.slice(0,400)+'…':v);
  return td;
}
// grid renders a result. Header clicks sort when onSort is given.
function dbGrid(columns,rows,{onRow,onSort,sort}={}){
  const wrap=element('div',null,'dbScroll'),table=element('table',null,'dbGrid');
  const head=element('tr');
  for(const name of columns){
    const th=element('th',name);
    if(onSort){
      th.classList.add('sortable');
      if(sort?.[0]===name)th.dataset.sort=sort[1]?'▼':'▲';
      th.onclick=()=>onSort(name);
    }
    head.append(th);
  }
  const body=element('tbody');
  for(const row of rows){
    const tr=element('tr');
    row.forEach((v,i)=>{
      const td=element('td');
      td.append(dbCell(v));
      if(typeof v==='string'&&v.length>40)td.title=v.length>4000?v.slice(0,4000)+'…':v;
      if(i===0&&onRow){td.replaceChildren(linkButton(v??'NULL',()=>onRow(row)));}
      tr.append(td);
    });
    body.append(tr);
  }
  table.append(element('thead'),body);table.tHead.append(head);
  wrap.append(table);
  return wrap;
}
function dbCsv(columns,rows){
  const q=v=>v===null?'':/[",\n\r]/.test(v)?'"'+v.replaceAll('"','""')+'"':v;
  return [columns,...rows].map(r=>r.map(q).join(',')).join('\r\n')+'\r\n';
}
function dbSaveButton(name,columns,rows){
  const b=linkButton('บันทึก CSV',()=>run(async()=>{
    if(await api.SaveLog(name+'.csv',dbCsv(columns,rows)))notify('บันทึก CSV แล้ว');
  }));
  b.disabled=!rows.length;
  return b;
}
function dbOp(code,values,label){
  const op=operations.find(o=>o.Code===code);
  return op?linkButton(label||op.Label,()=>taskForm(op,values)):null;
}
function dbFind(name){return dbData?.Databases.find(d=>d.Name===name);}
function openDatabases(name=''){
  if(!needServer())return;
  if(activePage!=='dbPage')page('dbPage');
  if(dbHost!==current)return loadDatabases(name);
  if(name&&name!==dbName)selectDatabase(name);
  renderDatabases();
}
function loadDatabases(select=''){
  const host=current,id=++dbGen;
  run(async()=>{
    if(!operations.length)operations=await api.Operations();
    const data=await api.DBOverview(dbSudo());
    if(host!==current||id!==dbGen)return;
    dbData=data;dbHost=host;
    if(select&&dbFind(select))return selectDatabase(select,false,true);
    if(dbName&&!dbFind(dbName)){dbName='';dbTableName='';dbMode='overview';}
    renderDatabases();
  });
}
function selectDatabase(name,record=true,inRun=false){
  if(record)saveView();
  dbName=name;dbTableName='';dbTables=null;dbView=null;
  if(dbMode!=='sql')dbMode='tables';
  renderDatabases();
  if(dbMode==='tables')return loadTables(inRun);
}
function loadTables(inRun=false){
  const host=current,name=dbName,id=++dbGen;
  const work=async()=>{
    const reply=await api.DBTables(dbSudo(),name);
    if(host!==current||id!==dbGen||name!==dbName)return;
    dbTables=reply;
    renderDatabases();
  };
  return inRun?work():run(work);
}
function selectTable(name,mode='rows',record=true){
  if(record)saveView();
  dbTableName=name;dbMode=mode;dbOffset=0;dbOrder='';dbDesc=false;dbView=null;
  loadTable();
}
function loadTable(){
  const host=current,id=++dbGen,q={Sudo:dbSudo(),Database:dbName,Table:dbTableName,Offset:dbOffset,Order:dbOrder,Desc:dbDesc};
  renderDatabases();
  run(async()=>{
    const view=await api.DBTable(q);
    if(host!==current||id!==dbGen)return;
    dbView=view;
    renderDatabases();
  });
}
function setDbMode(mode){
  if(mode===dbMode)return;
  saveView();
  dbMode=mode;
  if(mode==='tables'&&!dbTables)return loadTables();
  if((mode==='rows'||mode==='structure')&&!dbView)return loadTable();
  renderDatabases();
  if(mode==='sql')$('dbQuery').focus();
}
function renderDbList(){
  const list=$('dbList'),q=$('dbFind').value.trim().toLowerCase();
  list.replaceChildren();
  if(!dbData)return;
  const sorted=[...dbData.Databases].sort((a,b)=>a.System-b.System||a.Name.localeCompare(b.Name));
  for(const d of sorted){
    if(q&&!(d.Name+' '+d.Owner).toLowerCase().includes(q))continue;
    const b=element('button',null,'dbItem'+(d.System?' system':'')+(d.Name===dbName?' selected':''));
    b.type='button';
    b.append(element('span',d.Name,'dbItemName'),element('small',[d.Owner,d.Tables+' ตาราง',logSize(d.Size)].filter(Boolean).join(' · ')));
    b.onclick=()=>{if(d.Name!==dbName||dbTableName||dbMode==='sql'){dbMode='tables';selectDatabase(d.Name);}};
    list.append(b);
  }
  if(!list.childElementCount)list.append(element('div',dbData.Databases.length?'ไม่พบฐานที่ค้นหา':'ไม่มีฐานข้อมูลที่บัญชีนี้เห็น','muted dbEmpty'));
}
function renderDbCrumb(){
  const crumb=$('dbCrumb');
  crumb.replaceChildren();
  const root=linkButton('ฐานข้อมูลทั้งหมด',()=>{saveView();dbName='';dbTableName='';dbMode='overview';renderDatabases();});
  crumb.append(root);
  if(dbName){
    crumb.append(element('span','›','sep'));
    crumb.append(dbTableName?linkButton(dbName,()=>{dbMode='tables';selectDatabase(dbName);}):element('b',dbName));
  }
  if(dbTableName)crumb.append(element('span','›','sep'),element('b',dbTableName));
  const tabs=$('dbTabs');
  tabs.replaceChildren();
  const modes=dbTableName?['rows','structure','tables','sql']:dbName?['tables','sql']:['overview','sql'];
  for(const mode of modes){
    const b=element('button',mode==='overview'?'ภาพรวม':dbModes[mode]);
    b.type='button';b.dataset.mode=mode;
    b.classList.toggle('active',mode===dbMode);
    b.onclick=()=>{
      if(mode==='tables'&&dbTableName){saveView();dbTableName='';dbView=null;dbMode='tables';if(!dbTables)return loadTables();return renderDatabases();}
      setDbMode(mode);
    };
    tabs.append(b);
  }
}
function dbActions(){
  const bar=$('dbActions');
  bar.replaceChildren();
  if(!dbData)return;
  if(dbName&&!dbFind(dbName)?.System){
    for(const b of [dbOp('db-backup',{database:dbName,name:dbName}),dbOp('db-check',{database:dbName}),
      dbName.includes('_')?null:dbOp('db-grant',{database:dbName})])if(b)bar.append(b);
  }else if(!dbName){
    const b=dbOp('db-new',{},'สร้างฐานข้อมูล');
    if(b)bar.append(b);
  }
}
function renderOverview(view){
  const d=dbData;
  view.append(element('h3','ฐานข้อมูล '+d.Databases.length+' ฐาน'+(d.Panel?' · เจ้าของจาก BluHost':'')));
  const rows=[...d.Databases].sort((a,b)=>a.System-b.System||a.Name.localeCompare(b.Name)).map(x=>[x.Name,x.Owner||(x.System?'ระบบ':''),String(x.Tables),logSize(x.Size),x.Charset]);
  view.append(dbGrid(['ชื่อฐาน','ลูกค้า','ตาราง','ขนาด','Charset'],rows,{onRow:r=>selectDatabase(r[0])}));
  view.append(element('h3','บัญชีฐานข้อมูล '+d.Accounts.length+' บัญชี'));
  if(!d.Accounts.length){view.append(element('p','บัญชีนี้อ่านรายชื่อใน mysql.user ไม่ได้','muted'));return;}
  const grants=operations.find(o=>o.Code==='db-grants');
  view.append(dbGrid(['บัญชี','Host','ลูกค้า'],d.Accounts.map(a=>[a.User,a.Host,a.Owner]),{
    onRow:grants?r=>r[1]==='localhost'&&/^[A-Za-z][A-Za-z0-9_]{0,30}$/.test(r[0])?taskForm(grants,{dbuser:r[0]}):notify('ดูสิทธิ์ได้เฉพาะบัญชี @localhost ที่ชื่อเป็นตัวอักษร ตัวเลข และ _'):null}));
}
function renderTables(view){
  if(!dbTables){view.append(element('p','กำลังอ่านรายการตาราง…','muted'));return;}
  if(dbTables.Error)view.append(element('p',dbTables.Error,'dbError'));
  const result=dbTables.Statements[0]?.Results[0];
  const rows=(result?.Rows||[]).map(r=>[r[0],r[1]==='VIEW'?'View':r[1]==='BASE TABLE'?'ตาราง':r[1],r[2]??'',r[3]===null?'':'≈ '+Number(r[3]).toLocaleString(),r[4]===null?'':logSize(Number(r[4])),r[5]??'',r[6]??'',r[7]??'']);
  view.append(element('h3',rows.length+' ตารางใน '+dbName));
  view.append(dbGrid(['ชื่อตาราง','ชนิด','Engine','แถว','ขนาด','Collation','แก้ไขล่าสุด','หมายเหตุ'],rows,{onRow:r=>selectTable(r[0])}));
}
function renderRows(view){
  const v=dbView;
  if(!v){view.append(element('p','กำลังอ่านข้อมูล…','muted'));return;}
  if(v.Error)view.append(element('p',v.Error,'dbError'));
  const columns=(v.Columns.Rows||[]).map(r=>r[0]);
  const rows=v.Rows.Rows||[];
  const pager=element('div',null,'dbPager');
  const prev=linkButton('‹ ก่อนหน้า',()=>{dbOffset=Math.max(0,dbOffset-100);loadTable();});
  const next=linkButton('ถัดไป ›',()=>{dbOffset+=100;loadTable();});
  prev.disabled=!dbOffset;next.disabled=!v.More;
  pager.append(element('span',rows.length?'แถว '+(dbOffset+1).toLocaleString()+'–'+(dbOffset+rows.length).toLocaleString():'ไม่มีแถว','muted'),prev,next,
    dbSaveButton(dbName+'.'+dbTableName,columns,rows),
    linkButton('เขียน SQL ของตารางนี้',()=>{
      const name='`'+dbTableName.replaceAll('`','``')+'`';
      if(!$('dbQuery').value.trim())$('dbQuery').value='SELECT * FROM '+name+' LIMIT 100;';
      setDbMode('sql');
    }));
  view.append(pager);
  view.append(dbGrid(columns,rows,{sort:[dbOrder,dbDesc],onSort:name=>{
    if(dbOrder===name)dbDesc=!dbDesc;else{dbOrder=name;dbDesc=false;}
    dbOffset=0;loadTable();
  }}));
  view.append(element('p','ข้อความยาวกว่า 2,000 ตัวอักษรถูกตัด และค่าไบนารีแสดงเป็นเลขฐานสิบหก 48 ไบต์แรก','muted dbNote'));
}
function renderStructure(view){
  const v=dbView;
  if(!v){view.append(element('p','กำลังอ่านโครงสร้าง…','muted'));return;}
  if(v.Error)view.append(element('p',v.Error,'dbError'));
  view.append(element('h3','คอลัมน์'));
  view.append(dbGrid(['ชื่อ','ชนิด','Null','Key','Default','Extra','หมายเหตุ'],(v.Columns.Rows||[]).map(r=>[r[0],r[1],r[3],r[4],r[5],r[6],r[7]])));
  view.append(element('h3','ดัชนี'));
  view.append((v.Indexes.Rows||[]).length?dbGrid(['ชื่อ','Unique','คอลัมน์','ชนิด'],v.Indexes.Rows):element('p','ไม่มีดัชนี','muted'));
  if(v.Create){view.append(element('h3','คำสั่งสร้าง'),element('pre',v.Create,'dbCreate'));}
}
function renderResults(reply){
  const box=$('dbResults');
  box.replaceChildren();
  if(!reply)return;
  const summary=[reply.Statements.filter(s=>s.Done).length+' / '+reply.Statements.length+' คำสั่ง',(reply.Elapsed/1000).toFixed(2)+' วินาที'];
  box.append(element('p',summary.join(' · '),'muted'));
  if(reply.Error)box.append(element('p',reply.Error,'dbError'));
  if(reply.Partial)box.append(element('p','ผลลัพธ์ยาวเกิน 8 MiB แสดงเฉพาะส่วนแรก','dbError'));
  reply.Statements.forEach((s,i)=>{
    const block=element('section',null,'dbResult'+(i===reply.Failed?' failed':s.Done?'':' skipped'));
    const head=element('div',null,'dbResultHead');
    const state=i===reply.Failed?'ผิดพลาด':!s.Done?'ไม่ได้เรียก':s.Affected>=0?'เปลี่ยน '+s.Affected.toLocaleString()+' แถว':'สำเร็จ';
    head.append(element('code',s.SQL.length>160?s.SQL.slice(0,160)+'…':s.SQL),element('span',state,'dbState'));
    block.append(head);
    s.Results.forEach((r,k)=>{
      if(!r.Columns.length){block.append(element('p','ไม่มีแถว','muted'));return;}
      const info=element('div',null,'dbPager');
      info.append(element('span',r.Rows.length.toLocaleString()+' แถว'+(r.Truncated?' (แสดง 1,000 แถวแรก)':''),'muted'),
        dbSaveButton((dbName||'query')+'-'+(i+1)+(k?'-'+(k+1):''),r.Columns,r.Rows));
      block.append(info,dbGrid(r.Columns,r.Rows));
    });
    box.append(block);
  });
}
function renderDatabases(){
  renderDbList();renderDbCrumb();dbActions();
  const view=$('dbView');
  view.replaceChildren();
  $('dbSql').hidden=dbMode!=='sql';
  view.hidden=dbMode==='sql';
  $('dbStatus').textContent=dbData?[dbData.Version?(/MariaDB/i.test(dbData.Version)?'MariaDB ':'MySQL ')+dbData.Version.replace(/-.*/,''):'',dbData.Error].filter(Boolean).join(' · '):'';
  $('dbTarget').textContent=dbName?'ฐาน '+dbName:'ไม่ได้เลือกฐาน (ใช้ชื่อเต็ม db.table)';
  if(!dbData){view.append(element('p','กำลังอ่านรายการฐานข้อมูล…','muted'));return;}
  if(dbMode==='overview')renderOverview(view);
  else if(dbMode==='tables')renderTables(view);
  else if(dbMode==='rows')renderRows(view);
  else if(dbMode==='structure')renderStructure(view);
}
async function runSql(){
  if(busy||!needServer())return;
  const sql=$('dbQuery').value,write=$('dbWrite').checked,host=current,name=dbName;
  if(!sql.trim())return notify('พิมพ์คำสั่ง SQL ก่อน');
  if(write){
    const ok=modal('เรียก SQL ที่แก้ไขข้อมูลได้',(name?'ฐาน '+name:'ไม่ได้เลือกฐาน')+' · คำสั่งมีผลทันทีและย้อนกลับไม่ได้ ตรวจเครื่องและคำสั่งก่อนยืนยัน · UPDATE และ DELETE ต้องมี WHERE ด้วยคีย์หรือ LIMIT','เรียก SQL');
    $('preview').textContent=sql;
    if(!await ok||host!==current)return;
  }
  run(async()=>{
    const reply=await api.DBQuery({Sudo:dbSudo(),Database:name,SQL:sql,Write:write});
    if(host!==current)return;
    renderResults(reply);
    if(write){dbTables=null;dbView=null;}
  });
}
function restoreDatabase(view){
  dbName=view.db;dbTableName=view.table;dbMode=view.mode;dbOffset=view.offset;dbOrder=view.order;dbDesc=view.desc;
  dbTables=null;dbView=null;
  if(dbMode==='tables')loadTables();
  else if(dbTableName&&dbMode!=='sql')loadTable();
  else renderDatabases();
}
function resetDatabase(){
  dbGen++;dbData=null;dbHost=null;dbName='';dbTableName='';dbMode='overview';dbTables=null;dbView=null;dbOffset=0;
  $('dbQuery').value='';$('dbWrite').checked=false;$('dbFind').value='';
  $('dbResults').replaceChildren();$('dbList').replaceChildren();$('dbView').replaceChildren();
}
function wireDatabase(){
  $('dbTab').onclick=()=>openDatabases();
  $('dbReload').onclick=()=>loadDatabases(dbName);
  $('dbSudo').onchange=()=>loadDatabases(dbName);
  $('dbFind').oninput=renderDbList;
  $('dbRun').onclick=runSql;
  $('dbQuery').onkeydown=e=>{if(e.key==='Enter'&&(e.ctrlKey||e.metaKey)){e.preventDefault();runSql();}};
  $('dbWrite').onchange=()=>$('dbRun').classList.toggle('danger',$('dbWrite').checked);
}
