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
   window.go={main:{Desktop:{
    Inspect:async()=>'pin',
    Profiles:async legacy=>JSON.parse(sessionStorage.getItem('profiles'))||legacy,
    SaveProfiles:async list=>sessionStorage.setItem('profiles',JSON.stringify(list)),
    Pause:async()=>{},
    Accounts:async()=>sampleDirectory,
    Tick:async process=>{
      window.ticks=(window.ticks||0)+1;
      if(process)window.proc=true;
      return {CPU:window.ticks,Receive:100,Transmit:80,Memory:1000,MemoryUsed:300,
        Swap:0,Load:['1','2','3'],Uptime:500,
        Processes:process?[{Name:'test-job',PID:4,CPU:12,Memory:8}]:null};
    },
    SavedKey:async()=>sessionStorage.getItem('key')||'',
    ChooseKey:async()=>'id_test',
    Connect:async(p,remember)=>{
     if(remember)sessionStorage.setItem('key','id_test');
     return {...sample,Hostname:'test-host'};
    },
    ForgetKey:async()=>sessionStorage.removeItem('key'),
    Disconnect:async()=>{}
   }}};
  });
  await page.goto(pathToFileURL(resolve('ui/index.html')).href);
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
  await page.click('#servers button');
  await page.waitForFunction(()=>window.ticks>=2);
  assert.equal(await page.$eval('#dialog',n=>n.open),false);
  assert.equal(await page.evaluate(()=>window.proc),undefined);
  await page.click('#process');
  await page.waitForFunction(()=>document.querySelector('#dashboard tbody').textContent.includes('test-job'));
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
  await page.click('[data-category=important]');
  assert.equal(await page.$$eval('#userRows tr',rows=>rows.length),2);
  await page.click('[data-category=regular]');
  await page.type('#findUser','deploy');
  await page.click('#userDetail button');
  assert.equal(await page.evaluate(()=>JSON.parse(sessionStorage.profiles)[0].customers[0]),'1001:deploy');
  await page.click('#overview');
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
  assert.equal(await page.$eval('#servers',n=>n.childElementCount),0);
  assert.deepEqual(errors,[]);
  console.log('Accounts, UI profile reuse, live sampling, pause, resume, opt-out and removal passed');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
