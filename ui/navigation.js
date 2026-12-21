'use strict';
// One session per host. Store view state only, never commands or shell input.
const previousViews=[],nextViews=[];
let activePage='';
const scrollAreas={
  dashboard:'#dashboard .scroll',accounts:'#accounts .scroll',
  hostingPage:'#inventoryScroll',filePage:'.fileTable',logPage:'#logOutput',consolePage:'#shellTabs'
};
function accountKey(a){
  return a?JSON.stringify([a.UID,a.Name,a.Customer]):'';
}
function captureView(){
  if(!activePage)return null;
  const pane=scrollAreas[activePage]&&document.querySelector(scrollAreas[activePage]);
  const view={page:activePage,top:document.querySelector('main').scrollTop,
    y:pane?.scrollTop||0,x:pane?.scrollLeft||0};
  switch(activePage){
    case 'dashboard':
      return {...view,label:showProcesses?'โปรเซส':'บริการ',showProcesses,filter,query:$('query').value};
    case 'accounts':
      return {...view,label:'บัญชี · '+categories[accountFilter],accountFilter,query:$('findUser').value,key:accountKey(selection)};
    case 'hostingPage':
      return {...view,label:hostingGroups[category][0],category,query:$('findOperation').value};
    case 'filePage':
      return folderPath?{...view,label:folderPath,dir:folderPath}:null;
    case 'consolePage':
      return activeShell?.id?{...view,label:activeShell.label,shell:activeShell.key,wide:document.body.classList.contains('wideTerminal')}:null;
    case 'toolPage':
      return {...view,label:'เครื่องมือ'};
    case 'logPage':
      return {...view,label:'Log'};
    case 'healthPage':
      return {...view,label:'ตรวจสุขภาพ'};
    case 'sizePage':
      return {...view,label:'ขนาดโฟลเดอร์ '+sizeRoot,sizes:sizeRoot};
    case 'tunnelPage':
      return {...view,label:'ส่งต่อพอร์ต'};
    case 'dbPage':
      return {...view,label:['ฐานข้อมูล',dbName,dbTableName].filter(Boolean).join(' · '),db:dbName,table:dbTableName,mode:dbMode,offset:dbOffset,order:dbOrder,desc:dbDesc};
  }
}
function updateArrows(){
  for(const [id,list,label,shortcut] of [['navBack',previousViews,'ย้อนกลับ','Alt+←'],['navForward',nextViews,'ไปข้างหน้า','Alt+→']]){
    const b=$(id);
    b.disabled=busy||!list.length;
    b.title=[label,list.at(-1)?.label,shortcut].filter(Boolean).join(' · ');
  }
}
function resetNavigation(){
  previousViews.length=nextViews.length=0;
  activePage='';
  updateArrows();
}
function saveView(view=captureView()){
  if(!view)return;
  previousViews.push(view);
  if(previousViews.length>60)previousViews.shift();
  nextViews.length=0;
  updateArrows();
}
function forgetShell(id){
  for(const list of [previousViews,nextViews]){
    for(let i=list.length-1;i>=0;i--)if(list[i].shell===id)list.splice(i,1);
  }
  updateArrows();
}
function restoreView(view,folder){
  page(view.page,false);
  switch(view.page){
    case 'dashboard':
      filter=view.filter;
      tab(view.showProcesses,view.query);
      break;
    case 'accounts':
      accountFilter=view.accountFilter;
      $('findUser').value=view.query;
      selection=directory?.Accounts.find(a=>accountKey(a)===view.key);
      renderAccounts();
      break;
    case 'hostingPage':
      chooseCategory(view.category,view.query);
      break;
    case 'filePage':
      if(folder)renderFolder(folder);
      $('location').value=folderPath;
      break;
    case 'sizePage':
      if(view.sizes!==sizeRoot){sizeOpen.clear();sizeRoot=view.sizes;}
      renderSizes();
      if(!sizeCache.has(sizeRoot)&&sizeLoading!==sizeRoot)loadSize(sizeRoot);
      break;
    case 'dbPage':
      restoreDatabase(view);
      break;
    case 'consolePage':
      document.body.classList.toggle('wideTerminal',view.wide);
      syncTerminalLayout();
      selectShell([...shells].find(s=>s.key===view.shell));
      break;
  }
  const pane=scrollAreas[view.page]&&document.querySelector(scrollAreas[view.page]);
  if(pane)pane.scrollTo(view.x,view.y);
  document.querySelector('main').scrollTop=view.top;
}
function navigate(forward=false,closing=false){
  const from=forward?nextViews:previousViews,to=forward?previousViews:nextViews;
  const view=from.at(-1);
  if(!view||busy||document.querySelector('dialog[open]'))return;
  function commit(folder){
    const leaving=closing?null:captureView();
    if(leaving)to.push(leaving);
    from.pop();
    restoreView(view,folder);
    updateArrows();
  }
  if(view.dir&&view.dir!==folderPath){
    // Only an SFTP directory change requires another read. If it fails,
    // preserve the current screen and navigation position.
    return run(async()=>commit(await api.Files(view.dir,asRoot())));
  }
  commit();
}
function wireNavigation(){
  $('navBack').onclick=()=>navigate();
  $('navForward').onclick=()=>navigate(true);
  document.addEventListener('keydown',event=>{
    if(!event.altKey||event.ctrlKey||event.shiftKey||event.metaKey||!['ArrowLeft','ArrowRight'].includes(event.key))return;
    const forward=event.key==='ArrowRight';
    if(document.querySelector('dialog[open]')){
      const button=$('taskDialog').open?$('taskBack'):$('actionDialog').open?$('actionBack'):$('editorDialog').open?$('editBack'):
        $('watchDialog').open?$('watchBack'):$('fleetDialog').open?$('fleetBack'):null;
      if(!forward&&button&&!button.hidden){event.preventDefault();button.click();}
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    navigate(forward);
  },true);
}
