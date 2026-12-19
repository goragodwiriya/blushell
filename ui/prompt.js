'use strict';
// Questions a server asks while logging in (keyboard-interactive), such as
// a one-time code after the key or password. Go sends each round as
// blu:prompt and waits for api.Answer; blu:prompt-end closes a round that
// no longer waits. Answers live only in the form until they are sent.
const promptQueue=[];
let promptOpen=null;
function showPrompt(p){
  const text=[p.Name,p.Instruction].map(s=>(s||'').trim()).filter(Boolean).join('\n');
  if(!p.Questions?.length){
    // A message without questions, such as "push sent to your phone".
    if(text)notify(p.Host+' · '+text);
    return;
  }
  if(promptOpen){promptQueue.push(p);return;}
  promptOpen=p;
  $('promptTitle').textContent=p.Sudo?'รหัสผ่าน sudo':'เซิร์ฟเวอร์ขอยืนยันตัวตนเพิ่ม';
  $('promptNote').textContent=p.Sudo
    ?'ใช้เปิดไฟล์ด้วยสิทธิ์ root ผ่าน sudo และไม่บันทึก · ถามใหม่เมื่อปิด sudo หรือตัดการเชื่อมต่อ'
    :'คำตอบใช้กับการเข้าสู่ระบบครั้งนี้เท่านั้นและไม่บันทึก · เมื่อเข้าสู่ระบบแล้ว ส่วนอื่นของโปรแกรมใช้การเชื่อมต่อนี้ร่วมกันโดยไม่ถามซ้ำ';
  $('promptHost').textContent=p.Host;
  $('promptText').textContent=text;
  $('promptText').hidden=!text;
  $('promptFields').replaceChildren(...p.Questions.map(q=>{
    const label=element('label',q.Text.trim()||'คำตอบ');
    const input=element('input');
    input.type=q.Echo?'text':'password';
    input.autocomplete='off';input.spellcheck=false;
    label.append(input);
    return label;
  }));
  $('promptDialog').querySelectorAll('button').forEach(b=>b.disabled=false);
  $('promptDialog').showModal();
  $('promptFields').querySelector('input').focus();
}
function closePrompt(){
  promptOpen=null;
  $('promptFields').replaceChildren();
  $('promptDialog').close();
  if(promptQueue.length)showPrompt(promptQueue.shift());
}
function answerPrompt(ok){
  const p=promptOpen;
  if(!p)return;
  const answers=ok?[...$('promptFields').querySelectorAll('input')].map(i=>i.value):[];
  closePrompt();
  api.Answer(p.ID,answers,ok).catch(()=>{});
}
function endPrompt(id){
  const i=promptQueue.findIndex(p=>p.ID===id);
  if(i>=0)promptQueue.splice(i,1);
  if(promptOpen?.ID===id)closePrompt();
}
function wirePrompt(){
  window.runtime?.EventsOn?.('blu:prompt',showPrompt);
  window.runtime?.EventsOn?.('blu:prompt-end',endPrompt);
  $('promptForm').onsubmit=e=>{e.preventDefault();answerPrompt(true);};
  $('promptCancel').onclick=()=>answerPrompt(false);
  $('promptDialog').oncancel=e=>{e.preventDefault();answerPrompt(false);};
}
