// PUPPETEER_CORE can point to an existing installation of puppeteer-core.
const assert = require('node:assert/strict');
const {pathToFileURL}=require('node:url');
const {resolve}=require('node:path');
const {launch}=require(process.env.PUPPETEER_CORE || 'puppeteer-core');
(async()=>{
 const browser=await launch({executablePath:process.env.CHROME || '/usr/bin/google-chrome',headless:true});
 try{
  const page=await browser.newPage();
  const errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  await page.evaluateOnNewDocument(()=>{
   window.typed=[];
   const snapshot={Hostname:'web-01',OS:'Ubuntu 24.04 LTS',Kernel:'6.8.0-55-generic',Uptime:1075100,CPU:24.8,Cores:4,
    Memory:8388608,MemoryUsed:4739564,Disk:83886080,DiskUsed:26214400,Systemd:true,
    Services:['nginx','mariadb','redis-server'].map((name,i)=>({Name:name+'.service',State:i===2?'failed':'active',Detail:i===2?'failed':'running'}))};
   const accounts={Panel:true,Self:'ubuntu',UIDMin:1000,UIDMax:60000,Accounts:[
    {Name:'example',UID:1003,GID:1003,Customer:'example',Status:'active',Sites:3,Groups:'example,sftp',Home:'/home/example',Shell:'/usr/sbin/nologin'},
    {Name:'studio',UID:1004,GID:1004,Customer:'studio',Status:'suspended',Sites:1,Groups:'studio',Home:'/home/studio',Shell:'/bin/false'},
    {Name:'ubuntu',UID:1000,GID:1000,Groups:'ubuntu,sudo,adm',Home:'/home/ubuntu',Shell:'/bin/bash',Sessions:1},
    {Name:'root',UID:0,GID:0,Groups:'root',Home:'/root',Shell:'/bin/bash'},
    {Name:'www-data',UID:33,GID:33,Groups:'www-data',Home:'/var/www',Shell:'/usr/sbin/nologin'},
    {Name:'deploy',UID:1001,GID:1001,Groups:'deploy',Home:'/home/deploy',Shell:'/bin/bash'}]};
   const t=1797589200000000;
   window.batches=[];window.transferCalls=[];
   window.addBatch=o=>window.batches.push({ID:window.batches.length+1,Upload:false,Label:'',From:'',To:'',Overwrite:false,State:'queued',Files:0,Finished:0,Skipped:0,Failed:0,
     Bytes:0,Done:0,Moved:0,Current:'',Errors:[],Started:0,Ended:0,...o});
   window.events={};window.answers=[];
   // Go starts the root SFTP session on the first call with sudo, asking
   // for sudo's password, and ends it on the first call without.
   const needRoot='บัญชี SSH นี้ไม่มีสิทธิ์ทำรายการนี้ · ใช้ sudo เพื่อทำด้วยสิทธิ์ root';
   window.sudoAsked=0;
   window.rootSession=async sudo=>{
    if(!sudo){window.rootOpen=false;return;}
    if(window.rootOpen)return;
    window.sudoAsked++;
    const a=await new Promise(resolve=>{window.answered=resolve;
     window.emit('blu:prompt',{ID:60+window.sudoAsked,Host:'user@shell.test:22',Name:'sudo',Instruction:'',Questions:[{Text:'รหัสผ่าน sudo ของ user',Echo:false}],Sudo:true});});
    window.answered=null;
    if(!a.ok)throw 'ยกเลิกการใช้ sudo แล้ว';
    if(a.answers[0]!=='s3cret')throw 'รหัสผ่าน sudo ไม่ถูกต้อง';
    window.rootOpen=true;
   };
   window.emit=(name,data)=>(window.events[name]||[]).forEach(fn=>fn(data));
   window.runtime={ClipboardGetText:async()=>window.clipText,ClipboardSetText:async value=>window.clipText=value,
    EventsOn:(name,fn)=>(window.events[name]||=[]).push(fn)};
   window.go={main:{Desktop:{
    Operations:async()=>[
      {Group:'web',Code:'new-proxy',Label:'เพิ่ม Proxy',Fields:'engine domain port',Write:true,Sudo:true},
      {Group:'web',Code:'web-logs',Label:'ติดตาม Log',Fields:'engine domain',Write:false,Sudo:true},
      {Group:'db',Code:'db-list',Label:'รายชื่อฐาน MariaDB',Fields:'',Write:false,Sudo:true},
      {Group:'backup',Code:'db-backup',Label:'สำรอง MariaDB พร้อม SHA256',Fields:'database name',Write:true,Sudo:false},
      {Group:'db',Code:'db-grant',Label:'ให้สิทธิ์บัญชี MariaDB เดิม',Fields:'database dbuser grant',Write:true,Sudo:true}
    ],
    Hosting:async group=>{window.inventoryReads=(window.inventoryReads||0)+1;return {Source:'NO_PANEL',Rows:[['app.example.org','nginx',null,'enabled',null,'BluShell']]};},
    Tools:async()=>{window.probes=(window.probes||0)+1;return {space:true,versions:true};},
    Preview:async(action,target,admin)=>(admin?'sudo -- ':'')+(action==='space'?'df -hT':action+' '+target),
    OpenEditor:async(path,sudo)=>{if(path.includes('apache2.conf'))throw Error('missing');await window.rootSession(sudo);
      if(path.startsWith('/etc/ssl/private/')&&!sudo)throw needRoot;
      window.editorSudo=sudo;return window.remoteDoc||{Path:path,Text:'\uFEFFworker_connections 1024; # <b>test</b>\r\n',Revision:'r0',Mode:'-rw-r-----',Versions:[]};},
    SaveEditor:async(path,revision,text,sudo)=>{
      await window.rootSession(sudo);
      if(window.rootOnly&&!sudo)throw needRoot;
      window.savedSudo=sudo;
      const prev=await window.go.main.Desktop.OpenEditor(path);
      if(window.conflict||revision!==prev.Revision)throw Error('conflict');
      window.saves=[...(window.saves||[]),text];
      window.backup=prev.Text;
      return window.remoteDoc={...prev,Text:text,Revision:'r'+window.saves.length,Versions:[{ID:'prev',Saved:1,Bytes:20}]};
    },
    EditorVersion:async()=>window.backup,
    Files:async(dir,sudo)=>{
      await window.rootSession(sudo);
      if(dir==='/root'){
        if(!sudo)throw needRoot;
        return {Path:'/root',Entries:[{Name:'.bashrc',Regular:true,Mode:'-rw-r--r--',Size:10,Modified:1}]};
      }
      window.fileReads=(window.fileReads||0)+1;
      if(dir==='/missing')throw Error('missing directory');
      if(dir==='/sort')return {Path:'/sort',Entries:[
        {Name:'b.txt',Regular:true,Mode:'-rw-r--r--',Size:300,Modified:30},
        {Name:'a.txt',Regular:true,Mode:'-rw-r--r--',Size:1200,Modified:10},
        {Name:'z',Directory:true,Mode:'drwxr-xr-x',Size:4096,Modified:20},
        {Name:'y',Directory:true,Mode:'drwxr-xr-x',Size:4096,Modified:40}]};
      if(dir==='/big')return {Path:'/big',Total:30000,Entries:Array.from({length:2500},(_,i)=>({Name:'sess_'+i,Regular:true,Mode:'-rw-------',Size:1,Modified:1}))};
      return {Path:dir||'/home/user',Entries:[
        {Name:'<b>test</b>',Regular:true,Mode:'-rw-------',Size:512,Modified:1},
        {Name:'folder',Directory:true,Mode:'drwx------',Size:512,Modified:1}
      ]};
    },
    OpenShell:async(cols,rows,action)=>{
      if(window.simulateOpenFailure)throw Error('test connection failure');
      if(!cols||!rows)throw Error('bad size');
      window.opened=[...(window.opened||[]),action];return window.opened.length;
    },
    ShellWrite:async(id,data)=>window.typed.push([id,new TextDecoder().decode(Uint8Array.from(atob(data),c=>c.charCodeAt(0)))]),
    ShellRead:async id=>new Promise(resolve=>{(window.readers??={})[id]=resolve;}),
    SaveTerminalText:async(label,text)=>{window.savedText=[label,text];return true;},
    CloseShell:async()=>{},
    ResizeShell:async()=>{},
    Inspect:async p=>{
      window.inspected=[...(window.inspected||[]),p];
      const [Known,Source]=window.knownFor?.[p.Target.Host]||['',''];
      return {Fingerprint:p.Target.Host==='bastion.test'?'jump-pin':'pin',KeyType:'ssh-ed25519',Known,Source};
    },
    InspectVia:async(p,password,passphrase)=>{window.via=[p,password,passphrase];return {Fingerprint:'pin',KeyType:'ssh-ed25519',Known:'',Source:''};},
    ImportSources:async()=>[
      {ID:'ssh:web',Source:'~/.ssh/config',Name:'web',Target:{Host:'web.test',Port:22,User:'deploy'},Jump:{Host:'bastion.test',Port:22,User:'jump'},Key:'id_ed25519',Note:'',Ready:true,Suggest:true},
      {ID:'ssh:github.com',Source:'~/.ssh/config',Name:'github.com',Target:{Host:'github.com',Port:22,User:'git'},Jump:{Host:'',Port:0,User:''},Key:'id_ed25519',Note:'บัญชี git ของบริการ Git มักไม่มี Shell',Ready:true,Suggest:false},
      {ID:'putty:old',Source:'PuTTY',Name:'old <b>box</b>',Target:{Host:'old.test',Port:23,User:'u'},Jump:{Host:'',Port:0,User:''},Key:'',Note:'โปรโตคอล telnet ไม่ใช่ SSH',Ready:false,Suggest:false}],
    ImportHosts:async ids=>{
      window.importedIDs=ids;
      return ids.map(id=>id==='ssh:web'?{Target:{Host:'web.test',Port:22,User:'deploy'},Fingerprint:'',Jump:{Target:{Host:'bastion.test',Port:22,User:'jump'},Fingerprint:''},name:'web',rememberKey:true,passwordLogin:false,direct:false,customers:null}
        :{Target:{Host:'github.com',Port:22,User:'git'},Fingerprint:'',name:'github.com',rememberKey:true,passwordLogin:false,direct:false,customers:null});
    },
    Profiles:async legacy=>JSON.parse(sessionStorage.getItem('profiles'))||legacy,
    SaveProfiles:async list=>sessionStorage.setItem('profiles',JSON.stringify(list)),
    UploadFiles:async(dir,overwrite)=>{window.transferCalls.push(['files',dir,overwrite]);addBatch({Upload:true,Label:'a.txt',To:dir,Overwrite:overwrite,Files:1,Bytes:2048,Current:'a.txt'});return 1;},
    UploadFolder:async(dir,overwrite)=>{window.transferCalls.push(['folder',dir,overwrite]);addBatch({Upload:true,Label:'site',To:dir,Files:3,Bytes:4096,Fail:true});return 3;},
    UploadDropped:async(id,dir,overwrite)=>{window.transferCalls.push(['dropped',id,dir,overwrite]);addBatch({Upload:true,Label:'x.txt',To:dir,Files:1,Bytes:10});return 1;},
    DownloadFile:async(name,overwrite)=>{window.transferCalls.push(['file',name,overwrite]);addBatch({Label:name.split('/').pop(),From:'/',To:'/tmp/x',Files:1,Bytes:512});return true;},
    DownloadSelected:async(dir,names,overwrite)=>{window.transferCalls.push(['selected',dir,names,overwrite]);addBatch({Label:names.length+' รายการ',From:dir,To:'/home/me/Downloads',Files:2,Bytes:1024});return names.length;},
    Transfers:async()=>{
      for(const b of window.batches){
        if(b.State!=='running'||window.holdTransfer)continue;
        b.Done=Math.min(b.Bytes,b.Done+b.Bytes/2);b.Moved=b.Done;
        if(b.Done>=b.Bytes){b.Finished=b.Files;b.State=b.Fail?'failed':'done';b.Ended=Date.now();b.Current='';if(b.Fail){b.Failed=1;b.Errors=['site/a.txt: ไม่มีสิทธิ์'];}}
      }
      const next=window.batches.find(b=>b.State==='queued');
      if(next&&!window.batches.some(b=>b.State==='running')){next.State='running';next.Started=Date.now()-2000;}
      return window.batches.map(b=>({...b,Errors:[...b.Errors]}));
    },
    CancelTransfer:async id=>{const b=window.batches.find(b=>b.ID===id);if(b){b.State='canceled';b.Ended=Date.now();}},
    ClearTransfers:async()=>{window.batches=window.batches.filter(b=>['queued','running'].includes(b.State));},
    StartTunnel:async spec=>{
      if(spec.listen===1)throw 'เปิดพอร์ต 1 บนเครื่องนี้ไม่ได้ พอร์ตอาจถูกใช้อยู่ หรือต่ำกว่า 1024 ซึ่งต้องใช้สิทธิ์ผู้ดูแล';
      window.tunnelList=window.tunnelList||[];
      const s={ID:(window.tunnelSeq=(window.tunnelSeq||0)+1),Spec:spec,Address:'127.0.0.1:'+(spec.listen||40000+window.tunnelSeq),Running:true,Active:0,Total:0,Sent:0,Received:0,Error:''};
      window.tunnelList.push(s);
      return s;
    },
    StopTunnel:async id=>{window.tunnelList=window.tunnelList.filter(s=>s.ID!==id);},
    Tunnels:async()=>(window.tunnelList||[]).map(s=>Object.assign(s,{Active:1,Total:s.Total+1,Sent:s.Sent+2048,Received:s.Received+4096})),
    Pause:async()=>{},
    Accounts:async()=>accounts,
    ReadLog:async q=>{
      window.logReads=[...(window.logReads||[]),q];
      if(q.Source==='file')return q.Offset?{Entries:[{Level:-1,Text:'halfway done'}],Offset:40,Inode:'7'}:
        {Entries:[{Level:3,Text:'disk error'},{Level:-1,Text:'normal <b>line</b>'}],Offset:30,Inode:'7',Pending:'half'};
      if(q.Cursor)return {Entries:[{Time:t+3e6,Level:6,Source:'cron[2]',Text:'new entry'}],Cursor:'c4'};
      return {Entries:[{Time:t,Level:3,Source:'nginx[12]',Text:'bind() failed'},{Time:t+1e6,Level:4,Source:'php-fpm',Text:'slow'},{Time:t+2e6,Level:6,Source:'cron[1]',Text:'ok'}],
        Cursor:'c3',Warning:'Hint: limited'};
    },
    LogSites:async sudo=>{window.siteListSudo=sudo;const f=(Customer,Domain,Kind,Path,Readable=true)=>({Customer,User:Customer,Domain,Kind,Path,Size:100,Readable});
      return {Source:'PANEL',Sites:[{Customer:'shop',User:'shop',Domain:'blog.example.com'},{Customer:'shop',User:'shop',Domain:'shop.example.com'},{Customer:'studio',User:'studio',Domain:'studio.example.com'}],
        Files:[f('shop','','php-8.3-error','/home/shop/logs/php-8.3-error.log'),f('shop','shop.example.com','access','/home/shop/logs/shop.example.com/access.log'),
          f('shop','shop.example.com','error','/home/shop/logs/shop.example.com/error.log',false),f('shop','shop.example.com','access (1)','/home/shop/logs/shop.example.com/access.log.1'),
          f('studio','studio.example.com','error','/home/studio/logs/studio.example.com/error.log')]};},
    LogFiles:async()=>[{Path:'/var/log/auth.log',Size:10,Readable:false},{Path:'/var/log/syslog',Size:2048,Readable:true}],
    SaveLog:async(name,text)=>{window.savedLog=[name,text];return true;},
    DBOverview:async sudo=>{window.dbCalls=[...(window.dbCalls||[]),['overview',sudo]];return {Version:'10.11.14-MariaDB-0ubuntu0.24.04.1',Panel:true,Error:'',
      Databases:[{Name:'information_schema',Charset:'utf8mb3',Tables:80,Size:0,System:true,Owner:''},{Name:'shop_db',Charset:'utf8mb4',Tables:2,Size:2097152,Owner:'shop',System:false},{Name:'blog',Charset:'utf8mb4',Tables:1,Size:1024,Owner:'',System:false}],
      Accounts:[{User:'shop',Host:'localhost',Owner:'shop'},{User:'root',Host:'localhost',Owner:''}]};},
    DBTables:async(sudo,db)=>{window.dbCalls.push(['tables',db]);return {Failed:-1,Statements:[{SQL:'tables',Done:true,Affected:-1,Results:[{Columns:['name','type','engine','row_estimate','size','collation','updated','comment'],
      Rows:[['orders','BASE TABLE','InnoDB','1200','65536','utf8mb4_general_ci','2026-12-18 10:00:00',''],['v_sales','VIEW',null,null,null,null,null,'VIEW']]}]}]};},
    DBTable:async q=>{window.dbCalls.push(['table',q.Table,q.Offset,q.Order,q.Desc]);return {Error:'',More:q.Offset===0,Create:'CREATE TABLE `orders` (`id` int)',
      Columns:{Columns:[],Rows:[['id','int(11)','int','NO','PRI',null,'auto_increment',''],['note','text','text','YES','',null,'','<b>x</b>']]},
      Indexes:{Columns:['name','unique','columns','type'],Rows:[['PRIMARY','UNIQUE','id','BTREE']]},
      Rows:{Columns:['id','note'],Rows:[[String(q.Offset+1),null],[String(q.Offset+2),'<i class=injected>x</i>']]}};},
    DBQuery:async q=>{window.dbQueries=[...(window.dbQueries||[]),q];return {Failed:1,Error:"ERROR 1146 (42S02): Table 'shop_db.nope' doesn't exist",Elapsed:120,Partial:false,Statements:[
      {SQL:'SELECT id FROM orders',Done:true,Affected:-1,Results:[{Columns:['id'],Rows:[['1'],[null]],Truncated:false}]},{SQL:'SELECT * FROM nope',Done:false,Affected:-1,Results:[]}]};},
    FolderSizes:async dir=>{window.sizeReads=[...(window.sizeReads||[]),dir];
      const t={'/':{Total:30e9,Entries:[{Name:'home',Size:20e9,Dir:true},{Name:'var',Size:8e9,Dir:true},{Name:'swap.img',Size:1e9},{Name:'mnt',Size:0,Dir:true,Mount:true}],Rest:1e9,Root:true,Seconds:2},
        '/home':{Total:20e9,Entries:[{Name:'bpo',Size:19e9,Dir:true}],Rest:1e9,Root:true,Seconds:0.4}}[dir];
      if(!t)throw Error('ไม่พบโฟลเดอร์นี้ หรือบัญชีนี้เข้าไม่ได้');
      return {Path:dir,Cut:false,Partial:false,...t};},
    CancelFolderSizes:async()=>{},
    CheckHealth:async sudo=>{window.healthChecks=[...(window.healthChecks||[]),sudo];return {Root:false,Checked:1766059200,Skipped:['ค่าตั้ง SSH'],Findings:[
      {ID:'failed:nginx.service',Level:'critical',Group:'services',Title:'บริการขัดข้อง: nginx',Detail:'หยุดด้วยข้อผิดพลาด',Evidence:['bind() failed <b>'],
        Fixes:[{Label:'เริ่มใหม่',Kind:'command',Code:'health/restart',Target:'nginx.service',Write:true},{Label:'เปิดใน Log',Kind:'log',Code:'journal',Unit:'nginx.service'}]},
      {ID:'cert:a.example.com',Level:'warning',Group:'web',Title:'ใบรับรองใกล้หมดอายุ',Fixes:[{Label:'เปิด Log ของ certbot',Kind:'log',Target:'/var/log/letsencrypt/letsencrypt.log'}]},
      {ID:'fail2ban',Level:'info',Group:'security',Title:'ไม่ได้ติดตั้ง Fail2ban'},
      {ID:'memory',Level:'ok',Group:'system',Title:'หน่วยความจำ',Detail:'เหลือใช้ได้ 80%'}]};},
    Tick:async process=>{
      window.ticks=(window.ticks||0)+1;
      if(process)window.proc=true;
      return {CPU:window.ticks,DiskIO:window.ticks>1?{Read:1024,Write:2097152,Busy:42.5,Device:'nvme0n1'}:null,Receive:100,Transmit:80,Memory:1000,MemoryUsed:300,
        Swap:0,Load:['1','2','3'],Uptime:500,
        Processes:process?[{Name:'test-job',PID:4,CPU:12,Memory:8}]:null};
    },
    SavedKey:async()=>sessionStorage.getItem('key')||'',
    ChooseKey:async()=>'id_test',
    Answer:async(id,answers,ok)=>{window.answers.push([id,answers,ok]);window.answered?.({answers,ok});return true;},
    Login:async(p,remember,password,direct,passphrase)=>{
     window.loginProfile=p;
     if(window.askCode){
      // Go waits inside Login for the window's answer to the server's question.
      window.askCode=false;
      const a=await new Promise(resolve=>{window.answered=resolve;
       window.emit('blu:prompt',{ID:41,Host:p.Target.User+'@'+p.Target.Host+':'+p.Target.Port,Name:'',Instruction:'Two-factor login',Questions:[{Text:'Verification code: ',Echo:false}]});});
      window.answered=null;
      if(!a.ok)throw 'ยกเลิกการยืนยันตัวตนแล้ว';
      if(a.answers[0]!=='123456')throw 'เข้าสู่ระบบ SSH ไม่สำเร็จ';
     }
     // Wails rejects with the Go error text, as a plain string.
     if(window.lockedKey&&!password){
      if(!passphrase)throw 'กุญแจนี้เข้ารหัสอยู่ กรุณาใส่รหัสผ่านของกุญแจ';
      if(passphrase!=='key-pass')throw 'รหัสผ่านของกุญแจไม่ถูกต้อง';
      window.lockedKey=false;
     }
     if(direct&&password!=='sample-password')throw Error('bad password');
     if(direct)return {Hostname:'test-host',TerminalOnly:true,Services:null};
     if(remember)sessionStorage.setItem('key','id_test');
     return {...snapshot,Hostname:'test-host'};
    },
    ForgetKey:async()=>sessionStorage.removeItem('key'),
    Disconnect:async()=>{}
   }}};
  });
  await page.goto(pathToFileURL(resolve('ui/index.html')).href);
  const navKey=async direction=>{
    await page.keyboard.down('Alt');
    await page.keyboard.press(direction);
    await page.keyboard.up('Alt');
  };
  assert.equal(await page.$eval('#navBack',b=>b.disabled),true);
  // Without a connection the app shows no server data, not even an example.
  const shown=sel=>page.$eval(sel,n=>!n.hidden&&getComputedStyle(n).display!=='none');
  assert.equal(await shown('#welcome'),true);
  assert.equal(await shown('#meters'),false);
  assert.equal(await shown('#noServers'),true);
  for(const id of ['#users','#healthTab','#sizeTab','#dbTab','#fileTab','#logTab','#termTab','#disconnect','#refresh'])assert.equal(await shown(id),false,id);
  assert.equal(await page.$eval('#mode',n=>n.textContent),'ยังไม่เชื่อมต่อ');
  assert.doesNotMatch(await page.evaluate(()=>document.body.innerText),/web-01|ข้อมูลตัวอย่าง|192\.0\.2\.10/);
  await page.click('#welcomeHosting');
  await page.waitForSelector('[data-operation=new-proxy]');
  assert.equal(await page.$eval('#inventoryNote',n=>n.textContent),'เชื่อมต่อเซิร์ฟเวอร์เพื่ออ่านรายการ');
  assert.equal(await page.$eval('#inventoryTable',n=>n.childElementCount),0);
  assert.equal(await shown('#inventoryReload'),false);
  await page.click('#overview');
  // Import: Go lists ~/.ssh/config and PuTTY entries; nothing is pinned yet.
  await page.click('#importOpen');
  await page.waitForSelector('#importDialog[open]');
  assert.equal(await page.$$eval('#importList .importRow',r=>r.length),3);
  assert.deepEqual(await page.$$eval('#importList input',l=>l.map(b=>[b.checked,b.disabled])),[[true,false],[false,false],[false,true]]);
  assert.equal(await page.$eval('#importApply',n=>n.textContent),'นำเข้า 1 เครื่อง');
  assert.match(await page.$eval('#importList .importRow',n=>n.textContent),/deploy@web\.test:22 · ผ่าน jump@bastion\.test:22 · กุญแจ id_ed25519/);
  assert.match(await page.$eval('#importList .importRow:last-child',n=>n.textContent),/old <b>box<\/b>PuTTY.*โปรโตคอล telnet/);
  assert.equal(await page.$('#importList b'),null);
  await page.click('#importAll');
  assert.equal(await page.$eval('#importApply',n=>n.textContent),'นำเข้า 2 เครื่อง');
  await page.click('#importAll');
  await page.click('#importForm [type=submit]');
  assert.equal(await page.$eval('#importError',n=>n.textContent),'เลือกเครื่องที่ต้องการนำเข้า');
  await page.click('#importList .importRow input');
  await page.click('#importForm [type=submit]');
  await page.waitForSelector('#importDialog',{hidden:true});
  assert.deepEqual(await page.evaluate(()=>window.importedIDs),['ssh:web']);
  assert.equal(await page.$eval('#servers .item',n=>n.textContent),'webdeploy · 22 · ผ่าน bastion.test · รอยืนยัน Host Key');
  assert.match(await page.$eval('#notice',n=>n.textContent),/^นำเข้า 1 เครื่องแล้ว/);
  assert.equal(JSON.parse(await page.evaluate(()=>sessionStorage.profiles))[0].Fingerprint,'');
  // An imported server behind a jump host: pin the jump host, log in to it to
  // read the server's key, then confirm and connect.
  await page.evaluate(()=>window.knownFor={'bastion.test':['match','~/.ssh/known_hosts']});
  await page.click('#servers .item');
  await page.waitForSelector('#dialog[open]');
  assert.equal(await page.$eval('#dialogTitle',n=>n.textContent),'ยืนยันเครื่องที่นำเข้า');
  assert.equal(await page.$eval('#jump',n=>n.value),'jump@bastion.test:22');
  await page.click('#next');
  await page.waitForSelector('#jumpPrint',{visible:true});
  assert.deepEqual(await page.evaluate(()=>window.inspected.at(-1)),{Target:{Host:'bastion.test',Port:22,User:'jump'}});
  assert.equal(await page.$eval('#jumpKnown',n=>n.textContent),'✓ ตรงกับ Host Key ที่เครื่องนี้เชื่อถือใน ~/.ssh/known_hosts');
  assert.equal(await page.$eval('#fingerprint',n=>n.textContent),'อ่านได้หลังยืนยันตัวตนกับ Jump host');
  assert.equal(await shown('#confirmRow'),false);
  assert.equal(await page.$eval('#next',n=>n.textContent),'ตรวจสอบผ่าน Jump host');
  await page.click('#choose');
  await page.click('#next');
  await page.waitForFunction(()=>document.getElementById('fingerprint').textContent==='pin');
  assert.deepEqual(await page.evaluate(()=>window.via),[{Target:{Host:'web.test',User:'deploy',Port:22},Fingerprint:'',KeyType:'',Jump:{Target:{Host:'bastion.test',Port:22,User:'jump'},Fingerprint:'jump-pin',KeyType:'ssh-ed25519'}},'','']);
  assert.equal(await shown('#confirmRow'),true);
  assert.equal(await page.$eval('#next',n=>n.textContent),'เชื่อมต่อ');
  await page.click('#next');
  assert.equal(await page.$eval('#dialog',n=>n.open),true);
  await page.click('#confirmed');
  await page.click('#next');
  await page.waitForSelector('#dialog',{hidden:true});
  assert.deepEqual(await page.evaluate(()=>window.loginProfile),{Target:{Host:'web.test',User:'deploy',Port:22},Fingerprint:'pin',KeyType:'ssh-ed25519',Jump:{Target:{Host:'bastion.test',Port:22,User:'jump'},Fingerprint:'jump-pin',KeyType:'ssh-ed25519'}});
  const stored=JSON.parse(await page.evaluate(()=>sessionStorage.profiles));
  assert.equal(stored.length,1);
  assert.deepEqual([stored[0].name,stored[0].Fingerprint,stored[0].KeyType,stored[0].Jump.Fingerprint],['web','pin','ssh-ed25519','jump-pin']);
  assert.equal(await page.$eval('#servers .item',n=>n.textContent),'webdeploy · 22 · ผ่าน bastion.test');
  await page.click('#disconnect');
  await page.waitForFunction(()=>!current&&!busy);
  // A known_hosts conflict is spelled out, and the box must be ticked.
  await page.evaluate(()=>window.knownFor={'other.test':['other','PuTTY']});
  await page.click('#add');
  await page.type('#address','other.test');
  await page.type('#user','user');
  await page.click('#next');
  await page.waitForSelector('#known',{visible:true});
  assert.match(await page.$eval('#known',n=>n.textContent),/^PuTTY บันทึก Host Key อื่นไว้สำหรับที่อยู่นี้/);
  assert.equal(await page.$eval('#known',n=>n.className),'known other');
  assert.equal(await page.$eval('#confirmed',n=>n.required),true);
  await page.click('#cancel');
  await page.click('#servers .more');
  await page.click('#remove');
  await page.click('#apply');
  await page.waitForSelector('#noServers',{visible:true});
  await page.evaluate(()=>{window.ticks=0;window.knownFor={};window.inspected=[];});
  await page.click('#add');
  await page.type('#address','node.test');
  await page.type('#user','user');
  await page.click('#next');
  await page.waitForSelector('#choose',{visible:true});
  await page.click('#confirmed');
  await page.click('#choose');
  assert.equal(await page.$('#pass'),null);
  await page.click('#next');
  await page.waitForSelector('#servers button');
  assert.equal(await page.evaluate(()=>JSON.stringify(localStorage).includes('sample-password')),false);
  await page.reload();
  await page.waitForSelector('#servers button');
  assert.equal(await shown('#passphraseRow'),false);
  // An encrypted key: quick connect stops at the passphrase, which is never kept.
  await page.evaluate(()=>window.lockedKey=true);
  await page.click('#servers button');
  await page.waitForSelector('#passphraseRow',{visible:true});
  assert.equal(await page.$eval('#error',n=>n.textContent),'กุญแจนี้เข้ารหัสอยู่ กรุณาใส่รหัสผ่านของกุญแจ');
  await page.waitForFunction(()=>document.activeElement?.id==='passphrase');
  await page.type('#passphrase','nope');
  await page.keyboard.press('Enter');
  await page.waitForFunction(()=>document.querySelector('#error').textContent==='รหัสผ่านของกุญแจไม่ถูกต้อง');
  assert.equal(await page.$eval('#passphrase',n=>n.value),'');
  assert.equal(await shown('#passphraseRow'),true);
  await page.type('#passphrase','key-pass');
  await page.click('#next');
  await page.waitForFunction(()=>window.ticks>=2);
  assert.equal(await page.$eval('#passphrase',n=>n.value),'');
  assert.equal(await page.$eval('#passphraseRow',n=>n.hidden),true);
  assert.equal(await page.evaluate(()=>JSON.stringify([localStorage,sessionStorage]).includes('key-pass')),false);
  assert.equal(await page.evaluate(()=>pollDelay()),1000);
  assert.equal(await page.$eval('#navBack',b=>b.disabled),true);
  assert.equal(await page.$eval('#readRate',n=>n.textContent),'1.0 KiB/s');
  assert.equal(await page.$eval('#writeRate',n=>n.textContent),'2.0 MiB/s');
  assert.match(await page.$eval('#diskBusy',n=>n.textContent),/nvme0n1.*42.5%/);
  assert.match(await page.$eval('#readPlot',n=>n.getAttribute('d')),/^M/);
  assert.match(await page.$eval('#writePlot',n=>n.getAttribute('d')),/^M/);
  assert.equal(await page.$eval('#dialog',n=>n.open),false);
  assert.equal(await page.evaluate(()=>window.proc),undefined);
  assert.equal(await shown('#welcome'),false);
  assert.equal(await shown('#noServers'),false);
  // Port forwarding: a saved tunnel reopens at login, others last one session.
  await page.click('#tunnelTab');
  assert.match(await page.$eval('#tunnelNote',n=>n.textContent),/ยังไม่มี Port forwarding/);
  assert.equal(await page.$eval('#tunnelSave',n=>n.disabled),false);
  await page.click('#tunnelPresets .linkButton');
  assert.equal(await page.$eval('#tunnelPort',n=>n.value),'3306');
  await page.type('#tunnelListen','13306');
  await page.click('#tunnelSave');
  await page.click('#tunnelAdd');
  await page.waitForSelector('#tunnelTable .badge.active');
  assert.match(await page.$eval('#tunnelTable',n=>n.textContent),/Localบันทึกในโปรไฟล์เครื่องนี้ 127\.0\.0\.1:13306→ 127\.0\.0\.1:3306 ผ่านเซิร์ฟเวอร์/);
  assert.equal(await page.$eval('#tunnelCount',n=>n.textContent),'1');
  assert.deepEqual(await page.evaluate(()=>JSON.parse(sessionStorage.profiles)[0].tunnels),[{kind:'L',listen:13306,host:'127.0.0.1',port:3306}]);
  assert.equal(await page.$eval('#tunnelSave',n=>n.checked),true);
  await page.click('#tunnelSave');
  await page.select('#tunnelKind','D');
  assert.equal(await shown('#tunnelHostRow'),false);
  assert.match(await page.$eval('#tunnelHint',n=>n.textContent),/SOCKS5/);
  await page.click('#tunnelAdd');
  await page.waitForFunction(()=>document.querySelectorAll('#tunnelTable .badge.active').length===2);
  assert.equal(await page.evaluate(()=>JSON.parse(sessionStorage.profiles)[0].tunnels.length),1);
  await page.type('#tunnelListen','1');
  await page.click('#tunnelAdd');
  await page.waitForFunction(()=>document.querySelector('#notice').textContent.startsWith('เปิดพอร์ต 1'));
  assert.equal(await page.$$eval('#tunnelTable tr',r=>r.length),3);
  await page.waitForFunction(()=>/ใช้งาน 1รวม \d+ ครั้ง/.test(document.querySelector('#tunnelTable').textContent),{timeout:5000});
  assert.match(await page.$eval('#tunnelTable',n=>n.textContent),/ส่ง \d+\.\d KiBรับ \d+\.\d KiB/);
  await page.click('#tunnelTable tr:nth-child(3) .linkButton');
  assert.equal(await page.evaluate(()=>window.clipText),'127.0.0.1:40002');
  // Leaving the server warns about open forwards as it does about terminals.
  const leaving=page.evaluate(()=>confirmLeave());
  await page.waitForSelector('#actionDialog[open]');
  assert.equal(await page.$eval('#explain',n=>n.textContent),'Port forwarding ที่เปิดอยู่ 2 รายการจะถูกปิด');
  await page.click('#dismiss');
  assert.equal(await leaving,false);
  // The next login reopens only the saved tunnel.
  await page.evaluate(async()=>{resetTunnels();window.tunnelList=[];await openSavedTunnels();});
  assert.equal(await page.$$eval('#tunnelTable .badge.active',r=>r.length),1);
  await page.click('#tunnelTable tr:nth-child(2) .tunnelActions .linkButton:nth-child(2)');
  await page.waitForSelector('#tunnelTable .badge:not(.active):not(.failed)');
  assert.equal(await page.$eval('#tunnelCount',n=>n.textContent),'');
  await page.click('#tunnelTable tr:nth-child(2) .tunnelActions .linkButton:last-child');
  await page.waitForSelector('#actionDialog[open]');
  await page.click('#apply');
  await page.waitForFunction(()=>!document.querySelector('#tunnelTable tr'));
  assert.deepEqual(await page.evaluate(()=>JSON.parse(sessionStorage.profiles)[0].tunnels),[]);
  assert.equal(await page.evaluate(()=>window.tunnelList.length),0);
  // Log viewer: journal, client-side filter, follow by cursor, files and save.
  await page.click('#logTab');
  await page.waitForSelector('#logOutput .logLine.lv3');
  assert.deepEqual(await page.evaluate(()=>{const q=window.logReads[0];return [q.Source,q.Since,q.Lines,q.Unit,q.Cursor];}),['journal','1h',500,'',''] );
  assert.equal(await page.$$eval('#logOutput .logLine',l=>l.length),3);
  assert.match(await page.$eval('#logStatus',n=>n.textContent),/Journal ทั้งระบบ.*Hint: limited/);
  await page.type('#logQuery','FAIL');
  assert.equal(await page.$eval('#logCount',n=>n.textContent),'แสดง 1 / 3 บรรทัด');
  assert.equal(await page.$eval('#logOutput mark',n=>n.textContent),'fail');
  await page.click('#logOnly');
  assert.equal(await page.$$eval('#logOutput .logLine',l=>l.length),3);
  await page.click('#logFollow');
  await page.waitForFunction(()=>document.querySelectorAll('#logOutput .logLine').length===4);
  assert.deepEqual(await page.evaluate(()=>{const q=window.logReads.at(-1);return [q.Cursor,q.Lines,q.Since];}),['c3',1000,'1h']);
  assert.equal(await page.$eval('#logFollow',n=>n.getAttribute('aria-pressed')),'true');
  await page.click('#logFollow');
  assert.equal(await page.evaluate(()=>following),false);
  await page.select('#logSource','file');
  await page.waitForSelector('#logOutput .logLine.pending');
  assert.equal(await page.$eval('#logFile',n=>n.value),'/var/log/syslog');
  assert.match(await page.$eval('#logFile',n=>n.options[0].textContent),/auth.log.*ต้องใช้ sudo/);
  assert.equal(await page.$('#logOutput b'),null);
  await page.evaluate(()=>{document.getElementById('logQuery').value='';});
  await page.select('#logLevel','err');
  assert.equal(await page.$eval('#logCount',n=>n.textContent),'แสดง 1 / 2 บรรทัด');
  await page.click('#logFollow');
  await page.waitForFunction(()=>window.logReads.at(-1).Offset===30);
  assert.equal(await page.evaluate(()=>window.logReads.at(-1).Inode),'7');
  await page.click('#logSave');
  await page.waitForFunction(()=>!!window.savedLog);
  assert.deepEqual(await page.evaluate(()=>window.savedLog),['syslog-node.test.log','disk error\n']);
  await page.click('#overview');
  assert.equal(await page.evaluate(()=>following),false);
  await page.select('#logLevel','');
  await page.click('#dashboard tbody button');
  await page.click('#options button:nth-child(10)');
  await page.waitForFunction(()=>window.logReads.at(-1).Unit==='nginx.service');
  assert.equal(await page.$eval('#logSource',n=>n.value),'journal');
  assert.equal(await page.evaluate(()=>window.logReads.at(-1).Source),'journal');
  // BluHost keeps site logs in the owner's home. Choose by customer and site.
  await page.waitForFunction(()=>!busy);
  await page.evaluate(()=>openLogs({customer:'shop',domain:'shop.example.com'}));
  await page.waitForFunction(()=>window.logReads.at(-1).Path==='/home/shop/logs/shop.example.com/access.log');
  assert.equal(await page.evaluate(()=>window.logReads.at(-1).Source),'file');
  assert.equal(await page.$eval('#logSource',n=>n.value),'site');
  assert.equal(await page.$eval('#logCustomer',n=>n.value),'shop');
  assert.match(await page.$eval('#logStatus',n=>n.textContent),/^BluHost · shop · shop.example.com · Access/);
  assert.deepEqual(await page.$$eval('#logSite optgroup',g=>g.map(x=>x.label)),['blog.example.com','shop.example.com','PHP-FPM ของบัญชี shop']);
  assert.match(await page.$eval('#logSite',n=>n.textContent),/ไม่พบไฟล์ Log.*Error · 100 B · ต้องใช้ sudo.*สำเนา 1.*PHP 8.3 Error \(ทั้งบัญชี\)/);
  await page.select('#logCustomer','studio');
  await page.waitForFunction(()=>window.logReads.at(-1).Path==='/home/studio/logs/studio.example.com/error.log');
  await page.click('#logSudo');
  await page.waitForFunction(()=>window.siteListSudo===true&&window.logReads.at(-1).Sudo===true);
  assert.equal(await page.$eval('#logCustomer',n=>n.value),'studio');
  await page.click('#logSudo');
  await page.waitForFunction(()=>!busy);
  await page.click('#overview');
  // Server health: findings by severity, fixes through the preview dialog or the log viewer.
  await page.click('#healthTab');
  await page.waitForSelector('#healthList .healthItem.critical');
  assert.deepEqual(await page.$$eval('.healthChip b',b=>b.map(x=>x.textContent)),['1','1','1','1']);
  assert.equal(await page.$eval('#healthCount',n=>n.textContent+' '+n.className),'2 critical');
  assert.equal(await page.$('#healthList .healthEvidence b'),null);
  assert.match(await page.$eval('#healthSkipped',n=>n.textContent),/sudo.*ค่าตั้ง SSH/);
  assert.equal(await page.$eval('#healthPassed summary',n=>n.textContent),'ผ่าน 1 รายการ');
  await page.click('#healthList .healthItem.critical .healthFixes button');
  await page.waitForFunction(()=>document.getElementById('preview').textContent==='health/restart nginx.service');
  assert.equal(await shown('#adminRow'),true);
  await page.click('#dismiss');
  await page.click('#healthList .healthItem.warning .healthFixes button');
  await page.waitForFunction(()=>window.logReads.at(-1).Path==='/var/log/letsencrypt/letsencrypt.log');
  assert.equal(await page.evaluate(()=>window.logReads.at(-1).Sudo),true);
  await page.click('#logSudo');
  await page.waitForFunction(()=>!busy);
  await page.click('#healthTab');
  assert.equal(await page.evaluate(()=>window.healthChecks.length),1);
  await page.click('#healthSudo');
  await page.waitForFunction(()=>window.healthChecks.at(-1)===true&&!busy);
  await page.click('#overview');
  // Folder sizes: a tree from /, one level per read, kept.
  await page.click('#sizeTab');
  await page.waitForFunction(()=>document.querySelector('#sizeBody .sizeTree')&&(window.sizeReads||[]).includes('/')&&!sizeLoading);
  const sizeNames=()=>page.$$eval('#sizeBody .sizeRow:not(.sizeHead) .sizeName',l=>l.map(n=>n.textContent.replace(/^[▸▾]/,'')));
  assert.deepEqual(await sizeNames(),['home','var','swap.img','mnt ดิสก์อื่น','ไฟล์เล็กอื่นในชั้นนี้']);
  assert.match(await page.$eval('#sizeBody .sizeRow:nth-child(2)',n=>n.textContent),/19 GB66\.7%/);
  assert.doesNotMatch(await page.$eval('#sizeBody',n=>n.textContent),/null/);
  await page.click('#sizeBody .sizeRow:nth-child(2) .sizeToggle');
  await page.waitForFunction(()=>window.sizeReads.includes('/home')&&!sizeLoading&&document.querySelectorAll('#sizeBody .sizeRow').length===8);
  assert.deepEqual(await sizeNames(),['home','bpo','ไฟล์เล็กอื่นในชั้นนี้','var','swap.img','mnt ดิสก์อื่น','ไฟล์เล็กอื่นในชั้นนี้']);
  await page.$$eval('#sizeBody .sizeRow:nth-child(2) .sizeTools button',l=>l.find(b=>b.textContent==='เปิดที่นี่').click());
  assert.equal(await page.$eval('#sizeBody .sizeTrail',n=>n.textContent),'/home');
  assert.equal(await shown('#sizeUp'),true);
  assert.equal(await page.evaluate(()=>window.sizeReads.length),2);
  await page.click('#navBack');
  assert.equal(await page.$eval('#sizeBody .sizeTrail',n=>n.textContent),'/');
  await page.click('#overview');
  // Database manager: browse, sort, page, structure, console and history.
  await page.click('#dbTab');
  await page.waitForSelector('#dbList .dbItem');
  // The dashboard samples every second only while it can be seen.
  assert.equal(await page.evaluate(()=>pollDelay()),5000);
  assert.deepEqual(await page.$$eval('#dbList .dbItemName',n=>n.map(x=>x.textContent)),['blog','shop_db','information_schema']);
  assert.match(await page.$eval('#dbStatus',n=>n.textContent),/^MariaDB 10\.11\.14$/);
  assert.equal(await page.$$eval('#dbView .dbGrid',g=>g.length),2);
  await page.type('#dbFind','shop');
  assert.equal(await page.$$eval('#dbList .dbItem',n=>n.length),1);
  await page.click('#dbList .dbItem');
  await page.waitForFunction(()=>document.querySelectorAll('#dbView tbody tr').length===2&&!busy);
  assert.equal(await page.$eval('#dbCrumb',n=>n.textContent),'ฐานข้อมูลทั้งหมด›shop_db');
  assert.match(await page.$eval('#dbActions',n=>n.textContent),/สำรอง MariaDB/);
  assert.doesNotMatch(await page.$eval('#dbActions',n=>n.textContent),/ให้สิทธิ์/);
  await page.click('#dbView tbody tr .linkButton');
  await page.waitForFunction(()=>dbView&&!busy);
  assert.equal(await page.$('#dbView .injected'),null);
  assert.equal(await page.$eval('#dbView tbody tr:nth-child(1) td:nth-child(2)',n=>n.textContent),'NULL');
  await page.click('#dbView th:nth-child(1)');
  await page.waitForFunction(()=>!busy&&window.dbCalls.at(-1)[3]==='id');
  await page.click('#dbView th:nth-child(1)');
  await page.waitForFunction(()=>!busy&&window.dbCalls.at(-1)[4]===true);
  const pager=await page.$$('#dbView .dbPager .linkButton');
  await pager[1].click();
  await page.waitForFunction(()=>!busy&&window.dbCalls.at(-1)[2]===100);
  assert.match(await page.$eval('#dbView .dbPager',n=>n.textContent),/แถว 101–102/);
  await page.click('#dbTabs [data-mode=structure]');
  await page.waitForSelector('#dbView .dbCreate');
  assert.equal(await page.$('#dbView b'),null);
  await page.click('#navBack');
  await page.waitForFunction(()=>dbMode==='rows'&&!busy);
  await page.click('#dbTabs [data-mode=sql]');
  await page.type('#dbQuery','SELECT id FROM orders; SELECT * FROM nope');
  await page.keyboard.down('Control');await page.keyboard.press('Enter');await page.keyboard.up('Control');
  await page.waitForSelector('#dbResults .dbResult.failed');
  assert.deepEqual(await page.evaluate(()=>{const q=window.dbQueries[0];return [q.Database,q.Write,q.Sudo];}),['shop_db',false,false]);
  assert.match(await page.$eval('#dbResults',n=>n.textContent),/1 \/ 2 คำสั่ง.*doesn't exist.*2 แถว.*ผิดพลาด/);
  await page.click('#dbWrite');
  await page.click('#dbRun');
  await page.waitForFunction(()=>document.getElementById('actionDialog').open);
  assert.equal(await page.$eval('#preview',n=>n.textContent),'SELECT id FROM orders; SELECT * FROM nope');
  await page.click('#dismiss');
  assert.equal(await page.evaluate(()=>window.dbQueries.length),1);
  await page.click('#dbRun');
  await page.waitForFunction(()=>document.getElementById('actionDialog').open);
  await page.click('#apply');
  await page.waitForFunction(()=>window.dbQueries.length===2&&!busy);
  assert.equal(await page.evaluate(()=>window.dbQueries[1].Write),true);
  await page.click('#dbWrite');
  await page.click('#overview');
  // Multiple independently timed watches must leave the current workspace intact.
  await page.evaluate(()=>{
    const profilesForTest=['db.example.org','cache.example.org','mail.example.org','edge.example.org'];
    for(const Host of profilesForTest)profiles.push({Target:{Host,Port:22,User:'ops'},Fingerprint:'test-pin',passwordLogin:Host.startsWith('db.')});
    window.watchIDs=new Set();
    window.watchPolls={};
    window.watchStarts=0;
    window.watchPassphrases=[];
    api.StartWatch=async(id,p,password,passphrase)=>{
      if(p.Fingerprint!=='test-pin'||password!==(p.passwordLogin?'watch-test':''))throw Error('wrong credentials');
      window.watchPassphrases.push(passphrase);
      window.watchStarts++;
      if(window.cancelKey)return false;
      window.watchIDs.add(id);
      return true;
    };
    api.WatchTick=async id=>{
      window.watchPolls[id]=(window.watchPolls[id]||0)+1;
      if(window.delayWatch)return new Promise(resolve=>window.delayedWatch=resolve);
      if(window.dropWatch){window.watchIDs.delete(id);throw Error('lost SSH');}
      const first=window.watchPolls[id]===1;
      return {CPU:first?null:44,Memory:100,MemoryUsed:60,Disk:first?100:0,DiskUsed:first?70:0,
        DiskIO:first?null:{Read:1024,Write:1048576},Receive:1024,Transmit:2048,
        Systemd:first,Services:first?[{Name:'mail.service',State:'failed'}]:null};
    };
    api.StopWatch=async id=>window.watchIDs.delete(id);
    api.StopWatches=async()=>window.watchIDs.clear();
  });
  const selectWatch=async n=>page.click('#fleetList .watchTarget:nth-child('+n+') button');
  await page.click('#openFleet');
  assert.equal(await page.evaluate(()=>window.watchStarts),0);
  assert.equal(await page.evaluate(()=>document.querySelector('#fleetList button').disabled),true);
  await page.type('#fleetSearch','db.example');
  await selectWatch(1);
  await page.type('#watchPassword','watch-test');
  await navKey('ArrowLeft');
  assert.equal(await page.evaluate(()=>document.querySelector('#watchPassword').value),'');
  await selectWatch(1);
  assert.equal(await shown('#watchPassphraseRow'),false);
  await page.type('#watchPassword','watch-test');
  await page.click('#watchConnect');
  await page.waitForSelector('#fleetCards .watchCard:nth-child(2).live');
  await page.evaluate(()=>{document.querySelector('#fleetSearch').value='';renderWatchList();window.delayWatch=true;});
  await selectWatch(3);
  await page.click('#watchConnect');
  await page.waitForFunction(()=>!!window.delayedWatch);
  await page.evaluate(()=>window.delayWatch=false);
  await selectWatch(4);
  assert.equal(await shown('#watchPassphraseRow'),true);
  await page.type('#watchPassphrase','watch-key');
  await page.click('#watchConnect');
  await page.waitForFunction(()=>document.querySelectorAll('#fleetCards .live').length===3);
  assert.deepEqual(await page.evaluate(()=>window.watchPassphrases.slice(0,3)),['','','watch-key']);
  assert.equal(await page.$eval('#watchPassphrase',n=>n.value),'');
  assert.equal(await page.evaluate(()=>document.querySelector('#fleetList .watchTarget:last-child button').disabled),true);
  await page.waitForFunction(()=>window.watchPolls[1]===2);
  assert.match(await page.evaluate(()=>document.querySelector('#fleetCards .watchCard:nth-child(2)').textContent),/70.0%.*1.0 KiB.*บริการขัดข้อง 1/);
  assert.equal(await page.evaluate(()=>window.watchPolls[2]),1);
  await page.click('#fleetCards .watchCard:nth-child(3) button');
  await page.evaluate(()=>{window.delayedWatch({});window.dropWatch=true;});
  await selectWatch(5);
  await page.click('#watchConnect');
  await page.waitForSelector('#fleetCards .failed');
  assert.equal(await page.evaluate(()=>window.watchIDs.size),2);
  await page.click('#fleetStop');
  assert.equal(await page.evaluate(()=>window.watchIDs.size),0);
  assert.equal(await page.evaluate(()=>document.querySelector('#fleetCards').childElementCount),1);
  await page.evaluate(()=>{window.dropWatch=false;window.cancelKey=true;});
  await selectWatch(3);
  await page.click('#watchConnect');
  await page.waitForFunction(()=>watches.size===0);
  await page.evaluate(()=>window.cancelKey=false);
  await selectWatch(3);
  await page.click('#watchConnect');
  await page.waitForFunction(()=>window.watchIDs.size===1);
  await navKey('ArrowLeft');
  await page.waitForFunction(()=>!document.querySelector('#fleetDialog').open);
  assert.equal(await page.evaluate(()=>window.watchIDs.size),0);
  assert.equal(await page.evaluate(()=>running&&activePage==='dashboard'&&current.Target.Host==='node.test'),true);
  assert.equal(await page.evaluate(()=>JSON.stringify([sessionStorage,localStorage]).includes('watch-test')),false);
  await page.evaluate(()=>{profiles=profiles.slice(0,1);sidebar();});
  await page.click('#process');
  await page.waitForFunction(()=>document.querySelector('#dashboard tbody').textContent.includes('test-job'));
  await page.type('#query','test-job');
  await page.click('#units');
  await page.click('#navBack');
  assert.equal(await page.$eval('#query',el=>el.value),'test-job');
  assert.equal(await page.evaluate(()=>showProcesses),true);
  await page.click('#pause');
  const paused=await page.evaluate(()=>window.ticks);
  await new Promise(resolve=>setTimeout(resolve,1150));
  assert.equal(await page.evaluate(()=>window.ticks),paused);
  await page.click('#pause');
  await page.waitForFunction(t=>window.ticks>t,{},paused);
  await page.click('#users');
  await page.waitForSelector('#userRows button');
  assert.equal(await page.$$eval('#userRows tr',rows=>rows.length),6);
  await page.click('[data-category=customer]');
  assert.equal(await page.$$eval('#userRows tr',rows=>rows.length),2);
  await page.click('#userRows tr:nth-child(2) button');
  await page.click('#navBack');
  assert.equal(await page.$eval('#userDetail h2',el=>el.textContent),'example');
  assert.match(await page.$eval('#userDetail',n=>n.textContent),/ดู Log ของลูกค้า/);
  await page.click('#navForward');
  assert.equal(await page.$eval('#userDetail h2',el=>el.textContent),'studio');
  await page.click('[data-category=important]');
  assert.equal(await page.$$eval('#userRows tr',rows=>rows.length),2);
  await page.click('[data-category=regular]');
  await page.type('#findUser','deploy');
  await page.click('#userDetail button:not(.linkButton)');
  assert.equal(await page.evaluate(()=>JSON.parse(sessionStorage.profiles)[0].customers[0]),'1001:deploy');
  await page.click('[data-category=customer]');
  await page.click('#overview');
  await navKey('ArrowLeft');
  assert.equal(await page.$eval('#findUser',n=>n.value),'deploy');
  assert.equal(await page.$eval('#userDetail h2',n=>n.textContent),'deploy');
  await page.click('#hostingTab');
  assert.equal(await page.$eval('#navForward',b=>b.disabled),true);
  await page.waitForSelector('[data-operation=new-proxy]');
  assert.equal(await page.evaluate(()=>window.inventoryReads),undefined);
  await page.click('#inventoryReload');
  await page.waitForSelector('#inventoryTable button');
  await page.click('#inventoryTable button');
  await page.click('#options button');
  assert.equal(await page.$eval('#taskFields [name=domain]',n=>n.value),'app.example.org');
  await navKey('ArrowLeft');
  await page.waitForSelector('#actionDialog[open] #options button');
  await page.click('#dismiss');
  await page.click('[data-operation=new-proxy]');
  await page.type('#taskFields [name=domain]','test.example.org');
  await page.type('#taskFields [name=port]','8080');
  await page.click('#taskForm .primary');
  await page.click('#admin');
  assert.match(await page.$eval('#preview',n=>n.textContent),/^sudo -- host\/new-proxy .*8080/);
  await page.click('#actionBack');
  assert.equal(await page.$eval('#taskFields [name=domain]',el=>el.value),'test.example.org');
  assert.equal(await page.$eval('#taskFields [name=port]',el=>el.value),'8080');
  await page.click('#taskCancel');
  assert.equal(await page.evaluate(()=>window.opened),undefined);
  await page.type('#findOperation','mariadb');
  await page.click('[data-category-id=db]');
  await page.focus('#findOperation');
  await navKey('ArrowLeft');
  assert.equal(await page.$eval('#findOperation',el=>el.value),'mariadb');
  assert.match(await page.$eval('#inventoryTable',el=>el.textContent),/app.example.org/);
  assert.equal(await page.evaluate(()=>window.inventoryReads),1);
  await page.click('[data-operation=db-list]');
  assert.match(await page.$eval('#preview',n=>n.textContent),/host\/db-list/);
  await page.click('#dismiss');
  await page.click('#toolTab');
  await page.waitForSelector('[data-tool=space][data-available=true]');
  assert.equal(await page.$$eval('[data-tool]',list=>list.length),29);
  assert.equal(await page.$eval('[data-tool=containers]',el=>el.dataset.available),'false');
  await page.click('[data-tool=space]');
  await page.waitForFunction(()=>document.getElementById('preview').textContent==='df -hT');
  assert.equal(await page.evaluate(()=>window.opened),undefined);
  await page.click('#dismiss');
  await page.click('#overview');
  await page.click('#units');
  await page.click('#dashboard tbody button');
  await page.click('#options button:nth-child(6)');
  await page.click('#admin');
  assert.match(await page.$eval('#preview',n=>n.textContent),/^sudo -- restart nginx.service/);
  await page.click('#dismiss');
  assert.equal(await page.evaluate(()=>window.opened),undefined);
  await page.click('#toolTab');
  await page.evaluate(()=>window.simulateOpenFailure=true);
  await page.click('[data-tool=space]');
  await page.click('#apply');
  await page.waitForSelector('#toolPage',{visible:true});
  assert.equal(await page.evaluate(()=>shells.size),0);
  assert.equal(await page.evaluate(()=>previousViews.at(-1).page),'dashboard');
  await page.evaluate(()=>window.simulateOpenFailure=false);
  await page.click('[data-tool=space]');
  await page.click('#apply');
  await page.waitForSelector('.xterm',{visible:true});
  await page.click('#expand');
  await page.click('#navBack');
  assert.equal(await page.$eval('#toolPage',el=>el.hidden),false);
  await navKey('ArrowRight');
  assert.equal(await page.evaluate(()=>document.body.classList.contains('wideTerminal')),true);
  assert.deepEqual(await page.evaluate(()=>window.opened),['space']);
  await page.click('#expand');
  await page.click('#newShell');
  await page.waitForFunction(()=>window.opened.length===2);
  await navKey('ArrowLeft');
  assert.equal(await page.evaluate(()=>activeShell.id),1);
  await navKey('ArrowRight');
  assert.equal(await page.evaluate(()=>activeShell.id),2);
  const key=async k=>{
    await page.keyboard.down('Control');await page.keyboard.press(k);await page.keyboard.up('Control');
  };
  const output=async text=>page.evaluate(text=>new Promise(done=>activeShell.term.write(text,done)),text);
  await output('ops@demo:~$ uname\r\nERROR warning OK info\r\n\x1b[35mERROR\x1b[0m\r\n');
  await page.waitForFunction(()=>activeShell.colors.length===2);
  assert.equal(await page.evaluate(()=>activeShell.term.buffer.active.getLine(2).getCell(0).getFgColor()),5);
  await page.select('#termTheme','light');
  await page.waitForFunction(()=>activeShell.colors.length===2);
  await page.select('#termTheme','ansi');
  assert.equal(await page.evaluate(()=>activeShell.colors.length),0);
  await page.select('#termTheme','dark');
  await page.evaluate(()=>activeShell.term.select(0,1,5));
  await key('c');
  await page.waitForFunction(()=>window.clipText==='ERROR');
  assert.equal(await page.evaluate(()=>window.typed.length),0);
  await key('c');
  await key('v');
  await key('r');
  await page.click('#historyUp');
  await page.click('#historyDown');
  await page.click('#historySearch');
  await page.evaluate(()=>activeShell.queue);
  assert.deepEqual(await page.evaluate(()=>window.typed),['\x03','ERROR','\x12','\x1b[A','\x1b[B','\x12'].map(s=>[2,s]));
  await page.click('#editCommand');
  await page.type('#commandDraft','echo hello');
  await page.click('#draftPaste');
  await page.waitForFunction(()=>window.typed.at(-1)[1]==='echo hello');
  await page.waitForFunction(()=>document.getElementById('commandDraft').value==='');
  await page.evaluate(()=>window.clipText='echo 1\necho 2');
  await key('v');
  await page.waitForSelector('#actionDialog[open]');
  await page.click('#dismiss');
  assert.equal(await page.evaluate(()=>window.typed.length),7);
  await output('\x1b[?1049h');
  await page.waitForFunction(()=>document.getElementById('historyKeys').hidden);
  await page.evaluate(()=>activeShell.term.focus());
  await key('v');
  await page.waitForFunction(()=>window.typed.at(-1)[1]==='\x16');
  await output('\x1b[?1049l');
  await page.waitForFunction(()=>!document.getElementById('historyKeys').hidden);
  assert.equal(await page.evaluate(()=>JSON.stringify([localStorage,sessionStorage]).includes('echo hello')),false);
  // Update the last prompt repeatedly. Earlier status colors must survive.
  await output('ops@demo:~$ ');
  for(const letter of 'systemctl'){
    await output(letter);
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>resolve())));
  }
  await page.waitForFunction(()=>activeShell.colors.length===3);
  await page.waitForFunction(()=>document.querySelectorAll('.screen:not([hidden]) .xterm-rows>div')[1].querySelector('span')?.style.color==='rgb(255, 135, 143)');
  // Search the scrollback: wide characters and terminal-wrapped lines map
  // back to exact cells, Enter goes up, Shift+Enter down, and both wrap.
  const cols=await page.evaluate(()=>activeShell.term.cols);
  await output('\r\n'+Array.from({length:120},(_,i)=>'row '+i).join('\r\n')+'\r\n中文needle one\r\n'+'x'.repeat(cols-3)+'needle two\r\n'+
    Array.from({length:60},(_,i)=>'tail '+i).join('\r\n')+'\r\nNEEDLE three\r\nops@demo:~$ ');
  const shortcut=async(code,...mods)=>{
    for(const m of mods)await page.keyboard.down(m);
    await page.keyboard.press(code);
    for(const m of mods.reverse())await page.keyboard.up(m);
  };
  const typedBefore=await page.evaluate(()=>window.typed.length);
  await page.evaluate(()=>activeShell.term.focus());
  await shortcut('KeyF','Control','Shift');
  assert.equal(await page.evaluate(()=>document.activeElement.id),'findText');
  await page.type('#findText','needle');
  await page.waitForFunction(()=>document.getElementById('findCount').textContent==='3/3');
  assert.equal(await page.evaluate(()=>activeShell.term.getSelection()),'NEEDLE');
  await page.keyboard.press('Enter');
  assert.equal(await page.$eval('#findCount',n=>n.textContent),'2/3');
  assert.equal(await page.evaluate(()=>activeShell.term.getSelection()),'needle');
  assert.equal(await page.evaluate(()=>{const b=activeShell.term.buffer.active;return b.viewportY<b.baseY;}),true);
  await page.keyboard.press('Enter');
  assert.equal(await page.$eval('#findCount',n=>n.textContent),'1/3');
  assert.equal(await page.evaluate(()=>activeShell.term.getSelection()),'needle');
  await page.keyboard.press('Enter');
  assert.equal(await page.$eval('#findCount',n=>n.textContent),'3/3');
  await shortcut('Enter','Shift');
  assert.equal(await page.$eval('#findCount',n=>n.textContent),'1/3');
  await page.click('#findCase');
  assert.equal(await page.$eval('#findCount',n=>n.textContent),'1/2');
  await page.click('#findText',{clickCount:3});
  await page.type('#findText','Needle');
  await page.waitForFunction(()=>document.getElementById('findCount').textContent==='ไม่พบ');
  assert.equal(await page.$eval('#findText',n=>n.className),'missing');
  assert.equal(await page.evaluate(()=>activeShell.term.hasSelection()),false);
  await page.keyboard.press('Escape');
  assert.equal(await shown('#findBar'),false);
  assert.equal(await page.evaluate(()=>document.activeElement.classList.contains('xterm-helper-textarea')),true);
  await page.$eval('#findCase',n=>n.checked=false);
  assert.equal(await page.evaluate(()=>window.typed.length),typedBefore);
  // Text size: Ctrl+Shift+= and Ctrl+wheel; plain Ctrl+- stays with the shell.
  await page.evaluate(()=>activeShell.term.focus());
  await shortcut('Equal','Control','Shift');
  assert.equal(await page.evaluate(()=>activeShell.term.options.fontSize),15);
  assert.equal(await page.$eval('#fontReset',n=>n.textContent),'15');
  assert.equal(await page.evaluate(()=>localStorage.getItem('blu-terminal-font')),'15');
  await page.click('#fontSmaller');await page.click('#fontSmaller');
  assert.equal(await page.evaluate(()=>activeShell.term.options.fontSize),13);
  const screen=await page.$eval('#screens',n=>{const r=n.getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2];});
  await page.mouse.move(...screen);
  await page.keyboard.down('Control');
  await page.mouse.wheel({deltaY:-100});
  await page.keyboard.up('Control');
  await page.waitForFunction(()=>activeShell.term.options.fontSize===14);
  await page.evaluate(()=>activeShell.term.focus());
  await shortcut('Minus','Control');
  assert.equal(await page.evaluate(()=>activeShell.term.options.fontSize),14);
  await page.evaluate(()=>window.typed.length=0);
  await page.click('#fontBigger');
  await shortcut('Digit0','Control','Shift');
  assert.equal(await page.evaluate(()=>activeShell.term.options.fontSize),14);
  // Save joins wrapped rows and drops trailing blank lines.
  await page.click('#saveText');
  await page.waitForFunction(()=>window.savedText);
  const [savedLabel,savedText]=await page.evaluate(()=>window.savedText);
  assert.equal(savedLabel,'Shell 2');
  assert.equal(savedText.includes('\n中文needle one\n'+'x'.repeat(cols-3)+'needle two\ntail 0\n'),true);
  assert.match(savedText,/\nNEEDLE three\nops@demo:~\$ \n$/);
  assert.equal(await page.$eval('#notice',n=>n.textContent),'บันทึกข้อความของ Shell 2 แล้ว');
  // A dropped shell reopens in the same tab with its text kept, by button or Enter.
  await output('\x1b[?1049h\x1b[?1h\x1b[?1000h');
  await page.evaluate(()=>window.readers[2](''));
  await page.waitForSelector('.shellTab.selected.ended');
  assert.deepEqual(await page.evaluate(()=>{const t=activeShell.term;return [t.buffer.active.type,t.modes.applicationCursorKeysMode,t.modes.mouseTrackingMode];}),['normal',false,'none']);
  await page.evaluate(()=>window.typed.length=0);
  assert.equal(await shown('#reconnect'),true);
  assert.equal(await shown('#historyKeys'),false);
  await page.waitForFunction(()=>tabText(activeShell).includes('[สิ้นสุดเซสชัน · กด Enter หรือปุ่มเชื่อมต่อใหม่เพื่อเปิด Shell ใหม่]'));
  await page.evaluate(()=>activeShell.term.focus());
  await page.keyboard.press('a');
  assert.equal(await page.evaluate(()=>window.typed.length),0);
  await page.keyboard.press('Enter');
  await page.waitForFunction(()=>activeShell.id===3&&!activeShell.ended);
  assert.deepEqual(await page.evaluate(()=>[activeShell.key,activeShell.label,activeShell.tab.className]),[2,'Shell 2','shellTab selected']);
  assert.equal(await shown('#reconnect'),false);
  await page.waitForFunction(()=>/needle two[^]*\[เชื่อมต่อใหม่ /.test(tabText(activeShell)));
  await page.keyboard.press('a');
  await page.waitForFunction(()=>window.typed.at(-1)?.join()==='3,a');
  // Command tabs never rerun by themselves.
  await page.evaluate(()=>run(()=>newTerminal('space','',false,'พื้นที่')));
  await page.waitForFunction(()=>activeShell.id===4);
  await output('report line\r\n');
  await page.evaluate(()=>window.readers[4](''));
  await page.waitForSelector('.shellTab.selected.ended');
  await page.waitForFunction(()=>/report line\n\n\[สิ้นสุดเซสชัน\]\n$/.test(tabText(activeShell)));
  assert.equal(await shown('#reconnect'),false);
  await page.evaluate(()=>activeShell.term.focus());
  await page.keyboard.press('Enter');
  assert.equal(await page.evaluate(()=>window.opened.length),4);
  await page.click('.shellTab.selected button:last-child');
  await page.waitForFunction(()=>activeShell?.key===2);
  await page.click('#fileTab');
  await page.waitForSelector('#fileRows button');
  assert.equal(await page.$('#fileRows b'),null);
  await page.click('#fileRows tr:nth-child(2) button');
  assert.equal(await page.$eval('#location',el=>el.value),'/home/user/folder');
  await page.click('#navBack');
  assert.equal(await page.$eval('#location',el=>el.value),'/home/user');
  await page.click('#navForward');
  assert.equal(await page.$eval('#location',el=>el.value),'/home/user/folder');
  await page.evaluate(()=>document.getElementById('location').value='/missing');
  await page.click('#goDir');
  assert.equal(await page.$eval('#location',el=>el.value),'/home/user/folder');
  // A huge folder renders 1,000 rows at a time and says how many exist.
  await page.evaluate(()=>document.getElementById('location').value='/big');
  await page.click('#goDir');
  await page.waitForFunction(()=>document.getElementById('location').value==='/big');
  assert.equal(await page.$$eval('#fileRows tr',r=>r.length),1001);
  assert.match(await page.$eval('#fileStatus',n=>n.textContent),/^30,000 รายการ · แสดงได้ 2,500 รายการแรก$/);
  await page.click('#fileRows .moreRows button');
  assert.equal(await page.$$eval('#fileRows tr',r=>r.length),2001);
  await page.click('#fileRows .moreRows button');
  assert.equal(await page.$$eval('#fileRows tr',r=>r.length),2500);
  assert.equal(await page.$eval('#fileRows tr:last-child',r=>r.textContent.includes('sess_2499')),true);
  await page.click('#navBack');
  await page.waitForFunction(()=>document.getElementById('location').value==='/home/user/folder'&&!busy);
  // A heading sorts the table, again reverses it; folders stay first, and
  // the order holds when another folder is drawn.
  await page.evaluate(()=>document.getElementById('location').value='/sort');
  await page.click('#goDir');
  await page.waitForFunction(()=>document.getElementById('location').value==='/sort'&&!busy);
  const fileNames=()=>page.$$eval('#fileRows tr td:nth-child(2)',l=>l.map(n=>n.textContent.replace(/^[▰↗] /,'')));
  const heading=label=>page.$$eval('.fileTable thead th',(l,label)=>l.find(n=>n.textContent===label).click(),label);
  assert.deepEqual(await fileNames(),['b.txt','a.txt','z','y']);
  await heading('ชื่อไฟล์');
  assert.deepEqual(await fileNames(),['y','z','a.txt','b.txt']);
  assert.equal(await page.$eval('.fileTable thead th:nth-child(2)',n=>n.dataset.sort),'▲');
  await heading('ชื่อไฟล์');
  assert.deepEqual(await fileNames(),['z','y','b.txt','a.txt']);
  await heading('ขนาด');
  assert.deepEqual(await fileNames(),['z','y','b.txt','a.txt']);
  await heading('ขนาด');
  assert.deepEqual(await fileNames(),['z','y','a.txt','b.txt']);
  await heading('แก้ไขล่าสุด');
  assert.deepEqual(await fileNames(),['z','y','a.txt','b.txt']);
  assert.equal(await page.$eval('.fileTable thead th:nth-child(2)',n=>n.dataset.sort),undefined);
  await page.click('#refresh');
  await page.waitForFunction(()=>!busy);
  await page.waitForFunction(()=>[...document.querySelectorAll('#fileRows tr td:nth-child(2)')].map(n=>n.textContent).join()==='▰ z,▰ y,a.txt,b.txt');
  await page.evaluate(()=>{tableSorts.clear();});
  await page.click('#navBack');
  await page.waitForFunction(()=>document.getElementById('location').value==='/home/user/folder'&&!busy);
  // Transfer queue: select rows to download, upload with a one-shot overwrite,
  // progress, failures, cancel, drops and the leave warning.
  assert.equal(await shown('#transferPanel'),false);
  assert.equal(await shown('#downloadSelected'),false);
  await page.click('#fileRows tr:nth-child(1) .pick input');
  assert.equal(await page.$eval('#downloadSelected',n=>n.textContent),'ดาวน์โหลดที่เลือก (1)');
  assert.equal(await page.$eval('#selectAll',n=>n.indeterminate),true);
  await page.click('#selectAll');
  assert.equal(await page.$eval('#downloadSelected',n=>n.textContent),'ดาวน์โหลดที่เลือก (2)');
  assert.equal(await page.$$eval('#fileRows tr.picked',r=>r.length),2);
  await page.click('#downloadSelected');
  await page.waitForSelector('#transferPanel',{visible:true});
  assert.deepEqual(await page.evaluate(()=>window.transferCalls.at(-1)),['selected','/home/user/folder',['<b>test</b>','folder'],false]);
  assert.equal(await shown('#downloadSelected'),false);
  assert.equal(await page.$$eval('#fileRows tr.picked',r=>r.length),0);
  assert.match(await page.$eval('#notice',n=>n.textContent),/เพิ่มในคิวโอนไฟล์แล้ว/);
  await page.waitForFunction(()=>document.querySelector('.transferRow.done'));
  assert.match(await page.$eval('.transferRow',n=>n.textContent),/↓2 รายการจาก \/home\/user\/folder → \/home\/me\/Downloads.*100% · 1\.0 KiB \/ 1\.0 KiB · ไฟล์ 2\/2/);
  assert.equal(await page.$eval('#transferCount',n=>n.textContent),'');
  await page.select('#conflict','overwrite');
  assert.equal(await page.$eval('#conflict',n=>n.className),'danger');
  const reads=await page.evaluate(()=>window.fileReads);
  await page.click('#upload');
  assert.deepEqual(await page.evaluate(()=>window.transferCalls.at(-1)),['files','/home/user/folder',true]);
  assert.equal(await page.$eval('#conflict',n=>n.value+n.className),'skip');
  await page.waitForFunction(()=>document.querySelectorAll('.transferRow.done').length===2);
  // An upload into the folder on screen lists it again when it ends.
  await page.waitForFunction(r=>window.fileReads>r,{},reads);
  assert.match(await page.$eval('.transferRow',n=>n.textContent),/↑a\.txtไปยัง \/home\/user\/folderเขียนทับเสร็จ/);
  await page.click('#uploadFolder');
  await page.waitForSelector('.transferRow.failed');
  assert.match(await page.$eval('.transferRow.failed',n=>n.textContent),/จบแล้ว มีรายการล้มเหลว.*ล้มเหลว 1/);
  await page.click('.transferRow.failed summary');
  assert.equal(await page.$eval('.transferRow.failed li',n=>n.textContent),'site/a.txt: ไม่มีสิทธิ์');
  await page.evaluate(()=>window.holdTransfer=true);
  await page.click('#fileRows tr:first-child td:last-child button');
  await page.click('#options button:nth-child(4)');
  await page.waitForFunction(()=>document.querySelector('.transferRow.running'));
  assert.deepEqual(await page.evaluate(()=>window.transferCalls.at(-1)),['file','/home/user/folder/<b>test</b>',false]);
  assert.equal(await page.$eval('.transferRow.failed details',n=>n.open),true);
  assert.equal(await page.$eval('#transferCount',n=>n.textContent),'1');
  const leavingFiles=page.evaluate(()=>confirmLeave());leavingFiles.catch(()=>{});
  await page.waitForSelector('#actionDialog[open]');
  assert.match(await page.$eval('#explain',n=>n.textContent),/ · งานโอนไฟล์ที่ยังไม่จบ 1 งานจะถูกยกเลิก$/);
  await page.click('#dismiss');
  assert.equal(await leavingFiles,false);
  await page.click('.transferRow.running .linkButton');
  await page.waitForSelector('.transferRow.canceled');
  assert.equal(await page.$eval('#transferCount',n=>n.textContent),'');
  await page.evaluate(()=>window.holdTransfer=false);
  // A drop names files only; Go keeps the paths and uploads after confirmation.
  await page.evaluate(()=>{onFileDrop({ID:7,Names:['x.txt'],Count:1});});
  await page.waitForSelector('#actionDialog[open]');
  assert.equal(await page.$eval('#explain',n=>n.textContent),'x.txt → /home/user/folder · ชื่อซ้ำจะข้าม');
  await page.click('#apply');
  await page.waitForFunction(()=>window.transferCalls.at(-1)[0]==='dropped');
  assert.deepEqual(await page.evaluate(()=>window.transferCalls.at(-1)),['dropped',7,'/home/user/folder',false]);
  await page.waitForFunction(()=>!document.querySelector('.transferRow.running,.transferRow.queued'));
  await page.click('#clearTransfers');
  await page.waitForSelector('#transferPanel',{hidden:true});
  await page.click('#fileRows tr:first-child td:last-child button');
  await page.click('#options button:nth-child(2)');
  await page.click('#actionBack');
  assert.equal(await page.$eval('#options',n=>n.childElementCount),7);
  await page.click('#dismiss');
  await page.click('#fileRows tr:first-child td:last-child button:nth-child(2)');
  await page.waitForSelector('#editorDialog[open] .CodeMirror');
  assert.equal(await page.$eval('#editReview',n=>n.disabled),true);
  await page.keyboard.type('extra');
  await page.click('#editUndo');
  assert.equal(await page.$eval('#editReview',n=>n.disabled),true);
  await page.click('#editRedo');
  await page.click('#editBack');
  await page.click('#dismiss');
  assert.match(await page.evaluate(()=>editing.cm.getValue()),/^extra/);
  await page.click('#editBack');
  await page.click('#apply');
  assert.equal(await page.evaluate(()=>editing),null);
  await page.click('#configs');
  await page.click('#options button:nth-child(3)');
  await page.waitForFunction(()=>document.getElementById('explain').textContent.includes('missing'));
  await page.click('#actionBack');
  await page.click('#options button');
  await page.waitForSelector('#editorDialog[open]');
  assert.equal(await page.$eval('#editPath',n=>n.textContent),'/etc/nginx/nginx.conf');
  assert.equal(await page.evaluate(()=>editing.cm.getOption('mode')),'nginx');
  await page.keyboard.down('Control');
  await page.keyboard.press('f');
  await page.keyboard.up('Control');
  await page.keyboard.type('1024');
  await page.keyboard.press('Enter');
  assert.equal(await page.evaluate(()=>editing.cm.getSelection()),'1024');
  await page.evaluate(()=>editing.cm.focus());
  await page.keyboard.type('2048');
  await page.keyboard.down('Control');
  await page.keyboard.press('s');
  await page.keyboard.up('Control');
  await page.waitForSelector('#editDiff .added');
  assert.match(await page.$eval('#editDiff .added',n=>n.textContent),/2048/);
  assert.equal(await page.$('#editDiff b'),null);
  await navKey('ArrowLeft');
  assert.match(await page.evaluate(()=>editing.cm.getValue()),/2048/);
  await page.click('#editReview');
  assert.equal(await page.evaluate(()=>window.saves),undefined);
  await page.evaluate(()=>window.conflict=true);
  await page.click('#editSave');
  await page.waitForSelector('#editNotice.error');
  assert.match(await page.evaluate(()=>editing.cm.getValue()),/2048/);
  await page.click('#editBack');
  await page.click('#editReload');
  await page.click('#dismiss');
  await page.evaluate(()=>window.conflict=false);
  await page.click('#editReview');
  await page.click('#editSave');
  await page.waitForSelector('#editRestore:enabled');
  assert.equal(await page.evaluate(()=>window.saves[0]),'\uFEFFworker_connections 2048; # <b>test</b>\r\n');
  await page.click('#editRestore');
  await page.waitForSelector('#editDiff .added');
  assert.equal(await page.evaluate(()=>window.saves.length),1);
  await page.click('#editSave');
  await page.waitForSelector('#editCheck:enabled');
  assert.equal(await page.evaluate(()=>window.saves[1]),'\uFEFFworker_connections 1024; # <b>test</b>\r\n');
  await page.click('#editCheck');
  await page.waitForSelector('#actionDialog[open]');
  assert.match(await page.$eval('#preview',n=>n.textContent),/nginx/);
  await page.click('#actionBack');
  await page.waitForSelector('#editorDialog[open]');
  await page.keyboard.press('Escape');
  await page.waitForSelector('#actionDialog[open]');
  await page.click('#dismiss');
  assert.equal(await page.$eval('#location',el=>el.value),'/home/user/folder');
  assert.equal(await page.$eval('#editSource',el=>el.childElementCount),0);
  assert.equal(await page.evaluate(()=>window.editorSudo),false);
  // sudo: a folder only root reads offers to continue as root; sudo's
  // password is asked in the prompt dialog, wrong first, then right.
  assert.equal(await page.$eval('#fileSudo',n=>n.checked),false);
  await page.evaluate(()=>document.getElementById('location').value='/root');
  await page.click('#goDir');
  await page.waitForSelector('#actionDialog[open]');
  assert.equal(await page.$eval('#actionTitle',n=>n.textContent),'ใช้สิทธิ์ root');
  await page.click('#apply');
  await page.waitForSelector('#promptDialog[open]');
  assert.equal(await page.$eval('#promptTitle',n=>n.textContent),'รหัสผ่าน sudo');
  assert.match(await page.$eval('#promptNote',n=>n.textContent),/สิทธิ์ root ผ่าน sudo/);
  assert.equal(await page.$eval('#promptFields input',n=>n.type),'password');
  await page.keyboard.type('nope');
  await page.keyboard.press('Enter');
  await page.waitForFunction(()=>document.getElementById('notice').textContent==='รหัสผ่าน sudo ไม่ถูกต้อง'&&!busy);
  assert.equal(await page.$eval('#location',el=>el.value),'/home/user/folder');
  assert.equal(await page.$eval('#fileSudo',n=>n.checked),false);
  await page.evaluate(()=>document.getElementById('location').value='/root');
  await page.click('#goDir');
  await page.waitForSelector('#actionDialog[open]');
  await page.click('#apply');
  await page.waitForSelector('#promptDialog[open]');
  await page.keyboard.type('s3cret');
  await page.keyboard.press('Enter');
  await page.waitForFunction(()=>document.getElementById('location').value==='/root'&&!busy);
  assert.equal(await page.$eval('#fileSudo',n=>n.checked),true);
  assert.equal(await page.$eval('#filePage',n=>n.classList.contains('asRoot')),true);
  assert.match(await page.$eval('#fileRows',n=>n.textContent),/\.bashrc/);
  // In sudo mode the editor reads and saves as root without asking again.
  await page.click('#configs');
  await page.click('#options button');
  await page.waitForSelector('#editorDialog[open]');
  assert.equal(await page.evaluate(()=>window.editorSudo),true);
  assert.match(await page.$eval('#editHost',n=>n.textContent),/ · SFTP · sudo \(root\)$/);
  await page.evaluate(()=>editing.cm.replaceRange('# root\n',{line:0,ch:0}));
  await page.click('#editReview');
  await page.click('#editSave');
  await page.waitForFunction(()=>editing&&editing.saved&&!editing.waiting);
  assert.equal(await page.evaluate(()=>[window.savedSudo,window.sudoAsked]).then(JSON.stringify),'[true,2]');
  await page.click('#editBack');
  await page.waitForSelector('#actionDialog[open]');
  await page.click('#dismiss');
  // Turning sudo off inside a folder only root reads goes home.
  await page.click('#fileSudo');
  await page.waitForFunction(()=>document.getElementById('location').value==='/home/user'&&!busy);
  assert.equal(await page.$eval('#filePage',n=>n.classList.contains('asRoot')),false);
  // Saving a file the account cannot write offers to save it as root.
  await page.evaluate(()=>{window.rootOnly=true;});
  await page.click('#configs');
  await page.click('#options button');
  await page.waitForSelector('#editorDialog[open]');
  assert.match(await page.$eval('#editHost',n=>n.textContent),/ · SFTP$/);
  await page.evaluate(()=>editing.cm.replaceRange('# again\n',{line:0,ch:0}));
  await page.click('#editReview');
  await page.click('#editSave');
  await page.waitForSelector('#actionDialog[open]');
  assert.equal(await page.$eval('#actionTitle',n=>n.textContent),'บันทึกด้วย sudo');
  await page.click('#apply');
  await page.waitForSelector('#promptDialog[open]');
  await page.keyboard.type('s3cret');
  await page.keyboard.press('Enter');
  await page.waitForFunction(()=>editing&&!editing.waiting&&window.savedSudo===true&&window.sudoAsked===3);
  assert.match(await page.$eval('#editHost',n=>n.textContent),/sudo \(root\)$/);
  assert.equal(await page.$eval('#fileSudo',n=>n.checked),true);
  assert.match(await page.$eval('#editNotice',n=>n.textContent),/^บันทึกแล้ว/);
  await page.evaluate(()=>{window.rootOnly=false;});
  await page.click('#editBack');
  await page.waitForSelector('#actionDialog[open]');
  await page.click('#dismiss');
  await page.click('#fileSudo');
  await page.waitForFunction(()=>!document.getElementById('fileSudo').checked&&!busy);
  // Back to the folder before /root, so history is as it was.
  await page.click('#navBack');
  await page.waitForFunction(()=>document.getElementById('location').value==='/home/user/folder'&&!busy);

  await page.click('#termTab');
  assert.deepEqual(await page.evaluate(()=>window.opened),['space','','','space']);
  await page.click('#disconnect');
  await page.click('#dismiss');
  assert.equal(await page.$$eval('.shellTab',list=>list.length),2);
  await page.click('.shellTab.selected button:last-child');
  await page.click('#apply');
  await page.waitForSelector('#filePage',{visible:true});
  await page.click('#navBack');
  await page.waitForFunction(()=>document.getElementById('location').value==='/home/user');
  await page.click('#navBack');
  assert.equal(await page.evaluate(()=>activeShell.id),1);
  assert.equal(await page.evaluate(()=>[...nextViews,...previousViews].some(v=>v.shell===2)),false);
  await page.click('#disconnect');
  await page.click('#apply');
  await page.waitForSelector('.shellTab',{hidden:true});
  assert.equal(await page.evaluate(()=>previousViews.length+nextViews.length),0);
  assert.equal(await shown('#welcome'),true);
  assert.equal(await page.$eval('#logOutput',n=>n.childElementCount),0);
  await page.click('#servers .more');
  assert.match(await page.$eval('#file',n=>n.textContent),/id_test/);

  await page.click('#rememberKey');
  await page.click('#next');
  await page.waitForSelector('#disconnect',{visible:true});
  await page.reload();
  await page.waitForSelector('#servers button');
  await page.click('#servers button');
  assert.doesNotMatch(await page.$eval('#file',n=>n.textContent),/id_test/);
  assert.equal(await page.$eval('#rememberKey',n=>n.checked),false);
  await page.click('#remove');
  await page.click('#apply');
  assert.equal(await page.$eval('#servers',n=>n.childElementCount),0);
  await page.click('#add');
  await page.type('#address','shell.test');
  await page.type('#user','user');
  await page.click('#direct');
  await page.click('#next');
  await page.click('#confirmed');
  await page.select('#method','password');
  await page.type('#password','sample-password');
  // The server asks for a one-time code over the running login; declining
  // ends that login, answering lets it finish.
  await page.evaluate(()=>{window.askCode=true;});
  await page.click('#next');
  await page.waitForSelector('#promptDialog[open]');
  assert.equal(await page.$eval('#dialog',n=>n.open),true);
  assert.equal(await page.$eval('#promptHost',n=>n.textContent),'user@shell.test:22');
  assert.equal(await page.$eval('#promptText',n=>n.textContent),'Two-factor login');
  assert.equal(await page.$eval('#promptOk',n=>n.disabled),false);
  assert.equal(await page.$eval('#next',n=>n.disabled),true);
  await page.keyboard.press('Escape');
  await page.waitForFunction(()=>document.getElementById('error').textContent==='ยกเลิกการยืนยันตัวตนแล้ว');
  assert.deepEqual(await page.evaluate(()=>window.answers.at(-1)),[41,[],false]);
  assert.equal(await page.$eval('#dialog',n=>n.open),true);
  assert.equal(await page.$eval('#password',n=>n.value),'');
  await page.type('#password','sample-password');
  await page.evaluate(()=>{window.askCode=true;});
  await page.click('#next');
  await page.waitForSelector('#promptDialog[open]');
  assert.equal(await page.$eval('#promptFields input',n=>n.type),'password');
  assert.equal(await page.evaluate(()=>document.activeElement===document.querySelector('#promptFields input')),true);
  await page.keyboard.type('123456');
  await page.keyboard.press('Enter');
  await page.waitForSelector('.xterm',{visible:true});
  assert.deepEqual(await page.evaluate(()=>window.answers.at(-1)),[41,['123456'],true]);
  assert.equal(await page.$eval('#promptDialog',n=>n.open),false);
  assert.equal(await page.$('#promptFields input'),null);
  // Rounds queue; one that no longer waits is dropped; a message without
  // questions is only shown; an echoed question is shown as typed.
  await page.evaluate(()=>{
    emit('blu:prompt',{ID:50,Host:'h',Name:'Duo',Instruction:'',Questions:[{Text:'Passcode or option (1-3): ',Echo:true},{Text:'PIN: ',Echo:false}]});
    emit('blu:prompt',{ID:51,Host:'h',Name:'',Instruction:'',Questions:[{Text:'Code: ',Echo:false}]});
  });
  assert.deepEqual(await page.$$eval('#promptFields input',l=>l.map(i=>i.type)),['text','password']);
  assert.match(await page.$eval('#promptFields',n=>n.textContent),/Passcode or option \(1-3\):PIN:/);
  await page.evaluate(()=>emit('blu:prompt-end',50));
  assert.equal(await page.$eval('#promptFields',n=>n.textContent),'Code:');
  assert.equal(await page.$eval('#promptText',n=>n.hidden),true);
  await page.evaluate(()=>emit('blu:prompt-end',51));
  assert.equal(await page.$eval('#promptDialog',n=>n.open),false);
  await page.evaluate(()=>emit('blu:prompt',{ID:0,Host:'user@shell.test:22',Name:'',Instruction:'Pushed a login request to your phone',Questions:null}));
  assert.equal(await page.$eval('#notice',n=>n.textContent),'user@shell.test:22 · Pushed a login request to your phone');
  assert.equal(await page.$eval('#promptDialog',n=>n.open),false);
  assert.equal(await page.evaluate(()=>window.answers.length),2);
  assert.equal(await page.$eval('#password',n=>n.value),'');
  assert.equal(await page.$eval('#overview',n=>n.hidden),true);
  assert.equal(await page.evaluate(()=>running),false);
  assert.equal(await page.$eval('#navBack',b=>b.disabled),true);
  assert.equal(await page.evaluate(()=>JSON.stringify([localStorage,sessionStorage]).includes('sample-password')),false);
  assert.equal(await page.evaluate(()=>JSON.parse(sessionStorage.profiles)[0].direct),true);
  await page.click('#toolTab');
  assert.equal(await page.evaluate(()=>window.probes),undefined);
  await page.click('#checkTools');
  assert.equal(await page.evaluate(()=>window.probes),1);
  assert.deepEqual(errors,[]);
  console.log('No sample profile, one-time code prompt, sudo files and editor, import, jump host, known_hosts, terminal search, zoom, save and reconnect, key passphrase prompt, port forwarding, transfer queue, log viewer, server health, database manager, multi-server monitoring, back/forward, nested dialogs, hosting, SSH tools, previews, terminal tabs, SFTP, editor review, restore, password/direct login, accounts, UI profile reuse, live sampling, pause, resume, opt-out and removal passed');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
