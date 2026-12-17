// Independent stdio MCP + actual browser pointer input; disposable Git data only.
import { spawn, spawnSync } from 'node:child_process';
import { mkdtemp, mkdir, readFile, writeFile } from 'node:fs/promises';
import { tmpdir, release } from 'node:os';
import { resolve, join } from 'node:path';
import { createHash } from 'node:crypto';
import assert from 'node:assert/strict';
import { chromium } from 'playwright';

const flags=Object.fromEntries(process.argv.slice(2).reduce((a,v,i,all)=>{if(i%2===0)a.push([v.replace(/^--/,''),all[i+1]]);return a},[]));
if(!flags.cli||!flags.evidence||!flags.source)throw Error('--cli BIN --source SOURCE_ROOT --evidence DIR [--expect-broken yes]');
const cli=resolve(flags.cli),source=resolve(flags.source),out=resolve(flags.evidence),sha=b=>createHash('sha256').update(b).digest('hex');
await mkdir(out,{recursive:true});
const root=await mkdtemp(join(tmpdir(),'git-intent-local-navigation-'));
const env={...process.env,GIT_CONFIG_GLOBAL:process.platform==='win32'?'NUL':'/dev/null',GIT_CONFIG_SYSTEM:process.platform==='win32'?'NUL':'/dev/null'};
const serviceEnv={...env};
if(flags['git-delay-ms']){
 assert.notEqual(process.platform,'win32','slow Git fixture wrapper requires POSIX shell');
 const delay=Number(flags['git-delay-ms']);assert.ok(delay>0&&delay<=1000);
 const wrapper=await mkdtemp(join(tmpdir(),'git-intent-slow-git-'));
 await writeFile(join(wrapper,'git'),`#!/bin/sh\nsleep ${delay/1000}\nexec /usr/bin/git "$@"\n`,{mode:0o755});
 serviceEnv.PATH=wrapper+':'+env.PATH;
}
const report={cycles_per_stress_case:Number(flags.cycles||30),time:new Date().toISOString(),platform:process.platform+'/'+process.arch,os_release:release(),binary:cli,binary_sha256:sha(await readFile(cli)),build_info:spawnSync(flags.go||'go',['version','-m',cli],{encoding:'utf8'}).stdout,fixture:root,commands:[],cases:[]};
const save=()=>writeFile(join(out,'navigation.json'),JSON.stringify(report,null,2)+'\n');
function git(...args){const r=spawnSync('git',args,{cwd:root,env,encoding:'utf8'});report.commands.push({args,exit_code:r.status});assert.equal(r.status,0,r.stderr);return r.stdout}
git('init','--initial-branch=main');git('config','user.name','Navigation Fixture');git('config','user.email','fixture@example.invalid');
const big=Array.from({length:18000},(_,i)=>`const value_${i+1} = ${i+1};`);
const names=['a-large.ts','b-other.ts','c-third.ts'];
for(const path of names)await writeFile(join(root,path),big.join('\n')+'\n');
git('add','--','.');git('commit','-m','local navigation base');report.fixture_head=git('rev-parse','HEAD').trim();
for(const [file,path] of names.entries()){const next=[...big];for(const i of [11,9000,17988])next[i]+=` // ${path} change ${file}`;await writeFile(join(root,path),next.join('\n')+'\n')}
const indexBefore=sha(await readFile(join(root,'.git/index'))),before=sha(git('diff','--binary','HEAD','--')+git('show-ref'));
const child=spawn(cli,['mcp','--no-open'],{env:serviceEnv,stdio:['pipe','pipe','pipe']});report.service_pid=child.pid;report.git_delay_ms=Number(flags['git-delay-ms']||0);
let buffer='',id=0;const pending=new Map();child.stderr.on('data',b=>{report.stderr=(report.stderr||'')+b});
child.stdout.on('data',b=>{buffer+=b;for(;;){const i=buffer.indexOf('\n');if(i<0)break;const v=JSON.parse(buffer.slice(0,i));buffer=buffer.slice(i+1);const p=pending.get(v.id);if(p){pending.delete(v.id);clearTimeout(p.timer);v.error?p.reject(Error(JSON.stringify(v.error))):p.resolve(v.result)}}});
function rpc(method,params){return new Promise((resolve,reject)=>{const key=++id,timer=setTimeout(()=>reject(Error('MCP timeout')),45000);pending.set(key,{resolve,reject,timer});child.stdin.write(JSON.stringify({jsonrpc:'2.0',id:key,method,params})+'\n')})}
async function tool(name,args){const r=await rpc('tools/call',{name,arguments:args});assert.ok(!r.isError,JSON.stringify(r.content));return r.structuredContent}
await rpc('initialize',{protocolVersion:'2025-06-18',capabilities:{},clientInfo:{name:'local-navigation-pointer',version:'1'}});child.stdin.write(JSON.stringify({jsonrpc:'2.0',method:'notifications/initialized'})+'\n');
report.service_process=spawnSync('ps',['-o','pid=,ppid=,comm=','-p',String(child.pid)],{encoding:'utf8'}).stdout.trim();
const expectedHTML=(await readFile(join(source,'cmd/git-intent/history.html'),'utf8')).replace('/* GRAPH_LAYOUT */',await readFile(join(source,'cmd/git-intent/history_graph.js'),'utf8')).replace('/* PANEL_LIFECYCLE */',await readFile(join(source,'cmd/git-intent/panel_lifecycle.js'),'utf8').catch(()=>''));
report.expected_page_sha256=sha(expectedHTML);
const browser=await chromium.launch({headless:flags.headed!=='yes'});report.chromium=browser.version();
async function open(){
 const s=await tool('git_open_changes',{worktree:root,wait_seconds:0}),page=await browser.newPage({viewport:{width:1440,height:1000}}),events=[];
 page.on('pageerror',e=>events.push({kind:'pageerror',message:e.message}));page.on('requestfailed',r=>events.push({kind:'failed',route:r.url().split('/').at(-1),failure:r.failure()}));
 page.on('response',r=>{if(r.url().endsWith('/browse'))events.push({kind:'response',status:r.status(),path:r.request().postDataJSON()?.path})});
 await page.addInitScript(()=>{window.probe={beats:0,events:[]};setInterval(()=>probe.beats++,50);for(const type of ['pointerdown','mousedown','mouseup','click'])document.addEventListener(type,e=>{const row=e.target.closest('.local-change-row');if(row){probe.events.push({type,trusted:e.isTrusted,identity:row.dataset.identity,time:performance.now()});if(probe.events.length>100)probe.events.shift()}},true)});
 const response=await page.goto(s.url,{waitUntil:'domcontentloaded'});const served=sha(await response.body());assert.equal(served,report.expected_page_sha256,'served page does not match claimed source');report.observed_page_sha256=served;
 await page.locator('.local-change-row').first().waitFor();
 return {s,page,events};
}
async function press(page,row){const box=await row.boundingBox();assert.ok(box);await page.mouse.move(box.x+box.width/2,box.y+box.height/2);await page.mouse.down();await page.mouse.up()}
async function pointer(page,path){await press(page,page.locator('.local-change-row').filter({hasText:path}))}
async function ready(page,path,timeout=8000){await page.waitForFunction(path=>document.querySelector('#activity').hidden&&document.querySelector('#context').textContent.endsWith(path)&&!document.querySelector('#return').disabled,path,{timeout})}
async function snapshot(c){return {mcp:await tool('git_ui_result',{session_id:c.s.session_id}),browser:await c.page.evaluate(()=>({probe,loading:!document.querySelector('#activity').hidden,error:document.querySelector('#error').textContent,finished:!document.querySelector('#finished').hidden,title:document.querySelector('#detail-title').textContent,request_id:requestID,signal_aborted:typeof browseController==='undefined'?null:browseController?.signal.aborted,render_id:typeof renderID==='undefined'?null:renderID})),events:c.events}}
async function run(name,fn){if(flags.only&&flags.only!==name)return;const c=await open(),item={name};report.cases.push(item);try{await fn(c,item);assert.equal(c.events.filter(e=>e.kind==='pageerror').length,0,'uncaught page exception');assert.ok(await c.page.evaluate(()=>probe.events.every(e=>e.trusted)),'untrusted synthetic DOM click');item.pass=true}catch(e){item.pass=false;item.error=e.message}finally{const v=await snapshot(c);item.state={...v,mcp:{status:v.mcp.status,message:v.mcp.message}};await c.page.screenshot({path:join(out,name+'.png')});await c.page.close();await save()}return item}
try{
 await run('switch-after-ready',async c=>{await ready(c.page,names[0]);for(let i=0;i<Number(flags.cycles||30);i++){await pointer(c.page,names[(i+1)%3]);await ready(c.page,names[(i+1)%3])}});
 await run('switch-during-initial-load',async c=>{await pointer(c.page,names[1]);await ready(c.page,names[1])});
 await run('rapid-switch',async c=>{await ready(c.page,names[0]);for(let i=0;i<Number(flags.cycles||30);i++){await pointer(c.page,names[(i+1)%3])}await pointer(c.page,names[2]);await ready(c.page,names[2]);assert.equal((await tool('git_ui_result',{session_id:c.s.session_id})).status,'awaiting_user')});
 await run('slow-response-switch',async c=>{await ready(c.page,names[0]);let count=0;await c.page.route('**/browse',async route=>{const request=route.request().postDataJSON();try{if(request.path===names[1]){count++;const response=await route.fetch();await new Promise(r=>setTimeout(r,700));await route.fulfill({response})}else await route.continue()}catch{}});await pointer(c.page,names[1]);await pointer(c.page,names[2]);await ready(c.page,names[2]);await new Promise(r=>setTimeout(r,800));await ready(c.page,names[2]);assert.ok(count>0)});
 await run('loading-owned-by-latest',async c=>{
  await ready(c.page,names[0]);let release,started;
  const hold=new Promise(r=>release=r),arrived=new Promise(r=>started=r);
  await c.page.route('**/browse',async route=>{if(route.request().postDataJSON().path===names[2]){started();await hold}try{await route.continue()}catch{}});
  try{await pointer(c.page,names[1]);await pointer(c.page,names[2]);await arrived;await new Promise(r=>setTimeout(r,100));assert.equal(await c.page.locator('#activity').isVisible(),true,'old request cleared new loading state');assert.equal(await c.page.locator('#return').isDisabled(),true)}finally{release()}
  await ready(c.page,names[2]);
 });
 await run('cancel-render-on-navigation',async c=>{
  await ready(c.page,names[0]);let release,started;
  const hold=new Promise(r=>release=r),arrived=new Promise(r=>started=r);
  await c.page.route('**/browse',async route=>{if(route.request().postDataJSON().path===names[1]){started();await hold}try{await route.continue()}catch{}});
  await press(c.page,c.page.locator('#diff-expand'));await c.page.waitForFunction(()=>document.querySelectorAll('.code-pane .diff-line').length>1000);
  try{await pointer(c.page,names[1]);await arrived;const count=await c.page.locator('.code-pane .diff-line').count();await new Promise(r=>setTimeout(r,120));assert.equal(await c.page.locator('.code-pane .diff-line').count(),count,'obsolete fold rendering continued while new request pending')}finally{release()}
  await ready(c.page,names[1]);
 });
 await run('activity-renews',async c=>{await ready(c.page,names[0]);const before=Date.parse((await tool('git_ui_result',{session_id:c.s.session_id})).expires_at);await pointer(c.page,names[1]);await ready(c.page,names[1]);await new Promise(r=>setTimeout(r,10500));const next=await tool('git_ui_result',{session_id:c.s.session_id});assert.equal(next.status,'awaiting_user');assert.ok(Date.parse(next.expires_at)>before+5000)});
 report.read_only=indexBefore===sha(await readFile(join(root,'.git/index')))&&before===sha(git('diff','--binary','HEAD','--')+git('show-ref'));assert.ok(report.read_only);
 const broken=report.cases.some(c=>!c.pass);console.log(JSON.stringify({binary:report.binary_sha256,page:report.expected_page_sha256,cases:report.cases.map(c=>({name:c.name,pass:c.pass,status:c.state?.mcp.status,error:c.error}))}));
 if(flags['expect-broken']==='yes')assert.ok(broken,'regression did not reproduce');else assert.ok(!broken,'navigation regression');
}finally{await save();await browser.close();child.stdin.end()}
