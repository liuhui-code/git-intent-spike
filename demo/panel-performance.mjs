// Real MCP/HTTP/Chromium diagnostics. Uses disposable repositories only.
import { spawn, spawnSync } from 'node:child_process';
import { mkdtemp, mkdir, writeFile, readFile } from 'node:fs/promises';
import { tmpdir, release, cpus } from 'node:os';
import { resolve, join } from 'node:path';
import { createHash } from 'node:crypto';
import { performance } from 'node:perf_hooks';
import assert from 'node:assert/strict';
import { chromium } from 'playwright';

const args=Object.fromEntries(process.argv.slice(2).reduce((a,v,i,all)=>{if(i%2===0)a.push([v.replace(/^--/,''),all[i+1]]);return a},[]));
if(!args.cli||!args.evidence)throw Error('node demo/panel-performance.mjs --cli BIN --evidence DIR [--seconds 960] [--lines 18000] [--samples 3]');
const local=args.view==='changes';
const cli=resolve(args.cli),out=resolve(args.evidence),seconds=Number(args.seconds||0),lines=Number(args.lines||18000);
await mkdir(out,{recursive:true});
const root=await mkdtemp(join(tmpdir(),'git-intent-performance-'));
const env={...process.env,GIT_CONFIG_GLOBAL:process.platform==='win32'?'NUL':'/dev/null',GIT_CONFIG_SYSTEM:process.platform==='win32'?'NUL':'/dev/null'};
const report={time:new Date().toISOString(),base:spawnSync('git',['rev-parse','HEAD'],{encoding:'utf8'}).stdout.trim(),binary_sha256:createHash('sha256').update(await readFile(cli)).digest('hex'),environment:{os:process.platform,release:release(),arch:process.arch,cpu:cpus()[0].model,node:process.version,playwright:'1.61.0',git:spawnSync('git',['--version'],{encoding:'utf8'}).stdout.trim()},fixture:{root,lines,view:local?'changes':'history'},commands:[],runs:[],soak:[],errors:[]};
function git(...argv){const r=spawnSync('git',argv,{cwd:root,env,encoding:'utf8'});report.commands.push({argv,exit_code:r.status});assert.equal(r.status,0,r.stderr);return r.stdout.trim()}
git('init','--initial-branch=main');git('config','user.name','Performance Fixture');git('config','user.email','fixture@example.invalid');
const text=Array.from({length:lines},(_,i)=>`const value_${i+1} = ${i+1};`),next=[...text];
for(const i of [11,Math.floor(lines/2),lines-12])next[i]+=' // changed';
await writeFile(join(root,'large.ts'),text.join('\n')+'\n');await writeFile(join(root,'small.ts'),'const small = 1;\n');git('add','--','.');git('commit','-m','base');
await writeFile(join(root,'large.ts'),next.join('\n')+'\n');await writeFile(join(root,'small.ts'),'const small = 2;\n');git('commit','-am','three sparse changes');
report.fixture.head=git('rev-parse','HEAD');
if(local){await writeFile(join(root,'large.ts'),text.join('\n')+'\n');await writeFile(join(root,'small.ts'),'const small = 3;\n')}
const indexBefore=createHash('sha256').update(await readFile(join(root,'.git','index'))).digest('hex');
const fingerprint=()=>createHash('sha256').update(git('ls-files','--stage','-z')+git('show-ref')+git('diff','--binary','HEAD','--')).digest('hex');
const before=fingerprint();
const child=spawn(cli,['mcp','--no-open'],{env,stdio:['pipe','pipe','pipe']});
let buffer='',id=0;const pending=new Map();child.stderr.on('data',b=>report.errors.push(String(b)));
child.stdout.on('data',b=>{buffer+=b;for(;;){const i=buffer.indexOf('\n');if(i<0)break;const v=JSON.parse(buffer.slice(0,i));buffer=buffer.slice(i+1);const p=pending.get(v.id);if(p){pending.delete(v.id);clearTimeout(p.timer);v.error?p.reject(Error(JSON.stringify(v.error))):p.resolve(v.result)}}});
function rpc(method,params){return new Promise((resolve,reject)=>{const key=++id,timer=setTimeout(()=>{pending.delete(key);reject(Error('MCP timeout'))},45000);pending.set(key,{resolve,reject,timer});child.stdin.write(JSON.stringify({jsonrpc:'2.0',id:key,method,params})+'\n')})}
async function tool(name,extra={}){const r=await rpc('tools/call',{name,arguments:extra});assert.ok(!r.isError,JSON.stringify(r.content));return r.structuredContent}
await rpc('initialize',{protocolVersion:'2025-06-18',capabilities:{},clientInfo:{name:'panel-performance',version:'1'}});child.stdin.write(JSON.stringify({jsonrpc:'2.0',method:'notifications/initialized'})+'\n');
const browser=await chromium.launch({headless:true});report.environment.chromium=browser.version();
const page=await browser.newPage({viewport:{width:1440,height:1000}}),cdp=await page.context().newCDPSession(page);
await cdp.send('Performance.enable');
page.on('pageerror',e=>report.errors.push(e.message));
page.on('requestfailed',r=>report.errors.push({route:r.url().split('/').at(-1),failure:r.failure()}));
await page.addInitScript(()=>{window.diagnostics={longTasks:[],functions:[],beats:0,maxBeatGap:0};let last=performance.now();setInterval(()=>{const now=performance.now();diagnostics.maxBeatGap=Math.max(diagnostics.maxBeatGap,now-last);last=now;diagnostics.beats++},100);new PerformanceObserver(list=>{for(const e of list.getEntries()){diagnostics.longTasks.push({start:e.startTime,duration:e.duration});if(diagnostics.longTasks.length>100)diagnostics.longTasks.shift()}}).observe({type:'longtask',buffered:true});document.addEventListener('DOMContentLoaded',()=>{for(const name of ['patchPairs','renderDiff','contextVisibility','alignThreads','renderAllThreads']){const original=window[name];if(original)window[name]=function(...a){const t=performance.now();try{return original.apply(this,a)}finally{diagnostics.functions.push({name,ms:performance.now()-t});if(diagnostics.functions.length>100)diagnostics.functions.shift()}}}})});
const requests=[];page.on('requestfinished',r=>requests.push({route:r.url().split('/').at(-1),timing:r.timing()}));
async function retained(){await cdp.send('HeapProfiler.collectGarbage');return metrics()}
const flush=()=>writeFile(join(out,'measurements.json'),JSON.stringify(report,null,2)+'\n');
async function ready(){await page.waitForFunction(()=>!document.querySelector('#app').hidden&&document.querySelector('#activity').hidden&&!document.querySelector('#return').disabled,{},{timeout:120000});await page.locator('#diff-next').click({timeout:120000});await page.waitForFunction(()=>document.querySelector('#diff-position').textContent.startsWith('2 /'));assert.equal(await page.locator('#diff-position').innerText(),'2 / 3 处差异');}
async function metrics(){const values=await cdp.send('Performance.getMetrics');return Object.fromEntries(values.metrics.filter(m=>['JSHeapUsedSize','JSHeapTotalSize','Nodes','Documents','JSEventListeners','LayoutDuration','ScriptDuration','TaskDuration'].includes(m.name)).map(m=>[m.name,m.value]))}
let session;
try{
 for(let i=0;i<Number(args.samples||3);i++){
  const start=performance.now();session=await tool(local?'git_open_changes':'git_open_history',{worktree:root,wait_seconds:0});const opened=performance.now();requests.length=0;
  await page.goto(session.url,{waitUntil:'domcontentloaded',timeout:120000});await ready();
  const row={sample:i,mcp_open_ms:opened-start,navigation_to_interactive_ms:performance.now()-opened,requests:[...requests],diagnostics:await page.evaluate(()=>diagnostics),metrics:await metrics(),retained_after_gc:await retained()};report.runs.push(row);console.log(JSON.stringify({sample:i,open_ms:row.mcp_open_ms,interactive_ms:row.navigation_to_interactive_ms}));await flush();
 }
 if(args.regressions==='yes'){
  report.regressions=[];
  assert.ok(await page.locator('.code-pane .diff-line').count()<100,'folds must not create hidden rows');
  await page.locator('#diff-expand').click();await page.waitForFunction(()=>document.querySelectorAll('.code-pane .diff-line').length>1000);
  await page.locator('#files button').filter({hasText:'small.ts'}).click();await page.waitForFunction(()=>document.querySelector('#activity').hidden&&document.querySelector('#context').textContent.endsWith('small.ts'));
  await new Promise(r=>setTimeout(r,100));assert.ok(await page.locator('.code-pane .diff-line').count()<10,'old expansion continued after navigation');
  await page.locator('#files button').filter({hasText:'large.ts'}).click();await ready();
  report.regressions.push('large expansion yields to file navigation and cancels obsolete rows');
  await page.locator('#new-pane .comment-trigger').first().click();await page.getByLabel('行评论',{exact:true}).fill('keep this unsent draft');
  const disconnected=async()=>{await page.waitForFunction(()=>!document.querySelector('#error').hidden&&document.querySelector('#error').textContent.includes('连接'));assert.equal(await page.getByLabel('行评论',{exact:true}).inputValue(),'keep this unsent draft');assert.ok(await page.locator('#return').isDisabled())};
  await page.context().setOffline(true);await page.evaluate(()=>{panelLifecycle.start({...session,expires_at:new Date(Date.now()+100).toISOString()})});await disconnected();
  const beat=await page.evaluate(()=>diagnostics.beats);await new Promise(r=>setTimeout(r,300));assert.ok(await page.evaluate(()=>diagnostics.beats)>beat);
  await page.context().setOffline(false);await page.evaluate(()=>window.dispatchEvent(new Event('focus')));await page.waitForFunction(()=>document.querySelector('#error').hidden);assert.equal(await page.getByLabel('行评论',{exact:true}).inputValue(),'keep this unsent draft');
  report.regressions.push('connection loss is reported without freezing main thread or losing draft; reconnect restores actions');
  await page.route('**/status',async route=>{await new Promise(r=>setTimeout(r,6500));try{await route.continue()}catch{}});
  await page.evaluate(()=>panelLifecycle.start({...session,expires_at:new Date(Date.now()+100).toISOString()}));await disconnected();await page.unroute('**/status');await page.evaluate(()=>window.dispatchEvent(new Event('focus')));await page.waitForFunction(()=>document.querySelector('#error').hidden);
  report.regressions.push('stalled status response times out after five seconds and recovers');
  await page.route('**/status',route=>route.fulfill({json:{...session,status:'expired',message:'面板空闲超时，请让原 AI 重新打开。'}}));
  await page.evaluate(()=>panelLifecycle.start({...session,expires_at:new Date(Date.now()+100).toISOString()}));await page.waitForFunction(()=>document.querySelector('#error').textContent.includes('空闲超时'));assert.equal(await page.getByLabel('行评论',{exact:true}).inputValue(),'keep this unsent draft');assert.ok(await page.locator('#return').isDisabled());
  assert.equal((await tool('git_ui_result',{session_id:session.session_id})).status,'awaiting_user','fault simulation submitted draft');
  await page.unroute('**/status');await page.evaluate(()=>panelLifecycle.start(session));await page.evaluate(()=>window.dispatchEvent(new Event('focus')));await page.waitForFunction(()=>document.querySelector('#error').hidden);
  await page.getByRole('button',{name:'取消',exact:true}).click();
  report.regressions.push('expired status disables server actions and preserves unsent text without submitting it');
  await flush();
 }
 if(seconds){
  const start=performance.now();let cycle=0;
  while(performance.now()-start<seconds*1000){
   const t=performance.now();const item={elapsed_s:(t-start)/1000,cycle:cycle++};
   // External HTTP/MCP probes keep working even if the renderer stalls.
   const u=new URL(session.url);const httpStart=performance.now();
   try{const r=await fetch(u.origin+u.pathname+'api',{headers:{Authorization:'Bearer '+u.hash.slice(1)},signal:AbortSignal.timeout(5000)});item.http={status:r.status,ms:performance.now()-httpStart};await r.text()}catch(e){item.http={error:e.message,ms:performance.now()-httpStart}}
   item.mcp_status=(await tool('git_ui_result',{session_id:session.session_id})).status;
   try{
    await page.locator('#diff-next').click({timeout:5000});await page.locator('#diff-previous').click({timeout:5000});
    // Include real file navigation and rerendering in the long run.
    await page.locator('#files button').filter({hasText:'small.ts'}).click({timeout:5000});await page.waitForFunction(()=>document.querySelector('#context').textContent.endsWith('small.ts'),{},{timeout:10000});
    await page.locator('#files button').filter({hasText:'large.ts'}).click({timeout:5000});await page.waitForFunction(()=>document.querySelector('#activity').hidden&&document.querySelector('#context').textContent.endsWith('large.ts'),{},{timeout:120000});
    item.browser={ms:performance.now()-t,diagnostics:await page.evaluate(()=>({beats:diagnostics.beats,maxBeatGap:diagnostics.maxBeatGap,longTasks:diagnostics.longTasks.slice(-5)})),metrics:await metrics()};
   }catch(e){item.browser={error:e.message};item.main_thread_probe=await Promise.race([page.evaluate(()=>({now:performance.now(),beats:diagnostics.beats})),new Promise(r=>setTimeout(()=>r('timed out after 2s'),2000))])}
   const ps=spawnSync('ps',['-o','pid=,rss=,%cpu=','-p',String(child.pid)],{encoding:'utf8'});item.backend_process=ps.stdout.trim();
   if(cycle%12===1)item.retained_after_gc=await retained();
   report.soak.push(item);console.log(JSON.stringify({elapsed_s:item.elapsed_s,http:item.http,mcp:item.mcp_status,browser_ms:item.browser.ms,error:item.browser.error}));await flush();
   if(item.mcp_status!=='awaiting_user')break;
   await new Promise(r=>setTimeout(r,5000));
  }
 }
 if(args.regressions==='yes'&&seconds>=900){
  assert.ok(report.soak.at(-1).elapsed_s>900,'must exercise activity beyond original expiry');
  assert.ok(report.soak.every(r=>r.http.status===200&&r.mcp_status==='awaiting_user'&&!r.browser.error),'long run lost responsiveness');
  const retained=report.soak.filter(r=>r.retained_after_gc).map(r=>r.retained_after_gc),first=retained[0],last=retained.at(-1);
  assert.ok(retained.every(r=>r.Nodes<=first.Nodes+20&&r.JSEventListeners<=first.JSEventListeners+20),'DOM/listener retention grew');
  assert.ok(last.JSHeapUsedSize<first.JSHeapUsedSize*1.5+1048576,'retained heap grew beyond warmup allowance');
  report.regressions.push('activity beyond 15 minutes preserves HTTP/MCP/browser responsiveness and bounded retained DOM/listeners/heap');
 }
 report.read_only=fingerprint()===before&&createHash('sha256').update(await readFile(join(root,'.git','index'))).digest('hex')===indexBefore;assert.ok(report.read_only);
}finally{await flush();await browser.close();child.stdin.end();}
