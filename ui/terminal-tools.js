'use strict';
// Terminal tools that only read the screen: search, text size and saving.
// Nothing here writes to the SSH session.
const fontKey='blu-terminal-font',defaultFont=14;
let termFont=defaultFont,findTimer=0;
try{const saved=+localStorage.getItem(fontKey);if(saved>=9&&saved<=28)termFont=saved;}catch{}

function setFont(size){
  size=Math.max(9,Math.min(28,size));
  $('fontReset').textContent=size;
  $('fontSmaller').disabled=size<=9;$('fontBigger').disabled=size>=28;
  if(size===termFont)return;
  termFont=size;
  try{localStorage.setItem(fontKey,size);}catch{}
  // Hidden tabs refit when selected; the shell learns the new size then.
  for(const p of shells)p.term.options.fontSize=size;
  fitCurrent();
}

// Search walks the active buffer cell by cell, so wide characters, Thai
// marks and lines wrapped by the terminal map back to exact cells.
const findLimit=5000;
function findMatches(p){
  const query=$('findText').value;
  if(!query)return [];
  const pattern=new RegExp(query.replace(/[.*+?^${}()|[\]\\]/g,'\\$&'),$('findCase').checked?'g':'gi');
  const term=p.term,buf=term.buffer.active,cols=term.cols,cell=buf.getNullCell(),found=[];
  let text='',at=[],width=[];
  function scan(){
    if(text)for(const m of text.matchAll(pattern)){
      const first=m.index,last=m.index+m[0].length-1;
      found.push({start:at[first],length:at[last]+width[last]-at[first]});
      if(found.length>=findLimit)break;
    }
    text='';at=[];width=[];
  }
  for(let y=0;y<buf.length&&found.length<findLimit;y++){
    const line=buf.getLine(y);
    if(!line)continue;
    if(!line.isWrapped)scan();
    for(let x=0,end=Math.min(cols,line.length);x<end;x++){
      line.getCell(x,cell);
      const w=cell.getWidth();
      if(!w)continue;
      const chars=cell.getChars()||' ';
      for(let i=0;i<chars.length;i++){at.push(y*cols+x);width.push(w);}
      text+=chars;
    }
  }
  if(found.length<findLimit)scan();
  return found;
}
// Up searches toward older output. Typing keeps the current match if it
// still fits, otherwise takes the nearest one above it.
function findStep(up,typing=false){
  const p=activeShell;
  clearTimeout(findTimer);
  $('findText').classList.remove('missing');
  if(!p||!$('findText').value){$('findCount').textContent='';return;}
  const list=findMatches(p),cols=p.term.cols;
  if(!list.length){
    $('findCount').textContent='ไม่พบ';
    $('findText').classList.add('missing');
    p.term.clearSelection();
    return;
  }
  const sel=p.term.getSelectionPosition();
  const anchor=sel?sel.start.y*cols+sel.start.x:up?Infinity:-1;
  let i=typing?list.findLastIndex(m=>m.start<=anchor)
    :up?list.findLastIndex(m=>m.start<anchor):list.findIndex(m=>m.start>anchor);
  if(i<0)i=up||typing?list.length-1:0;
  const m=list[i],row=Math.floor(m.start/cols);
  p.term.select(m.start%cols,row,m.length);
  p.term.scrollToLine(Math.max(0,row-Math.floor(p.term.rows/2)));
  $('findCount').textContent=(i+1).toLocaleString()+'/'+list.length.toLocaleString()+(list.length>=findLimit?'+':'');
}
function openFind(){
  if(!activeShell)return;
  const bar=$('findBar'),input=$('findText');
  const picked=activeShell.term.getSelection();
  if(picked&&!picked.includes('\n')&&picked.length<=200)input.value=picked;
  bar.hidden=false;
  input.focus();input.select();
  if(input.value)findStep(true,true);
}
function closeFind(){
  $('findBar').hidden=true;
  clearTimeout(findTimer);
  activeShell?.term.focus();
}

// The normal buffer holds the whole session, even while a full-screen
// program shows the alternate one. Wrapped rows join back into one line.
function tabText(p){
  const buf=p.term.buffer.normal,lines=[];
  let text='';
  for(let y=0;y<buf.length;y++){
    const wraps=buf.getLine(y+1)?.isWrapped;
    text+=buf.getLine(y)?.translateToString(!wraps)??'';
    if(!wraps){lines.push(text);text='';}
  }
  while(lines.length&&!lines.at(-1))lines.pop();
  return lines.join('\n')+'\n';
}
async function saveTabText(){
  const p=activeShell;
  if(!p)throw Error('เปิดแท็บ Terminal ก่อน');
  if(await api.SaveTerminalText(p.label,tabText(p)))notify('บันทึกข้อความของ '+p.label+' แล้ว');
}

function wireTerminalTools(){
  $('findOpen').onclick=openFind;
  $('findClose').onclick=closeFind;
  $('findUp').onclick=()=>findStep(true);
  $('findDown').onclick=()=>findStep(false);
  $('findCase').onchange=()=>findStep(true,true);
  $('findText').oninput=()=>{clearTimeout(findTimer);findTimer=setTimeout(()=>findStep(true,true),150);};
  $('findText').onkeydown=e=>{
    if(e.key==='Enter'){e.preventDefault();findStep(!e.shiftKey);}
    else if(e.key==='Escape'){e.preventDefault();closeFind();}
  };
  $('saveText').onclick=()=>run(saveTabText);
  $('fontSmaller').onclick=()=>setFont(termFont-1);
  $('fontBigger').onclick=()=>setFont(termFont+1);
  $('fontReset').onclick=()=>setFont(defaultFont);
  setFont(termFont);
  // Ctrl+Shift keeps plain Ctrl combinations for the shell (Ctrl+- is undo
  // in readline). Capture runs before xterm sees the key.
  document.addEventListener('keydown',e=>{
    if(activePage!=='consolePage'||$('consolePage').hidden||document.querySelector('dialog[open]'))return;
    if(!e.ctrlKey||e.altKey||e.metaKey)return;
    const code=e.code,shift=e.shiftKey;
    let act=null;
    if(shift&&code==='KeyF')act=openFind;
    else if(code==='NumpadAdd'||shift&&code==='Equal')act=()=>setFont(termFont+1);
    else if(code==='NumpadSubtract'||shift&&code==='Minus')act=()=>setFont(termFont-1);
    else if(shift&&code==='Digit0')act=()=>setFont(defaultFont);
    if(!act)return;
    e.preventDefault();e.stopPropagation();
    if(!e.repeat||act!==openFind)act();
  },true);
  let wheel=0;
  $('screens').addEventListener('wheel',e=>{
    if(!e.ctrlKey)return;
    e.preventDefault();e.stopPropagation();
    wheel+=e.deltaY;
    if(Math.abs(wheel)>=40){setFont(termFont-Math.sign(wheel));wheel=0;}
  },{passive:false,capture:true});
}
