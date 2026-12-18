'use strict';
// Render over the visible xterm cells only. Never rewrite SSH bytes, cursor
// positions, ANSI escape sequences, scrollback or clipboard contents.
const terminalPalettes={
  dark:{
    background:'#0d192c',foreground:'#e3ebfd',cursor:'#6af3d2',cursorAccent:'#0d192c',selectionBackground:'#375791',
    black:'#495a71',red:'#ff878f',green:'#63dfad',yellow:'#ffce77',blue:'#80afff',magenta:'#cf9bff',cyan:'#5edcea',white:'#dae4f7',
    brightBlack:'#8da0bb',brightRed:'#ffa8ab',brightGreen:'#94f4bc',brightYellow:'#ffe99e',brightBlue:'#a4caff',brightMagenta:'#e5bdff',brightCyan:'#93f3fc',brightWhite:'#ffffff'
  },
  light:{
    background:'#fafbff',foreground:'#172944',cursor:'#165dd0',cursorAccent:'#ffffff',selectionBackground:'#bad5ff',
    black:'#151e31',red:'#b32436',green:'#00764e',yellow:'#935000',blue:'#145ac6',magenta:'#8240b9',cyan:'#006f88',white:'#64728a',
    brightBlack:'#5d6b7d',brightRed:'#ca2043',brightGreen:'#008559',brightYellow:'#a65a00',brightBlue:'#2b62d2',brightMagenta:'#a02e94',brightCyan:'#007b95',brightWhite:'#718096'
  }
};
const themeKey='blu-terminal-theme';
function palette(){
  return terminalPalettes[$('termTheme').value]||terminalPalettes.dark;
}
function initColors(){
  const select=$('termTheme');
  try{const saved=localStorage.getItem(themeKey);if(['light','dark','ansi'].includes(saved))select.value=saved;}catch{}
  function apply(){
    $('screens').style.backgroundColor=palette().background;
    for(const p of shells){
      clearColors(p);
      p.term.options.theme=palette();
      scheduleColors(p);
    }
  }
  select.onchange=()=>{
    try{localStorage.setItem(themeKey,select.value);}catch{}
    apply();activeShell?.term.focus();
  };
  apply();
}
function removeColors(item){
  // xterm indexes decorations by line. Remove them before disposing a
  // marker, which changes its line to -1 and invalidates that index.
  for(const decoration of item.decorations)decoration?.dispose();
  item.marker.dispose();
}
function clearColors(p){
  cancelAnimationFrame(p.colorFrame);
  p.colorFrame=0;
  for(const item of p.colors)removeColors(item);
  p.colors=[];
}
function scheduleColors(p){
  if(p.disposed||p.colorFrame||p!==activeShell||$('consolePage').hidden)return;
  p.colorFrame=requestAnimationFrame(()=>{
    p.colorFrame=0;
    if(!p.disposed&&p===activeShell)colorVisibleRows(p);
  });
}
function colorVisibleRows(p){
  const term=p.term,buf=term.buffer.active;
  if($('termTheme').value==='ansi'||buf.type!=='normal'){
    clearColors(p);
    return;
  }
  const old=new Map();
  for(const item of p.colors){
    if(item.marker.isDisposed)continue;
    if(old.has(item.marker.line))removeColors(item);
    else old.set(item.marker.line,item);
  }
  p.colors=[];
  const theme=palette();
  for(let row=buf.viewportY;row<buf.viewportY+term.rows;row++){
    const line=buf.getLine(row);
    if(!line||line.isWrapped)continue;
    const text=line.translateToString(true);
    if(!text)continue;
    const spans=[];
    // Recognize common prompts and status words, leaving terminal applications
    // and existing ANSI styles in control of their own output.
    const prompt=text.match(/^(?:\([^)]{1,40}\) )?(?:[\w.-]+@[\w.-]+(?::[^$#]*)?|\[[^\]]+\]|[\w.-]+:[^#$]*)?[$#] /);
    if(prompt){
      spans.push([0,prompt[0].length,'green']);
      const cmd=text.slice(prompt[0].length).match(/^\S+/);
      if(cmd)spans.push([prompt[0].length,cmd[0].length,'cyan']);
    }else{
      for(const match of text.matchAll(/\b(error|errors|fatal|failed|failure|denied|inactive|stopped|warn|warning|pending|ok|success|successful|active|running|enabled|done|info|debug)\b/gi)){
        const word=match[0].toLowerCase();
        const color=/^(warn|warning|pending)$/.test(word)?'yellow':
          /^(ok|success|successful|active|running|enabled|done)$/.test(word)?'green':
          /^(info|debug)$/.test(word)?'blue':'red';
        spans.push([match.index,match[0].length,color]);
        if(spans.length===4)break;
      }
    }
    if(!spans.length)continue;
    // String indices differ from columns for Thai combining marks and CJK.
    const cells=[];
    let offset=0,x=0;
    for(const [start,len,color] of spans){
      let from=-1,plain=true;
      while(x<term.cols&&offset<start+len){
        const cell=line.getCell(x);
        if(!cell)break;
        if(cell.getWidth()===0){x++;continue;}
        if(offset>=start){
          if(from<0)from=x;
          if(!cell.isFgDefault()||!cell.isBgDefault()||cell.isInverse()||cell.isInvisible())plain=false;
        }
        offset+=(cell.getChars()||' ').length;
        x+=cell.getWidth();
      }
      if(plain&&from>=0)cells.push([from,x-from,theme[color]]);
    }
    if(!cells.length)continue;
    const key=JSON.stringify(cells),previous=old.get(row);
    if(previous?.key===key){
      old.delete(row);p.colors.push(previous);continue;
    }
    const marker=term.registerMarker(row-buf.baseY-buf.cursorY);
    if(!marker)continue;
    const decorations=cells.map(([x,width,foregroundColor])=>term.registerDecoration({marker,x,width,foregroundColor}));
    p.colors.push({marker,key,decorations});
  }
  for(const item of old.values())removeColors(item);
}
