// Lightweight lease/connection checks. Never fetch source text or validate Git
// state on a timer, and never turn a visible but idle tab into an infinite lease.
const panelLifecycle = (() => {
 let result, interval, deadline, controller, stopped=true, active=false, checking=false;
 const events=['pointerdown','keydown','wheel'];
 function activity(){if(document.visibilityState==='visible')active=true}
 function message(text,unavailable){window.dispatchEvent(new CustomEvent('panel-connection',{detail:{text,unavailable}}))}
 function schedule(){
  clearTimeout(deadline);
  deadline=setTimeout(()=>check(),Math.max(0,Date.parse(result.expires_at)-Date.now()+50));
 }
 async function check(){
  if(stopped||checking)return;
  checking=true;controller=new AbortController();const timeout=setTimeout(()=>controller.abort(),5000);
  const renew=active&&document.visibilityState==='visible';active=false;
  try{
   const response=await fetch(location.pathname+(renew?'activity':'status'),{method:renew?'POST':'GET',headers:{Authorization:'Bearer '+location.hash.slice(1)},signal:controller.signal});
   if(!response.ok)throw Error('HTTP '+response.status);
   result=await response.json();
   if(result.status!=='awaiting_user'){message(result.message||'本次面板已结束，请让原 AI 重新打开。',true);stop();return}
   message('',false);schedule();
  }catch(error){
   if(!stopped){const expired=Date.now()>=Date.parse(result.expires_at);message(expired?'面板已到期或连接中断，请让原 AI 核查并重新打开。':'面板连接中断或服务未响应，正在重试。',true)}
  }finally{clearTimeout(timeout);checking=false;controller=null}
 }
 function stop(){stopped=true;clearInterval(interval);clearTimeout(deadline);controller?.abort();for(const event of events)window.removeEventListener(event,activity);window.removeEventListener('focus',focus)}
 function focus(){activity();check()}
 function start(value){stop();result=value;stopped=false;active=false;for(const event of events)window.addEventListener(event,activity,{passive:true});window.addEventListener('focus',focus);interval=setInterval(check,10000);schedule()}
 window.addEventListener('pagehide',stop);
 return {start,stop};
})();
