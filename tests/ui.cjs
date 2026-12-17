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
    SavedKey:async()=>sessionStorage.getItem('key')||'',
    ChooseKey:async()=>'id_test',
    Connect:async(p,pass,remember)=>{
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
  await page.type('#pass','sample-password');
  await page.click('#next');
  await page.waitForSelector('#servers button');
  assert.equal(await page.evaluate(()=>JSON.stringify(localStorage).includes('sample-password')),false);
  await page.reload();
  await page.click('#servers button');
  assert.match(await page.$eval('#file',n=>n.textContent),/id_test/);
  assert.equal(await page.$eval('#pass',n=>n.value),'');
  await page.click('#rememberKey');
  await page.click('#next');
  await page.waitForSelector('#disconnect',{visible:true});
  await page.reload();
  await page.click('#servers button');
  assert.doesNotMatch(await page.$eval('#file',n=>n.textContent),/id_test/);
  assert.equal(await page.$eval('#rememberKey',n=>n.checked),false);
  await page.click('#remove');
  assert.equal(await page.$eval('#servers',n=>n.childElementCount),0);
  assert.deepEqual(errors,[]);
  console.log('UI profile reuse, opt-out and removal passed');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
