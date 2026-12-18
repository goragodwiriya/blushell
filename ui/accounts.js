'use strict';
const sampleDirectory={Panel:true,Self:'ubuntu',UIDMin:1000,UIDMax:60000,Accounts:[
  {Name:'example',UID:1003,GID:1003,Customer:'example',Status:'active',Sites:3,Groups:'example,sftp',Home:'/home/example',Shell:'/usr/sbin/nologin'},
  {Name:'studio',UID:1004,GID:1004,Customer:'studio',Status:'suspended',Sites:1,Groups:'studio',Home:'/home/studio',Shell:'/bin/false'},
  {Name:'ubuntu',UID:1000,GID:1000,Groups:'ubuntu,sudo,adm',Home:'/home/ubuntu',Shell:'/bin/bash',Sessions:1},
  {Name:'root',UID:0,GID:0,Groups:'root',Home:'/root',Shell:'/bin/bash'},
  {Name:'www-data',UID:33,GID:33,Groups:'www-data',Home:'/var/www',Shell:'/usr/sbin/nologin'},
  {Name:'deploy',UID:1001,GID:1001,Groups:'deploy',Home:'/home/deploy',Shell:'/bin/bash'}
]};
let directory=null, selection=null, accountFilter='all';
function viewAccounts(show){
  page(show?'accounts':'dashboard');
}
function resetAccounts(){
  page(data.TerminalOnly?'consolePage':'dashboard',false);
  directory=null;selection=null;accountFilter='all';
  $('findUser').value='';
  for(const id of ['userRows','accountFilters','userDetail','source','userTotal','none'])$(id).replaceChildren();
}
function showAccounts(refresh=false){
  viewAccounts(true);
  if(directory&&!refresh)return;
  if(!current){directory=sampleDirectory;renderAccounts();return;}
  run(async()=>{
    $('source').textContent='กำลังอ่านบัญชีผ่าน SSH…';
    try{
      directory=await api.Accounts();
      selection=directory.Accounts.find(a=>accountKey(a)===accountKey(selection));
      renderAccounts();
    }catch(err){
      $('source').textContent=directory?'แสดงข้อมูลจากการอ่านครั้งก่อน':'อ่านรายชื่อไม่ได้';
      throw err;
    }
  });
}
const categories={all:'ทั้งหมด',customer:'ลูกค้า',regular:'ผู้ใช้ทั่วไป',system:'ระบบ',important:'สิทธิ์สำคัญ',online:'มีเซสชัน'};
function tagged(a){return current?.customers?.includes(a.UID+':'+a.Name);}
function customer(a){return !!a.Customer||tagged(a);}
function kind(a){
  if(customer(a))return 'customer';
  if(a.UID===0)return 'root';
  return a.UID>=directory.UIDMin&&a.UID<=directory.UIDMax?'regular':'system';
}
function signals(a){
  return [a.UID===0?'UID 0':'',...(a.Groups||'').split(',').filter(g=>['sudo','wheel','docker','lxd','disk','admin'].includes(g))].filter(Boolean);
}
function matches(a,k){
  if(k==='all')return true;
  if(k==='online')return a.Sessions>0;
  if(k==='important')return signals(a).length>0;
  return k===kind(a);
}
function renderAccounts(){
  if(!directory)return;
  const all=directory.Accounts;
  const filters=$('accountFilters');filters.replaceChildren();
  for(const [k,label] of Object.entries(categories)){
    const b=element('button',label+' '+all.filter(a=>matches(a,k)).length,k===accountFilter?'active':'');
    b.dataset.category=k;
    b.onclick=()=>{if(accountFilter===k)return;saveView();accountFilter=k;selection=null;renderAccounts();};
    filters.append(b);
  }
  $('source').textContent=!current?'ข้อมูลตัวอย่าง':directory.Panel?'อ่านบัญชี Linux และลูกค้า BluPanel แล้ว':'อ่านได้เฉพาะ Linux · ไม่มีข้อมูลลูกค้า BluPanel หรือสิทธิ์ไม่เพียงพอ ติดป้ายลูกค้าเองได้ในโปรไฟล์';
  const query=$('findUser').value.trim().toLowerCase();
  const list=all.filter(a=>matches(a,accountFilter)&&[a.Name,a.Customer,a.Groups,a.UID,a.Shell].join(' ').toLowerCase().includes(query));
  function priority(a){return a.Name===directory.Self?0:customer(a)?1:signals(a).length?2:kind(a)==='regular'?3:4;}
  list.sort((a,b)=>priority(a)-priority(b)||a.Name.localeCompare(b.Name));
  if(!list.includes(selection))selection=list[0];
  $('userTotal').textContent=list.length+' / '+all.length;
  $('userRows').replaceChildren();
  $('none').textContent=list.length?'':'ไม่พบบัญชีตามเงื่อนไข';
  for(const a of list){
    const tr=element('tr');
    const name=element('td');
    const button=element('button',a.Name||a.Customer);
    const label=a.Name===directory.Self?'SSH ปัจจุบัน':a.Sessions?'มีเซสชัน':'';
    name.append(button);
    if(label)name.append(element('small',label));
    const type=element('td');
    type.append(element('span',categories[kind(a)]||'root',customer(a)?'badge active':'badge'));
    tr.append(name,element('td',a.UID>=0?a.UID:'—'),type,element('td',signals(a).join(', ')||'—'));
    tr.classList.toggle('selected',a===selection);
    tr.onclick=()=>{
      if(selection!==a)saveView();
      $('userRows').querySelector('.selected')?.classList.remove('selected');
      tr.classList.add('selected');selection=a;accountDetails();
    };
    $('userRows').append(tr);
  }
  accountDetails();
}
function accountDetails(){
  const a=selection, box=$('userDetail');
  box.replaceChildren();
  if(!a){box.append(element('p','เลือกบัญชีเพื่อดูรายละเอียด'));return;}
  box.append(element('h2',a.Name||a.Customer));
  const dl=element('dl');
  function detail(k,v){const group=element('div');group.append(element('dt',k),element('dd',v||'—'));dl.append(group);}
  if(a.Customer){
    const status={active:'ใช้งาน',suspended:'ระงับ',expired:'หมดอายุ'}[a.Status]||a.Status;
    detail('ลูกค้า BluPanel',a.Customer+' · '+status+' · '+a.Sites+' เว็บไซต์');
  }else if(tagged(a))detail('ประเภท','ลูกค้าที่ติดป้ายไว้บนเครื่องนี้');
  if(a.UID>=0){
    detail('UID / GID',a.UID+' / '+a.GID);
    detail('กลุ่มในเครื่อง',a.Groups);
    detail('Home',a.Home);
    detail('Shell',a.Shell);
    detail('เซสชันที่ who รายงาน',String(a.Sessions||0));
  }else detail('บัญชี Linux',a.Name?'ไม่พบใน /etc/passwd':'ยังไม่ผูกบัญชี');
  box.append(dl);
  if(current&&a.UID>=0)box.append(linkButton('จัดการบัญชี Linux',()=>userActions(a)));
  if(!a.Customer&&a.UID>0&&profiles.includes(current)){
    const tag=element('button',tagged(a)?'เอาป้ายลูกค้าออก':'ติดป้ายลูกค้าในโปรไฟล์');
    tag.onclick=()=>run(async()=>{
      const id=a.UID+':'+a.Name;
      const before=current.customers;
      current.customers=tagged(a)?before.filter(x=>x!==id):[...before,id];
      try{await api.SaveProfiles(profiles);}catch(e){current.customers=before;throw e;}
      renderAccounts();
    });
    box.append(tag);
  }
  box.append(element('p','ประเภทอิงช่วง UID และข้อมูลลูกค้า กลุ่มสำคัญเป็นจุดตรวจสอบเบื้องต้น สิทธิ์จริงขึ้นกับนโยบายของเครื่อง'));
}
