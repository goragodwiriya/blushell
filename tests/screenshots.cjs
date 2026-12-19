// Takes the screenshots in docs/ from the real UI with a mock bridge:
//   PUPPETEER_CORE=/path/to/puppeteer-core node tests/screenshots.cjs [dir]
// Every name and address below is made up. The committed files are then
// reduced to 256 colors, which keeps them at about a third of the size:
//   python3 -c "import glob,PIL.Image as I;[I.open(f).convert('RGB').quantize(256,I.Quantize.MEDIANCUT,dither=I.Dither.NONE).save(f,optimize=True) for f in glob.glob('docs/*.png')]"
const {pathToFileURL}=require('node:url');
const {resolve}=require('node:path');
const {launch}=require(process.env.PUPPETEER_CORE || 'puppeteer-core');
const out=resolve(process.argv[2]||'docs');

// The hosting tasks as Go lists them, so the page shows the real catalogue.
function hostingOperations(){
  const source=require('node:fs').readFileSync(resolve(__dirname,'../hosting.go'),'utf8');
  return [...source.matchAll(/^\t\{"(\w+)", "([\w-]+)", "([^"]+)", "([^"]*)", (true|false), (true|false),/gm)]
    .map(([,Group,Code,Label,Fields,Write,Sudo])=>({Group,Code,Label,Fields,Write:Write==='true',Sudo:Sudo==='true'}));
}

function mock(operations){
  const now=Math.floor(Date.now()/1000);
  const g='\x1b[01;32m',b='\x1b[01;34m',c='\x1b[01;36m',r='\x1b[0m',green='\x1b[32m',bold='\x1b[1m',dim='\x1b[90m';
  const prompt=g+'ubuntu@web-01'+r+':'+b+'~'+r+'$ ';
  window.terminalText=[
    'Welcome to Ubuntu 24.04.1 LTS (GNU/Linux 6.8.0-50-generic x86_64)','',
    '  System load:  0.52               Processes:             168',
    '  Usage of /:   39.3% of 78.17GB   Users logged in:       1',
    '  Memory usage: 57%                IPv4 address for eth0: 203.0.113.10','',
    'Last login: Fri Dec 18 21:04:12 2026 from 198.51.100.24',
    prompt+'systemctl status nginx --no-pager',
    green+'●'+r+' nginx.service - A high performance web server and a reverse proxy server',
    '     Loaded: loaded (/usr/lib/systemd/system/nginx.service; '+bold+'enabled'+r+'; preset: '+bold+'enabled'+r+')',
    '     Active: '+g+'active (running)'+r+' since Mon 2026-12-07 08:12:31 +07; 1 week 5 days ago',
    '       Docs: man:nginx(8)','   Main PID: 1098 (nginx)','      Tasks: 5 (limit: 9387)','     Memory: 12.4M (peak: 18.9M)',
    '     CGroup: /system.slice/nginx.service',
    '             ├─1098 "nginx: master process /usr/sbin/nginx -g daemon on; master_process on;"',
    '             ├─1102 "nginx: worker process"','             └─1103 "nginx: worker process"',
    prompt+'df -h / /var/www',
    'Filesystem      Size  Used Avail Use% Mounted on','/dev/nvme0n1p2   78G   31G   44G  42% /','/dev/nvme1n1    196G   88G   99G  48% /var/www',
    prompt+'ls -l --color /var/www',
    'total 12',
    'drwxr-xr-x 6 shop   shop   4096 Dec 19 08:55 '+b+'shop.example.net'+r,
    'drwxr-xr-x 4 shop   shop   4096 Dec 12 10:20 '+b+'blog.example.net'+r,
    'lrwxrwxrwx 1 root   root     22 Dec 18 21:00 '+c+'current'+r+' -> /var/www/shop.example.net',
    prompt].join('\r\n');
  window.nginxConf=['server {','    listen 80;','    listen [::]:80;','    server_name shop.example.net www.shop.example.net;','    root /var/www/shop.example.net/public;','    index index.php index.html;','',
    '    client_max_body_size 32m;','','    location / {','        try_files $uri $uri/ /index.php?$query_string;','    }','',
    '    location ~ \\.php$ {','        include snippets/fastcgi-php.conf;','        fastcgi_pass unix:/run/php/php8.3-fpm.sock;','    }','',
    '    location ~ /\\.(?!well-known) {','        deny all;','    }','',
    '    access_log /var/log/nginx/shop.example.net.access.log;','    error_log /var/log/nginx/shop.example.net.error.log;','}',''].join('\n');
  const t=(now-3600)*1e6,m=60e6;
  window.journal=[
    [0,6,'systemd[1]','Starting certbot.service - Certbot...'],[0.1,6,'systemd[1]','certbot.service: Deactivated successfully.'],
    [2,6,'CRON[48213]','(root) CMD (test -x /usr/sbin/anacron || { cd / && run-parts --report /etc/cron.hourly; })'],
    [5,6,'sshd[48377]','Accepted publickey for deploy from 198.51.100.24 port 51544 ssh2: ED25519 SHA256:3Fq…'],
    [5.1,6,'sshd[48377]','pam_unix(sshd:session): session opened for user deploy(uid=1001) by deploy(uid=0)'],
    [9,4,'php-fpm8.3[1287]','[pool www] seems busy (you may need to increase pm.start_servers, or pm.min/max_spare_servers), spawning 8 children'],
    [12,5,'kernel','[UFW BLOCK] IN=eth0 OUT= SRC=192.0.2.77 DST=203.0.113.10 PROTO=TCP SPT=40112 DPT=3306'],
    [14,6,'fail2ban.actions[812]','NOTICE [sshd] Ban 192.0.2.77'],
    [18,3,'nginx[1098]','[error] 1102#1102: *88213 upstream timed out (110: Connection timed out) while reading response header from upstream, client: 198.51.100.40'],
    [18.2,4,'nginx[1098]','[warn] 1102#1102: *88214 an upstream response is buffered to a temporary file'],
    [25,6,'systemd[1]','Started php8.3-fpm.service - The PHP 8.3 FastCGI Process Manager.'],
    [31,6,'mariadbd[941]','[Note] InnoDB: Buffer pool(s) load completed'],
    [37,6,'postfix/smtp[48801]','4B1C21A0F2: to=<orders@example.org>, relay=mx.example.org[192.0.2.25]:25, delay=0.42, status=sent (250 2.0.0 Ok)'],
    [42,3,'sshd[48930]','error: kex_exchange_identification: Connection closed by remote host'],
    [44,6,'sshd[48931]','Connection closed by authenticating user root 192.0.2.91 port 60212 [preauth]'],
    [48,6,'CRON[49010]','(shop) CMD (php /var/www/shop.example.net/artisan schedule:run >> /dev/null 2>&1)'],
    [52,6,'systemd[1]','Starting logrotate.service - Rotate log files...'],[52.2,6,'systemd[1]','logrotate.service: Deactivated successfully.'],
    [55,4,'redis-server[880]','WARNING Memory overcommit must be enabled! Without it, a background save or replication may fail under low memory condition.'],
    [58,6,'sudo[49102]','ubuntu : TTY=pts/0 ; PWD=/home/ubuntu ; USER=root ; COMMAND=/usr/bin/systemctl reload nginx']]
    .map(([min,Level,Source,Text])=>({Time:t+min*m,Level,Source,Text}));
  window.findings=[
    {ID:'failed:dovecot',Level:'critical',Group:'services',Title:'บริการขัดข้อง: dovecot.service',Detail:'หยุดทำงานด้วยข้อผิดพลาดเมื่อ 12 นาทีที่แล้ว',Evidence:['dovecot: Fatal: service(imap-login) access(/run/dovecot/login/) failed: Permission denied'],
      Fixes:[{Label:'เริ่มใหม่',Kind:'command',Code:'health/restart',Target:'dovecot.service',Write:true},{Label:'เปิดใน Log',Kind:'log',Code:'journal',Unit:'dovecot.service'}]},
    {ID:'cert:blog',Level:'warning',Group:'web',Title:'ใบรับรอง blog.example.net จะหมดอายุใน 9 วัน',Detail:'Certbot ต่ออายุไม่สำเร็จ 2 ครั้งล่าสุด',Fixes:[{Label:'เปิด Log ของ certbot',Kind:'log',Target:'/var/log/letsencrypt/letsencrypt.log'}]},
    {ID:'updates',Level:'warning',Group:'system',Title:'มีอัปเดตความปลอดภัย 6 รายการ',Detail:'openssl, libssl3t64, nginx-common และอื่น ๆ',Fixes:[{Label:'ดูรายการ',Kind:'command',Code:'apt-upgradable',Write:false}]},
    {ID:'scanners',Level:'info',Group:'security',Title:'IP ที่สแกนเว็บบ่อย 3 รายการ',Detail:'192.0.2.77 ขอ /wp-login.php 412 ครั้งใน 1 ชั่วโมง',Evidence:['192.0.2.77 · 412 คำขอ','198.51.100.9 · 133 คำขอ','203.0.113.250 · 61 คำขอ'],
      Fixes:[{Label:'บล็อกด้วย UFW',Kind:'command',Code:'block-ip',Target:'192.0.2.77',Write:true}]},
    {ID:'disk',Level:'ok',Group:'system',Title:'พื้นที่ดิสก์',Detail:'/ ใช้ไป 42% · /var/www ใช้ไป 48%'},
    {ID:'memory',Level:'ok',Group:'system',Title:'หน่วยความจำ',Detail:'เหลือใช้ได้ 43% · Swap ใช้ 5%'},
    {ID:'firewall',Level:'ok',Group:'security',Title:'Firewall',Detail:'UFW เปิดอยู่ · อนุญาต 22, 80, 443'},
    {ID:'nginx-test',Level:'ok',Group:'web',Title:'ค่าตั้ง Nginx',Detail:'nginx -t ผ่าน'}];
  const MiB=1024, GiB=1048576; // the bridge reports memory and disk in KiB
  const services=[['nginx','active','running'],['php8.3-fpm','active','running'],['mariadb','active','running'],['redis-server','active','running'],
    ['ssh','active','running'],['cron','active','running'],['fail2ban','active','running'],['postfix','active','exited'],['certbot.timer','active','waiting'],['ufw','active','exited']]
    .map(([n,State,Detail])=>({Name:n.includes('.')?n:n+'.service',State,Detail}));
  const snapshot={Hostname:'web-01',OS:'Ubuntu 24.04.1 LTS',Kernel:'6.8.0-50-generic',Uptime:1075100,CPU:23.4,Cores:4,
    Memory:8*GiB,MemoryUsed:4.6*GiB,Swap:2*GiB,SwapUsed:0.1*GiB,Disk:80*GiB,DiskUsed:31.4*GiB,Systemd:true,Services:services,Load:['0.52','0.38','0.41']};
  const profiles=[
    {Target:{Host:'web-01.example.net',Port:22,User:'ubuntu'},Fingerprint:'SHA256:7lVq2Gm9mZ0V0bq5tC3kP1xN8f2hR4aY6sW9uE1dK3o',KeyType:'ssh-ed25519',name:'web-01',rememberKey:true,customers:[]},
    {Target:{Host:'db-01.example.net',Port:22,User:'ops'},Fingerprint:'SHA256:Qm4b8Zc2Tn6Vx1Lr5Hk9Pd3Fs7Ja0We2Yu4Io6Gt8Bn',KeyType:'ssh-ed25519',name:'db-01',rememberKey:true,customers:[]},
    {Target:{Host:'10.0.20.15',Port:22,User:'deploy'},Fingerprint:'SHA256:Xk2Lm8Nq4Rp6St0Uv3Wx5Yz7Ab9Cd1Ef3Gh5Ij7Kl9M',KeyType:'ssh-ed25519',name:'app-02',rememberKey:true,customers:[],
      Jump:{Target:{Host:'bastion.example.net',Port:22,User:'deploy'},Fingerprint:'SHA256:Bn8Gt6Io4Yu2We0Ja7Fs3Pd9Hk5Lr1Vx6Tn2Zc8Qm4b',KeyType:'ssh-ed25519'}},
    {Target:{Host:'mail.example.net',Port:2222,User:'admin'},Fingerprint:'SHA256:Hk5Lr1Vx6Tn2Zc8Qm4bBn8Gt6Io4Yu2We0Ja7Fs3Pd9',KeyType:'ssh-ed25519',name:'mail',rememberKey:true,customers:[]}];
  let tick=0;
  const wave=(base,amp,period,phase=0)=>base+amp*Math.sin((tick+phase)/period)+amp*0.35*Math.sin((tick+phase)*1.7);
  window.events={};
  window.emit=(name,data)=>(window.events[name]||[]).forEach(fn=>fn(data));
  window.runtime={EventsOn:(name,fn)=>(window.events[name]||=[]).push(fn),ClipboardGetText:async()=>'',ClipboardSetText:async()=>true};
  window.shellOutput={};
  window.go={main:{Desktop:{
    Profiles:async()=>profiles,
    SaveProfiles:async()=>{},
    SavedKey:async()=>'/home/me/.ssh/id_ed25519',
    ChooseKey:async()=>'/home/me/.ssh/id_ed25519',
    Login:async()=>structuredClone(snapshot),
    Refresh:async()=>structuredClone(snapshot),
    Tick:async process=>{
      tick++;
      return {CPU:wave(24,7,5),Memory:8*GiB,MemoryUsed:wave(4.6,0.05,9)*GiB,Swap:2*GiB,SwapUsed:0.1*GiB,Load:['0.52','0.38','0.41'],Uptime:1075100+tick,
        Receive:wave(360,120,4)*1024,Transmit:wave(125,40,3)*1024,DiskIO:{Read:wave(3.2,2.4,3)*MiB*1024,Write:wave(1.4,0.9,4,2)*MiB*1024,Busy:wave(16,8,4),Device:'nvme0n1'},
        Processes:process?[
          {PID:1287,User:'www-data',Name:'php-fpm8.3',CPU:12.4,Memory:3.1,Command:'php-fpm: pool www'},
          {PID:941,User:'mysql',Name:'mariadbd',CPU:6.8,Memory:9.4,Command:'/usr/sbin/mariadbd'},
          {PID:1102,User:'www-data',Name:'nginx',CPU:1.9,Memory:0.6,Command:'nginx: worker process'},
          {PID:880,User:'redis',Name:'redis-server',CPU:0.7,Memory:1.2,Command:'/usr/bin/redis-server 127.0.0.1:6379'}]:null};
    },
    Pause:async()=>{},
    Disconnect:async()=>{},
    Transfers:async()=>window.batches||[],
    Tunnels:async()=>window.tunnels||[],
    Operations:async()=>operations,
    Tools:async()=>Object.fromEntries(toolbox.flatMap(([,items])=>items.map(([,code])=>[code,!/docker|podman|psql/.test(code)]))),
    Preview:async(action,target,admin)=>(admin?'sudo -- ':'')+action,
    Hosting:async group=>group==='web'?{Source:'PANEL',Rows:[
      ['shop.example.net','shop','8.3','enabled','2027-03-02','BluHost'],
      ['blog.example.net','shop','8.3','enabled','2027-02-11','BluHost'],
      ['studio.example.net','studio','8.2','suspended',null,'BluHost'],
      ['api.example.net','nginx',null,'enabled','2027-01-28','BluShell'],
      ['docs.example.net','nginx','8.3','disabled',null,'BluShell']]}:{Source:'PANEL',Rows:[]},
    Accounts:async()=>({Panel:true,Self:'ubuntu',UIDMin:1000,UIDMax:60000,Accounts:[
      {Name:'shop',UID:1003,GID:1003,Customer:'shop',Status:'active',Sites:2,Groups:'shop,sftp',Home:'/home/shop',Shell:'/usr/sbin/nologin'},
      {Name:'studio',UID:1004,GID:1004,Customer:'studio',Status:'suspended',Sites:1,Groups:'studio,sftp',Home:'/home/studio',Shell:'/usr/sbin/nologin'},
      {Name:'ubuntu',UID:1000,GID:1000,Groups:'ubuntu,sudo,adm',Home:'/home/ubuntu',Shell:'/bin/bash',Sessions:1},
      {Name:'deploy',UID:1001,GID:1001,Groups:'deploy,www-data',Home:'/home/deploy',Shell:'/bin/bash'},
      {Name:'backup',UID:1002,GID:1002,Groups:'backup',Home:'/home/backup',Shell:'/bin/bash'},
      {Name:'root',UID:0,GID:0,Groups:'root',Home:'/root',Shell:'/bin/bash'},
      {Name:'www-data',UID:33,GID:33,Groups:'www-data',Home:'/var/www',Shell:'/usr/sbin/nologin'},
      {Name:'mysql',UID:110,GID:113,Groups:'mysql',Home:'/nonexistent',Shell:'/bin/false'}]}),
    OpenShell:async()=>(window.shellSeq=(window.shellSeq||0)+1),
    ShellRead:async id=>{
      if(window.shellOutput[id])return new Promise(()=>{});
      window.shellOutput[id]=true;
      return btoa(String.fromCharCode(...new TextEncoder().encode(window.terminalText)));
    },
    ShellWrite:async()=>{},ResizeShell:async()=>{},CloseShell:async()=>{},
    Files:async(dir,sudo)=>{
      const day=86400,entry=(Name,kind,Mode,Size,age)=>({Name,Mode,Size,Modified:now-age,Directory:kind==='d',Regular:kind==='f',Link:kind==='l'});
      return {Path:dir||'/var/www/shop.example.net',Entries:[
        entry('assets','d','drwxr-xr-x',4096,2*day),entry('uploads','d','drwxrwxr-x',4096,3600),entry('vendor','d','drwxr-xr-x',4096,12*day),
        entry('.htaccess','f','-rw-r--r--',612,40*day),entry('config.php','f','-rw-r-----',2306,5*day),entry('index.php','f','-rw-r--r--',418,40*day),
        entry('site-backup-2026-12-18.tar.gz','f','-rw-------',184549376,day)]};
    },
    OpenEditor:async path=>({Path:path,Text:window.nginxConf,Revision:'r1',Mode:'-rw-r--r--',Versions:[{ID:'v1',Saved:now-7200,Bytes:1240}]}),
    ReadText:async path=>({Path:path,Text:window.nginxConf}),
    ReadLog:async q=>({Entries:window.journal,Cursor:'c1'}),
    LogFiles:async()=>[{Path:'/var/log/syslog',Size:2048000,Readable:true},{Path:'/var/log/auth.log',Size:512000,Readable:false}],
    LogSites:async()=>({Source:'PANEL',Sites:[],Files:[]}),
    CheckHealth:async()=>({Root:true,Checked:now,Skipped:[],Findings:window.findings}),
    DBOverview:async()=>({Version:'10.11.8-MariaDB-0ubuntu0.24.04.1',Panel:true,Error:'',
      Databases:[{Name:'shop_db',Charset:'utf8mb4',Tables:24,Size:58720256,Owner:'shop',System:false},{Name:'blog_db',Charset:'utf8mb4',Tables:12,Size:9437184,Owner:'shop',System:false},
        {Name:'studio_db',Charset:'utf8mb4',Tables:31,Size:23068672,Owner:'studio',System:false},{Name:'information_schema',Charset:'utf8mb3',Tables:79,Size:0,System:true,Owner:''},
        {Name:'mysql',Charset:'utf8mb4',Tables:31,Size:2621440,System:true,Owner:''}],
      Accounts:[{User:'shop',Host:'localhost',Owner:'shop'},{User:'studio',Host:'localhost',Owner:'studio'},{User:'root',Host:'localhost',Owner:''}]}),
    DBTables:async()=>({Failed:-1,Statements:[{SQL:'tables',Done:true,Affected:-1,Results:[{Columns:['name','type','engine','row_estimate','size','collation','updated','comment'],
      Rows:[['customers','BASE TABLE','InnoDB','4210','1589248','utf8mb4_unicode_ci','2026-12-18 21:10:04',''],['orders','BASE TABLE','InnoDB','18342','6832128','utf8mb4_unicode_ci','2026-12-19 08:55:12',''],
        ['order_items','BASE TABLE','InnoDB','52109','9977856','utf8mb4_unicode_ci','2026-12-19 08:55:12',''],['products','BASE TABLE','InnoDB','860','4210688','utf8mb4_unicode_ci','2026-12-17 16:02:45',''],
        ['sessions','BASE TABLE','InnoDB','1288','245760','utf8mb4_unicode_ci','2026-12-19 09:01:33',''],['v_daily_sales','VIEW',null,null,null,null,null,'VIEW']]}]}]}),
    DBTable:async q=>({Error:'',More:true,Create:'',
      Columns:{Columns:[],Rows:[['id','int(10) unsigned','int','NO','PRI',null,'auto_increment',''],['customer_id','int(10) unsigned','int','NO','MUL',null,'',''],['total','decimal(10,2)','decimal','NO','',null,'',''],['status','varchar(16)','varchar','NO','','pending','',''],['created_at','datetime','datetime','NO','',null,'','']]},
      Indexes:{Columns:['name','unique','columns','type'],Rows:[['PRIMARY','UNIQUE','id','BTREE'],['customer_id','','customer_id','BTREE']]},
      Rows:{Columns:['id','customer_id','total','status','created_at'],Rows:[
        ['18342','2051','1290.00','paid','2026-12-19 08:55:12'],['18341','118','450.50','paid','2026-12-19 08:41:37'],['18340','3920','2890.00','shipped','2026-12-19 08:12:05'],
        ['18339','77','159.00','pending','2026-12-19 07:58:44'],['18338','2051','620.00','shipped','2026-12-19 07:30:19'],['18337','1440','3200.00','paid','2026-12-19 06:47:52'],
        ['18336','905','89.00','cancelled','2026-12-19 05:16:08'],['18335','3311','1750.00','shipped','2026-12-18 23:59:31'],['18334','42','990.00','shipped','2026-12-18 22:14:26'],
        ['18333','2760','310.00','paid','2026-12-18 21:43:10'],['18332','118','1480.00','shipped','2026-12-18 20:05:57'],['18331','1999','75.00','refunded','2026-12-18 19:22:40']]}}),
    StartTunnel:async spec=>({ID:1,Spec:spec,Address:'127.0.0.1:'+spec.listen,Running:true,Active:0,Total:0,Sent:0,Received:0,Error:''}),
    StopTunnel:async()=>{},
    StartWatch:async()=>true,
    WatchTick:async id=>({CPU:[0,61.2,8.4,17.9][id%4],Memory:[0,16,4,8][id%4]*GiB,MemoryUsed:[0,11.3,1.2,3.1][id%4]*GiB,Disk:[0,500,40,120][id%4]*GiB,DiskUsed:[0,322,9.1,88][id%4]*GiB,
      DiskIO:{Read:[0,24,0.1,0.4][id%4]*MiB*1024,Write:[0,9,0.05,1.1][id%4]*MiB*1024,Busy:[0,46,1,6][id%4]},Receive:[0,2.4,0.2,0.9][id%4]*MiB*1024,Transmit:[0,1.1,0.1,1.6][id%4]*MiB*1024,
      Load:['1.92','1.60','1.41'],Systemd:true,Services:id%4===3?[{Name:'postfix.service',State:'active'},{Name:'dovecot.service',State:'failed'}]:[]}),
    StopWatch:async()=>{},StopWatches:async()=>{},
    Answer:async()=>true,
  }}};
}

(async()=>{
  const browser=await launch({executablePath:process.env.CHROME||'/usr/bin/google-chrome',headless:true});
  try{
    const page=await browser.newPage();
    const errors=[];
    page.on('pageerror',e=>errors.push(e.message));
    await page.setViewport({width:1220,height:820});
    await page.evaluateOnNewDocument(mock,hostingOperations());
    await page.goto(pathToFileURL(resolve(__dirname,'../ui/index.html')).href);
    const shot=async name=>{
      await new Promise(r=>setTimeout(r,250));
      await page.screenshot({path:resolve(out,name+'.png')});
      console.log(name+'.png');
    };
    await page.waitForSelector('#servers .item');
    await page.click('#servers .item');
    await page.waitForFunction(()=>current&&!busy&&running);
    // Sixty seconds of samples, so the charts are full.
    await page.evaluate(async()=>{
      for(let i=0;i<60;i++){
        const v=await api.Tick(false);
        historyPoints.push({time:0,cpu:v.CPU,ram:v.MemoryUsed*100/v.Memory,read:v.DiskIO.Read,write:v.DiskIO.Write});
      }
      const now=performance.now();
      historyPoints.forEach((p,i)=>p.time=now-(historyPoints.length-1-i)*1000);
      drawTelemetry();
    });
    await shot('overview');
    const idle=()=>page.waitForFunction(()=>!busy);

    await page.click('#termTab');
    await page.waitForFunction(()=>activeShell?.term.buffer.active.length>25);
    await shot('terminal');

    // A folder upload half done, a download finished and one waiting.
    await page.evaluate(()=>{
      const now=Date.now(),batch=o=>({Upload:false,Overwrite:false,Skipped:0,Failed:0,Errors:[],Current:'',Ended:0,...o});
      window.batches=[
        batch({ID:1,Label:'site-backup-2026-12-18.tar.gz',From:'/var/www/shop.example.net',To:'/home/me/Downloads',State:'done',Files:1,Finished:1,Bytes:184549376,Done:184549376,Moved:184549376,Started:now-41000,Ended:now-6000}),
        batch({ID:2,Upload:true,Label:'theme',From:'/home/me/projects/theme',To:'/var/www/shop.example.net/assets',State:'running',Files:148,Finished:83,Bytes:25165824,Done:14260633,Moved:14260633,Current:'theme/fonts/sarabun-600.woff2',Started:now-9000}),
        batch({ID:3,Upload:true,Label:'robots.txt',From:'/home/me/projects',To:'/var/www/shop.example.net',State:'queued',Files:1,Finished:0,Bytes:68,Done:0,Moved:0})];
    });
    await page.click('#fileTab');
    await page.waitForFunction(()=>document.getElementById('location').value==='/var/www/shop.example.net'&&!busy);
    await page.evaluate(()=>refreshTransfers());
    await page.waitForSelector('#transferPanel:not([hidden])');
    await page.evaluate(()=>document.getElementById('transferPanel').scrollIntoView({block:'end'}));
    await shot('files');
    await page.evaluate(()=>document.querySelector('.fileBar').scrollIntoView({block:'end'}));

    await page.evaluate(()=>openEditor('/etc/nginx/sites-available/shop.example.net.conf'));
    await page.waitForSelector('#editorDialog[open]');
    await page.evaluate(()=>editing.cm.setCursor({line:7,ch:28}));
    await shot('editor');
    await page.evaluate(()=>{
      const cm=editing.cm;
      cm.setValue(cm.getValue().replace('client_max_body_size 32m;','client_max_body_size 64m;\n    gzip on;\n    gzip_types text/css application/javascript application/json;'));
      reviewEdit();
    });
    await shot('editor-diff');
    await page.evaluate(async()=>{resumeEdit();editing.dirty=false;await exitEditor();});
    await page.waitForSelector('#editorDialog',{hidden:true});

    await page.click('#logTab');
    await page.waitForFunction(()=>document.getElementById('logOutput').innerText.includes('upstream timed out'));
    await idle();
    await shot('logs');

    await page.click('#healthTab');
    await page.waitForFunction(()=>document.querySelectorAll('.healthItem').length>3);
    await idle();
    await shot('health');

    await page.click('#users');
    await page.waitForFunction(()=>document.body.innerText.includes('studio'));
    await idle();
    await shot('users');

    await page.click('#dbTab');
    await page.waitForFunction(()=>document.body.innerText.includes('shop_db'));
    await idle();
    await page.evaluate(()=>selectDatabase('shop_db'));
    await page.waitForFunction(()=>document.body.innerText.includes('order_items'));
    await idle();
    await page.evaluate(()=>selectTable('orders','rows'));
    await page.waitForFunction(()=>document.body.innerText.includes('18342'));
    await idle();
    await shot('database');

    await page.click('#hostingTab');
    await page.waitForSelector('#inventoryReload:not([hidden])');
    await page.click('#inventoryReload');
    await page.waitForFunction(()=>document.body.innerText.includes('docs.example.net'));
    await idle();
    await shot('hosting');

    await page.click('#toolTab');
    await page.waitForFunction(()=>document.querySelector('[data-tool][data-available]'));
    await idle();
    await shot('tools');

    await page.click('#tunnelTab');
    await page.evaluate(()=>{
      const state=(ID,Address,Active,Total,Sent,Received)=>({ID,Address,Running:true,Active,Total,Sent,Received,Error:''});
      window.tunnels=[state(1,'127.0.0.1:3307',2,14,1843200,58720256),state(2,'127.0.0.1:1080',5,212,4718592,96468992),state(3,'127.0.0.1:9000',0,3,20480,412672)];
      tunnelRows=[
        {spec:{kind:'L',listen:3307,host:'127.0.0.1',port:3306},saved:true,id:1},
        {spec:{kind:'D',listen:1080,host:'',port:0},saved:true,id:2},
        {spec:{kind:'R',listen:9000,host:'127.0.0.1',port:5173},saved:false,id:3}]
        .map(r=>({...r,error:'',state:{...window.tunnels[r.id-1],Spec:r.spec}}));
      renderTunnels();
    });
    await shot('tunnels');

    await page.click('#openFleet');
    await page.waitForSelector('#fleetDialog[open]');
    await page.evaluate(()=>{for(const p of profiles.slice(1,4))beginWatch(p,'','');});
    // The main server's card and three more.
    await page.waitForFunction(()=>document.querySelectorAll('#fleetCards .live').length===4);
    await new Promise(r=>setTimeout(r,2500));
    await shot('fleet');
    await page.keyboard.press('Escape');

    // A server that asks for a one-time code after the key.
    await page.evaluate(()=>emit('blu:prompt',{ID:7,Host:'ubuntu@web-01.example.net:22',Name:'',Instruction:'',Questions:[{Text:'Verification code: ',Echo:false}]}));
    await page.waitForSelector('#promptDialog[open]');
    await shot('prompt');
    if(errors.length)throw Error(errors.join('\n'));
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
