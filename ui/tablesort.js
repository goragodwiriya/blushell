'use strict';
// Click a column heading to sort a table by it; click again to reverse.
// Works on every table with a <thead>, without each page doing anything:
// a heading that has its own click (the database grid sorts on the
// server), a checkbox column or an empty heading is left alone, and a
// table with class noSort is skipped. The choice is kept per page and
// heading row, so it holds when the page draws the table again (a new
// folder, a refresh, the live list). Rows that span the whole table (".."
// at the top, "show more" at the bottom, "no items") stay where they are,
// and rows with data-group keep their groups in order (folders first).
// A cell's data-sort, when set, is the value to sort by.
const tableSorts=new Map();
// Text that a date formatter produced, back to its time, so dates sort by
// time and not by their words.
const tableSortTimes=new Map();
function tableSortTime(text,ts){
  if(tableSortTimes.size>20000)tableSortTimes.clear();
  tableSortTimes.set(text,ts);
  return text;
}
function tableSortKey(table){
  const head=table.tHead?.rows[0];
  if(!head)return '';
  return (table.closest('section[id]')?.id||'')+'|'+table.id+'|'+[...head.cells].map(c=>c.textContent.trim()).join('|');
}
const tableSortUnits={b:1,k:1024,kb:1024,kib:1024,m:1048576,mb:1048576,mib:1048576,g:1073741824,gb:1073741824,gib:1073741824,t:1099511627776,tb:1099511627776,tib:1099511627776};
function tableSortValue(cell){
  if(!cell)return null;
  const raw=cell.dataset.sort;
  if(raw!==undefined){const n=Number(raw);return raw===''?null:Number.isFinite(n)?n:raw;}
  const text=cell.textContent.replace(/\s+/g,' ').trim();
  if(!text||text==='—'||text==='-')return null;
  if(tableSortTimes.has(text))return tableSortTimes.get(text);
  const m=/^(-?\d[\d,]*(?:\.\d+)?)\s*(%|[KMGT]?i?B|[kKMGT])?$/.exec(text);
  if(m){
    const n=Number(m[1].replace(/,/g,''));
    const unit=m[2]&&m[2]!=='%'?tableSortUnits[m[2].toLowerCase()]||1:1;
    if(Number.isFinite(n))return n*unit;
  }
  return text;
}
const tableSortText=new Intl.Collator(undefined,{numeric:true,sensitivity:'base'});
function tableSortCompare(a,b){
  if(a===b)return 0;
  if(a==null)return 1;
  if(b==null)return -1;
  if(typeof a==='number'&&typeof b==='number')return a-b;
  if(typeof a==='number')return -1;
  if(typeof b==='number')return 1;
  return tableSortText.compare(a,b);
}
// A row that spans the table: the ".." row, "show more", "no items".
function tableSortFixed(row,columns){
  return row.cells.length<columns&&[...row.cells].some(c=>c.colSpan>1);
}
function tableSortApply(table){
  const state=tableSorts.get(tableSortKey(table));
  const head=table.tHead?.rows[0];
  if(!head)return;
  for(const th of head.cells){
    if(state&&th.cellIndex===state.col)th.dataset.sort=state.desc?'▼':'▲';
    else if(!th.onclick)delete th.dataset.sort;
  }
  if(!state)return;
  const columns=head.cells.length;
  for(const body of table.tBodies){
    const rows=[...body.rows];
    const first=rows.findIndex(r=>!tableSortFixed(r,columns));
    if(first<0)continue;
    let last=rows.length-1;
    while(last>first&&tableSortFixed(rows[last],columns))last--;
    const middle=rows.slice(first,last+1);
    // A fixed row in the middle (rare) keeps the order as it is.
    if(middle.some(r=>tableSortFixed(r,columns)))continue;
    const keyed=middle.map((row,i)=>({row,i,group:row.dataset.group||'',value:tableSortValue(row.cells[state.col])}));
    keyed.sort((x,y)=>(x.group<y.group?-1:x.group>y.group?1:0)||
      (state.desc?tableSortCompare(y.value,x.value):tableSortCompare(x.value,y.value))||x.i-y.i);
    if(keyed.every((k,i)=>k.row===middle[i]))continue;
    const anchor=rows[last+1]||null;
    for(const k of keyed)body.insertBefore(k.row,anchor);
  }
}
let tableSortQueued=false;
function tableSortAll(){
  tableSortQueued=false;
  if(!tableSorts.size)return;
  for(const table of document.querySelectorAll('table'))if(!table.classList.contains('noSort')&&tableSorts.has(tableSortKey(table)))tableSortApply(table);
}
function wireTableSort(){
  document.addEventListener('click',event=>{
    const th=event.target.closest('thead th');
    if(!th||th.onclick||th.classList.contains('pick')||event.target.closest('input,button,select,a,label'))return;
    const table=th.closest('table');
    if(!table||table.classList.contains('noSort')||!th.textContent.trim()||th.parentElement!==table.tHead.rows[0])return;
    const key=tableSortKey(table),was=tableSorts.get(key);
    tableSorts.set(key,{col:th.cellIndex,desc:was?.col===th.cellIndex?!was.desc:false});
    tableSortApply(table);
  });
  // Pages draw their tables again: keep the chosen order.
  new MutationObserver(()=>{
    if(tableSortQueued||!tableSorts.size)return;
    tableSortQueued=true;
    requestAnimationFrame(tableSortAll);
  }).observe(document.body,{childList:true,subtree:true});
}
wireTableSort();
