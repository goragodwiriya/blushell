'use strict';
const hostingGroups={
 web:['เว็บไซต์','เว็บใหม่ใช้ Nginx หรือ Apache ของระบบบน Debian/Ubuntu แยกจากเว็บที่ BluHost ดูแล','โดเมน|เจ้าของ / ระบบ|PHP|สถานะ|SSL|ที่มา'],
 customers:['ลูกค้าและโควตา','รายชื่อลูกค้าและโควตาจาก BluHost · งานด้านล่างเปลี่ยนเฉพาะบัญชี Linux','ลูกค้า|Linux|สถานะ|โดเมน|ฐาน|เมล|ดิสก์ MB|หมดอายุ|SFTP'],
 runtime:['PHP-FPM','ตั้งค่าที่มีผลต่อทุกเว็บของ PHP-FPM รุ่นที่เลือกใน /etc/php','รุ่น|FPM|CLI'],
 dns:['โดเมนและ DNS','โดเมนและเรคคอร์ดของ BluHost · ตรวจโซน BIND ของระบบก่อนโหลดใหม่','โดเมน|ชนิด|www|ชื่อ|เรคคอร์ด|ค่า|TTL|ลำดับ'],
 ssl:['SSL / HTTPS','ออกและต่ออายุใบรับรองผ่าน Certbot ของระบบ','โดเมน|ผู้ออก|สถานะ|หมดอายุ UTC|ต่ออายุ'],
 db:['ฐานข้อมูล','จัดการ MariaDB และ PostgreSQL ตามสิทธิ์ของบัญชีบนเครื่อง','ชื่อฐาน|ลูกค้า|Charset|ขนาด B'],
 mail:['อีเมล','ดูโควตากล่องจดหมายและจัดการคิว Postfix ทีละรายการ','อีเมล|เปิดใช้|โควตา MB|เมลโดเมน'],
 backup:['สำรองและกู้คืน','ชุดสำรองของ Desktop อยู่ใน ~/blu-backups แยกจากชุดสำรองของ BluHost','ชื่อชุด|ประเภท'],
 security:['ความปลอดภัย','ตรวจ SSH, UFW และ Fail2ban · ตารางแสดงเหตุการณ์ของ BluHost','เวลา UTC|ผู้ใช้|งาน|ผล'],
 logs:['ทราฟฟิกและ Log','สถิติรายวันของ BluHost และบันทึกจากบริการของระบบ','โดเมน|วันที่|คำขอ|ผู้เข้าชม|4xx|5xx|ขนาด B'],
 jobs:['งานระบบ','งานตามเวลาของ BluHost และการจัดการ Cron, systemd และแพ็กเกจของระบบ','งาน|กำหนดเวลา|เปิดใช้|ล่าสุด UTC|ผล']
};
const fieldSpecs={
 engine:['เว็บเซิร์ฟเวอร์',['nginx','apache2']],plugin:['ปลั๊กอิน Certbot',['nginx','apache']],
 fqdn:['ชื่อเรคคอร์ดเต็ม','www.example.com'],ip:['ที่อยู่ IPv4 หรือ IPv6','192.0.2.1'],ttl:['TTL (60–86400 วินาที)','300'],
 domain:['ชื่อโดเมน','example.com'],alias:['ชื่อโดเมนเพิ่ม','www.example.com'],user:['บัญชี Linux','deploy'],version:['เวอร์ชัน PHP','8.4'],
 port:['พอร์ตแอปบน 127.0.0.1','3000'],path:['พาธเต็มของโฟลเดอร์','/var/www/example'],date:['วันหมดอายุในอนาคต','YYYY-MM-DD'],
 memory:['memory_limit (MiB)','256'],upload:['upload_max_filesize (MiB)','64'],zone:['ชื่อไฟล์ใน /etc/bind','db.example.com'],
 record:['ชนิดเรคคอร์ด',['A','AAAA','CNAME','MX','TXT','SOA','NS','CAA']],database:['ชื่อฐานข้อมูล','shop'],dbuser:['บัญชีฐานข้อมูล @localhost','shopuser'],
 grant:['สิทธิ์',['SELECT','SELECT,INSERT,UPDATE,DELETE','ALL PRIVILEGES']],queue:['Postfix Queue ID','A13EF549A'],email:['กล่องจดหมาย','info@example.com'],
 name:['ชื่อชุดสำรอง (ระบบจะเติมรหัสท้ายชื่อ)','shop'],backup:['ชื่อชุดพร้อมรหัส','shop.2Qw9dc4J'],webport:['พอร์ต TCP',['443','80']],jail:['ชื่อ Jail','sshd'],
 log:['ไฟล์ใน /var/log',['auth.log','syslog','mail.log','ufw.log','fail2ban.log','mysql/error.log','nginx/access.log','nginx/error.log','apache2/access.log','apache2/error.log','letsencrypt/letsencrypt.log']]
};
const taskNotes={
 'new-static':'ใช้บัญชี Linux ที่มีอยู่เป็นเจ้าของโฟลเดอร์ public ใหม่ใต้ /var/www/blu-โดเมน',
 'new-php':'ใช้ PHP-FPM ของระบบร่วมกัน เหมาะกับเว็บที่อยู่ภายใต้ความไว้วางใจเดียวกัน',
 'new-proxy':'ชี้ไปยัง HTTP บน 127.0.0.1 เฉพาะพอร์ตแอปที่ตั้งใจให้เข้าถึงจากภายนอก',
 'dns-add':'สำหรับโซนที่เปิด Dynamic Update ด้วยคีย์ local ของ BIND เท่านั้น ไม่แก้ข้อมูลใน BluHost',
 'dns-remove':'ลบเฉพาะ IP ที่ตรงในโซน Dynamic Update ของเครื่องนี้ ไม่แก้ข้อมูลใน BluHost',
 'site-port':'ระบุพอร์ต HTTP ของแอปที่อนุญาตให้เข้าถึงจากภายนอก',
 'site-off':'หลังปิด เว็บเซิร์ฟเวอร์อาจส่งคำขอไปยังเว็บเริ่มต้น ตรวจชื่อโดเมนและเว็บเริ่มต้นก่อน',
 'site-alias':'ต้องจัดการ DNS และใบรับรองสำหรับชื่อใหม่แยกต่างหาก',
 'customer-add':'สร้างผู้ใช้พร้อม nologin และตั้งรหัสใน Terminal การใช้ SFTP และการจำกัดโฟลเดอร์ขึ้นกับ sshd',
 'ssl-issue':'Certbot อาจแก้ไฟล์เว็บและติดต่อผู้ให้บริการใบรับรอง ตรวจสอบ DNS ก่อน',
 'db-restore':'ใช้เฉพาะ SQL ที่เชื่อถือได้ ไฟล์อาจมีคำสั่งที่มีผลต่อฐานอื่น',
 'pg-restore':'กู้เฉพาะชุดที่เชื่อถือได้ เลือกชื่อฐานใหม่',
 'ufw-web':'อนุญาต TCP สำหรับทุกต้นทางตามกฎ UFW ของเครื่อง',
 'php-config':'เขียน 99-bludesktop.ini และโหลด FPM ใหม่ มีผลต่อทุก Pool ของรุ่นนี้'
};
let category='web',operations=[],inventory=null;
const exampleRows={
 web:[['shop.example.com','shop','8.4','active','forced','BluHost'],['api.example.com','nginx',null,'enabled',null,'Desktop']],
 customers:[['shop','shop','active',5,2,10,5120,null,1]],runtime:[['8.4','yes','yes']],
 dns:[['shop.example.com','primary',1,'@','A','192.0.2.10',3600,null]],ssl:[['shop.example.com','ACME','valid','2027-01-31',1]],
 db:[['shop','shop','utf8mb4',10240]],mail:[['info@shop.example.com',1,1024,1]],backup:[['shop.2Qw9dc4J','files']],
 security:[['2026-12-01 10:00','shop','site.list','ok']],logs:[['shop.example.com','2026-12-01',150,61,3,0,240000]],
 jobs:[['expiry','0 3 * * *',1,null,'ok']]
};
const inventoryByCategory=new Map();
function resetHosting(){
  inventoryByCategory.clear();
  inventory=null;category='web';
  $('inventoryTable').replaceChildren();$('inventoryNote').textContent='';
  $('findOperation').value='';$('taskFields').replaceChildren();
}
function wireHosting(){
  $('hostingTab').onclick=()=>run(async()=>{
    if(!operations.length)operations=await api.Operations();
    page('hostingPage');
    $('operationCount').textContent=operations.length+' งาน';
    if(!inventory)chooseCategory(category);
  });
  $('inventoryReload').onclick=()=>run(async()=>{
    const result=await api.Hosting(category);
    inventoryByCategory.set(category,result);
    inventory=result;
    renderInventory();
  });
  $('findOperation').oninput=renderOperations;
  $('taskCancel').onclick=()=>$('taskDialog').close();
}
function chooseCategory(id,query=''){
  category=id;
  inventory=inventoryByCategory.get(id)||(current?{Rows:[],Source:'pending'}:{Rows:exampleRows[id],Source:'sample'});
  $('findOperation').value=query;
  $('categories').replaceChildren();
  for(const [key,[title]] of Object.entries(hostingGroups)){
    const b=linkButton(title,()=>{if(category!==key){saveView();chooseCategory(key);}});
    b.dataset.categoryId=key;
    b.classList.toggle('chosen',id===key);
    b.append(element('span',operations.filter(o=>o.Group===key).length));
    $('categories').append(b);
  }
  $('categoryName').textContent=hostingGroups[id][0];
  $('categoryNote').textContent=hostingGroups[id][1];
  $('inventoryReload').hidden=!current;
  renderInventory();renderOperations();
}
function renderInventory(){
  const table=$('inventoryTable'),source=inventory.Source;
  table.replaceChildren();
  const messages={sample:'ข้อมูลตัวอย่าง',pending:'กดอ่านข้อมูลเพื่อดึงรายการผ่าน SSH',PANEL:'อ่าน BluHost แบบอ่านอย่างเดียว',NO_PANEL:'ไม่มีสิทธิ์อ่านหรือไม่พบ panel.db',UNAVAILABLE:'ตรวจสอบ SQLite และรุ่นฐานข้อมูล BluHost',system:'ข้อมูลจากระบบ'};
  $('inventoryNote').textContent=messages[source]+(source==='pending'?'':' · '+inventory.Rows.length+(inventory.More?'+':'')+' รายการ');
  if(!inventory.Rows.length)return;
  const header=table.createTHead().insertRow();
  for(const title of hostingGroups[category][2].split('|'))header.append(element('th',title));
  const body=table.createTBody();
  for(const row of inventory.Rows){
    const tr=body.insertRow(),values=inventoryValues(row);
    for(const [index,value] of row.entries()){
      const cell=tr.insertCell();
      if(!index&&values)cell.append(linkButton(String(value),()=>resourceActions(row,values)));
      else cell.textContent=value??'—';
    }
  }
  $('inventoryScroll').scrollTop=0;
}
function inventoryValues(row){
  switch(category){
    case 'customers':return row[1]?{user:row[1]}:null;
    case 'runtime':return {version:row[0]};
    case 'db':return {database:row[0]};
    case 'mail':return {email:row[0]};
    case 'backup':return {backup:row[0]};
    case 'dns':case 'ssl':return {domain:row[0]};
    case 'web':return row[5]==='Desktop'?{domain:row[0],engine:row[1]}:{domain:row[0]};
  }
}
function resourceActions(row,values){
  const items=[];
  const list={
    customers:['customer-info','customer-backups','customer-disk','customer-quota','customer-expiry','customer-cron','customer-password'],
    runtime:['php-modules','php-check','php-ini','php-reload','php-config'],
    db:['db-check','db-backup'],mail:['mail-quota'],
    backup:row[1]==='files'?['files-verify','files-restore']:row[1]==='MariaDB'?['db-restore']:row[1]==='PostgreSQL'?['pg-restore']:[],
    dns:['zone-query','zone-status','zone-test'],ssl:['ssl-show','ssl-dry','ssl-renew'],
    web:values.engine?['web-logs','site-alias','site-port','site-php',row[3]==='enabled'?'site-off':'site-on','zone-query','ssl-show','log-summary']:['zone-query','ssl-show']
  };
  for(const id of list[category]){
    const op=operations.find(o=>o.Code===id);
    if(op)items.push([op.Label,back=>taskForm(op,values,back)]);
  }
  if(current&&values.engine)items.push(['เปิดโฟลเดอร์เว็บ Static / PHP',()=>openFiles('/var/www/blu-'+values.domain+'/public')]);
  if(current&&values.engine)items.push(['ไฟล์ตั้งค่า',back=>showText('/etc/'+values.engine+'/sites-available/blu-'+values.domain+'.conf',back)]);
  if(current&&['nginx','apache2'].includes(values.engine)&&/^[a-z0-9.-]+$/i.test(values.domain)){
    items.push(['แก้ไขไฟล์ตั้งค่า',back=>openEditor('/etc/'+values.engine+'/sites-available/blu-'+values.domain+'.conf',back)]);
  }
  if(current&&category==='runtime'&&/^[0-9]+[.][0-9]+$/.test(values.version)){
    items.push(['แก้ไข php.ini ของ FPM',back=>openEditor('/etc/php/'+values.version+'/fpm/php.ini',back)]);
  }
  if(current&&category==='backup')items.push(['เปิดด้วย SFTP',()=>openFiles('blu-backups/'+row[0])]);
  if(items.length)choices(String(row[0]),items);
}
function renderOperations(){
  const container=$('operationList'),q=$('findOperation').value.trim().toLowerCase();
  container.replaceChildren();
  for(const op of operations){
    if(q?!(op.Label+' '+op.Code+' '+hostingGroups[op.Group][0]).toLowerCase().includes(q):op.Group!==category)continue;
    const button=linkButton(op.Label,()=>taskForm(op,{}));
    button.dataset.operation=op.Code;
    if(op.Write)button.prepend(element('span','◆','writeMark'));
    container.append(button);
  }
  if(!container.childElementCount)container.textContent='ไม่พบงานที่ค้นหา';
}
function taskForm(op,defaults,back=null){
  const fields=$('taskFields'),dialog=$('taskDialog');
  fields.replaceChildren();
  $('taskBack').hidden=!back;
  $('taskBack').onclick=back?()=>{dialog.close();back();}:null;
  const note=taskNotes[op.Code]||hostingGroups[op.Group][1];
  $('taskTitle').textContent=op.Label;
  $('taskInfo').textContent=note;
  for(const key of op.Fields.split(' ').filter(Boolean)){
    const [label,options]=fieldSpecs[key],row=element('label',label);
    const input=element(Array.isArray(options)?'select':'input');
    input.name=key;input.required=true;input.autocomplete='off';
    if(Array.isArray(options))for(const option of options)input.append(new Option(option,option));
    else input.placeholder=options;
    if(key==='date')input.type='date';
    if(defaults[key])input.value=defaults[key];
    row.append(input);fields.append(row);
  }
  const preview=()=>{
    const values=Object.fromEntries(new FormData($('taskForm')));
    if(dialog.open)dialog.close();
    action(op.Label,'host/'+op.Code,JSON.stringify(values),{...op,note},op.Fields?()=>taskForm(op,values,back):back);
  };
  $('taskForm').onsubmit=e=>{e.preventDefault();preview();};
  if(op.Fields)dialog.showModal();else preview();
}
