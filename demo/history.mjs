// Real stdio MCP + browser fixture. Synthetic clicks are not a human review.
import { spawn, spawnSync } from 'node:child_process';
import { mkdtemp, mkdir, readFile, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { resolve, join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { createHash } from 'node:crypto';
import assert from 'node:assert/strict';

const flags = Object.fromEntries(process.argv.slice(2).reduce((pairs, value, i, all) => { if (i % 2 === 0) pairs.push([value.replace(/^--/, ''), all[i + 1]]); return pairs; }, []));
if (!flags.cli || !flags.evidence) throw Error('usage: node demo/mcp-visual.mjs --cli BIN --evidence DIRECTORY [--playwright-module /path/to/playwright/index.mjs]');
const cli = resolve(flags.cli), evidence = resolve(flags.evidence);
await mkdir(evidence, { recursive: true });
await mkdir(join(evidence, 'screenshots'), { recursive: true });
const { chromium } = await import(flags['playwright-module'] ? pathToFileURL(resolve(flags['playwright-module'])).href : 'playwright');
const fixtureRoot = await mkdtemp(join(tmpdir(), 'git-intent-mcp-'));
const env = { ...process.env, GIT_CONFIG_GLOBAL: process.platform==='win32'?'NUL':'/dev/null', GIT_CONFIG_SYSTEM: process.platform==='win32'?'NUL':'/dev/null', GIT_EDITOR: 'true', GIT_MERGE_AUTOEDIT: 'no' };
const events = [], checks = [], clients = [], pageErrors = [];
function redact(value) { if (Array.isArray(value)) return value.map(redact); if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([key, v]) => [key, key === 'url' && typeof v === 'string' ? v.split('#')[0] + '#<redacted>' : redact(v)])); return value; }
function run(cwd, ...argv) { const r = spawnSync(argv[0], argv.slice(1), { cwd, env, encoding: 'utf8' }); events.push({ time: new Date().toISOString(), cwd, argv, exit_code: r.status, stdout: r.stdout, stderr: r.stderr }); return r; }
function git(cwd, ...args) { const r = run(cwd, 'git', ...args); assert.equal(r.status, 0, r.stderr); return r.stdout.trimEnd(); }
async function makeFixture() {
  const source=join(fixtureRoot,'source 中文'),worktree=join(fixtureRoot,'task 中文 space');
  await mkdir(source,{recursive:true});
  git(source,'init','--initial-branch=main');git(source,'config','user.name','History Fixture');git(source,'config','user.email','fixture@example.invalid');git(source,'config','core.autocrlf','false');
  await writeFile(join(source,'旧 逻辑.go'),'package sample\nfunc check(v int) bool {\n return v > 0\n}\n');
  await writeFile(join(source,'other.txt'),'base\n');git(source,'add','--','旧 逻辑.go','other.txt');git(source,'commit','-m','add validation');
  const first=git(source,'rev-parse','HEAD');git(source,'worktree','add','-b','history-task',worktree,'main');git(worktree,'branch','history-side');
  await writeFile(join(worktree,'旧 逻辑.go'),'package sample\nfunc check(v int) bool {\n return v > 1\n}\n');git(worktree,'add','--','旧 逻辑.go');git(worktree,'commit','-m','tighten validation');
  git(worktree,'checkout','history-side');await writeFile(join(worktree,'other.txt'),'side\n');git(worktree,'add','--','other.txt');git(worktree,'commit','-m','side change');
  git(worktree,'checkout','history-task');git(worktree,'merge','--no-ff','-m','merge side','history-side');const merge=git(worktree,'rev-parse','HEAD');
  git(worktree,'mv','旧 逻辑.go','校验 space.go');git(worktree,'commit','-m','rename validation');
  await writeFile(join(worktree,'校验 space.go'),'package sample\nfunc check(v int) bool {\n return v > 2\n}\n');git(worktree,'add','--','校验 space.go');git(worktree,'commit','-m','adjust threshold');
  const head=git(worktree,'rev-parse','HEAD');await writeFile(join(worktree,'other.txt'),'user dirty edit\n');await writeFile(join(worktree,'未跟踪.txt'),'keep me\n');
  return {source,worktree,head,merge,first};
}
async function connect(repo) {
  const child = spawn(cli, ['mcp', '-C', repo, '--no-open'], { env, stdio: ['pipe', 'pipe', 'pipe'] });
  let buffer = '', next = 0, stderr = ''; const pending = new Map();
  child.stderr.on('data', chunk => { stderr += chunk.toString(); });
  child.stdout.on('data', chunk => { buffer += chunk.toString(); for (;;) { const nl = buffer.indexOf('\n'); if (nl < 0) break; const line = buffer.slice(0, nl); buffer = buffer.slice(nl + 1); if (!line) continue; const message = JSON.parse(line); if (message.id !== undefined && pending.has(message.id)) { const p = pending.get(message.id); pending.delete(message.id); clearTimeout(p.timer); message.error ? p.reject(Error(JSON.stringify(message.error))) : p.resolve(message.result); } } });
  const closed = new Promise(resolve => child.on('close', code => { for (const p of pending.values()) { clearTimeout(p.timer); p.reject(Error('MCP process closed')); } pending.clear(); resolve(code); }));
  function request(method, params) { const id = ++next; return new Promise((resolve, reject) => { const timer = setTimeout(() => { pending.delete(id); reject(Error('MCP request timed out')); }, 45000); pending.set(id, { resolve, reject, timer }); child.stdin.write(JSON.stringify({ jsonrpc: '2.0', id, method, params }) + '\n'); }); }
  const init = await request('initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'visual-browser-fixture', version: '1' } });
  child.stdin.write(JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' }) + '\n');
  events.push({ initialize: init });
  const client = {
    async tool(name, args) { const r = await request('tools/call', { name, arguments: args }); assert.equal(r.isError ?? false, false, JSON.stringify(r.content)); const result = r.structuredContent; assert.ok(result); events.push({ time: new Date().toISOString(), tool: name, arguments: args, result: redact(result) }); return result; },
    async list() { return request('tools/list', {}); },
    async close() { child.stdin.end(); const code = await closed; assert.equal(code, 0, stderr); assert.equal(stderr, ''); },
  };
  clients.push(client); return client;
}
async function noOverflow(page) { assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth), true, 'horizontal overflow'); }
const browser = await chromium.launch({ headless: true });
try {
  const page=await browser.newPage({viewport:{width:1440,height:1000}});page.on('pageerror',error=>pageErrors.push(error.message));
  const fixture=await makeFixture(),client=await connect(fixture.source);
  const fingerprint=()=>JSON.stringify([git(fixture.worktree,'status','--porcelain=v2','-z','--untracked-files=all'),git(fixture.worktree,'diff','--binary','HEAD','--'),git(fixture.worktree,'ls-files','--stage','-z'),git(fixture.worktree,'show-ref')]);
  const before=fingerprint();const tools=await client.list();assert.deepEqual(tools.tools.map(t=>t.name).sort(),['git_open_history','git_resolve_conflicts','git_ui_result'].sort());
  const session=await client.tool('git_open_history',{worktree:fixture.worktree,task_id:'history-same-ai',page_size:2,wait_seconds:0,prompt:'选择下方提交，在上方比较前后内容。'});
  assert.equal(session.status,'awaiting_user');await page.goto(session.url);await page.getByRole('heading',{name:'adjust threshold',exact:true}).waitFor();await noOverflow(page);
  assert.equal(await page.locator('aside,nav,#feedback,#path-input').count(),0);assert.equal(await page.locator('.commit-row').count(),2);assert.equal(await page.locator('#prev').isDisabled(),true);assert.equal(await page.locator('#next').isDisabled(),false);
  assert.match(await page.getByLabel('变更前内容').innerText(),/v > 1/);assert.match(await page.getByLabel('变更后内容').innerText(),/v > 2/);assert.match(await page.getByLabel('提交信息').innerText(),new RegExp(fixture.head));
  const geometry=await page.evaluate(()=>{const get=s=>{const r=document.querySelector(s).getBoundingClientRect();return {x:r.x,y:r.y,bottom:r.bottom,right:r.right}};return {old:get('#old-pane'),next:get('#new-pane'),list:get('.history-section')}});assert.equal(geometry.old.y,geometry.next.y);assert.ok(geometry.old.right<=geometry.next.x);assert.ok(geometry.old.bottom<=geometry.list.y+1);
  await page.locator('#next').click();await page.getByRole('heading',{name:'merge side',exact:true}).waitFor();assert.match(await page.locator('#page-number').innerText(),/2/);
  const second=git(fixture.worktree,'rev-parse',fixture.merge+'^2');await page.getByLabel('比较基线').selectOption(second);await page.waitForFunction(oid=>document.querySelector('#context').textContent.includes(oid.slice(0,12)),fixture.merge);await page.waitForFunction(()=>document.querySelector('#old-pane').textContent.includes('v > 0'));
  assert.match(await page.getByLabel('变更后内容').innerText(),/v > 1/);
  await page.locator('#new-pane .comment-trigger[data-line="3"]').click();await page.getByLabel('行评论',{exact:true}).fill('为什么采用这个校验条件？');await page.getByRole('button',{name:'添加评论',exact:true}).click();
  const rowAlignment=await page.evaluate(()=>Math.abs(document.querySelector('#old-pane .diff-line:last-of-type').getBoundingClientRect().top-document.querySelector('#new-pane .diff-line:last-of-type').getBoundingClientRect().top));assert.ok(rowAlignment<1,'comment displaced paired content rows');
  await page.locator('#prev').click();await page.getByRole('heading',{name:'adjust threshold',exact:true}).waitFor();assert.match(await page.locator('#pending-count').innerText(),/1/);
  await page.screenshot({path:join(evidence,'screenshots','history-desktop.png'),fullPage:true});await page.setViewportSize({width:390,height:900});await noOverflow(page);await page.screenshot({path:join(evidence,'screenshots','history-mobile.png'),fullPage:true});await page.setViewportSize({width:1440,height:1000});
  await page.locator('#return').click();await page.getByRole('heading',{name:'已返回原 AI 会话',exact:true}).waitFor();let result=await client.tool('git_ui_result',{session_id:session.session_id});assert.equal(result.user_action,'comment');assert.equal(result.line_comments[0].commit,fixture.merge);assert.equal(result.line_comments[0].base,second);
  checks.push({name:'top two-pane comparison, lower paged table and full commit metadata; merge parent selection and comments persist across pages',result:'pass'});
  const file=await client.tool('git_open_history',{worktree:fixture.worktree,path:'校验 space.go',page_size:1,wait_seconds:0});await page.goto(file.url);await page.getByRole('heading',{name:'adjust threshold',exact:true}).waitFor();
  await page.locator('#next').click();await page.getByRole('heading',{name:'rename validation',exact:true}).waitFor();assert.equal(await page.getByLabel('变更前内容').innerText(),await page.getByLabel('变更后内容').innerText());
  await page.locator('#next').click();await page.getByRole('heading',{name:'tighten validation',exact:true}).waitFor();assert.match(await page.locator('#new-path').innerText(),/旧 逻辑.go/);await page.locator('#return').click();await page.getByRole('heading',{name:'已返回原 AI 会话',exact:true}).waitFor();result=await client.tool('git_ui_result',{session_id:file.session_id});assert.equal(result.selection.path,'旧 逻辑.go');
  checks.push({name:'file pagination crosses pure rename without false added content and preserves historical path',result:'pass'});
  const range=await client.tool('git_open_history',{worktree:fixture.worktree,path:'校验 space.go',start_line:2,end_line:3,page_size:1,wait_seconds:0,prompt:'只比较所选提交中这段校验逻辑的变化。'});await page.goto(range.url);await page.getByRole('heading',{name:'代码变更历史',exact:true}).waitFor();await page.getByRole('heading',{name:'adjust threshold',exact:true}).waitFor();assert.equal(await page.locator('.commit-row').count(),1);
  assert.match(await page.getByLabel('变更前内容').innerText(),/v > 1/);assert.match(await page.getByLabel('变更后内容').innerText(),/v > 2/);assert.doesNotMatch(await page.getByLabel('提交差异').innerText(),/package sample/);
  await page.locator('#new-pane .comment-trigger[data-line="3"]').click();await page.getByLabel('行评论',{exact:true}).fill('解释这个边界值。');await page.getByRole('button',{name:'添加评论',exact:true}).click();await page.locator('.line-thread').getByRole('button',{name:'修改',exact:true}).click();await page.getByLabel('行评论',{exact:true}).fill('请解释这个边界值。');await page.getByRole('button',{name:'保存修改',exact:true}).click();
  await page.screenshot({path:join(evidence,'screenshots','range-desktop.png'),fullPage:true});await page.setViewportSize({width:390,height:900});await noOverflow(page);await page.screenshot({path:join(evidence,'screenshots','range-mobile.png'),fullPage:true});await page.setViewportSize({width:1440,height:1000});
  await page.locator('#next').click();await page.getByRole('heading',{name:'tighten validation',exact:true}).waitFor();assert.match(await page.getByLabel('变更前内容').innerText(),/v > 0/);assert.match(await page.getByLabel('变更后内容').innerText(),/v > 1/);
  await page.locator('#next').click();await page.getByRole('heading',{name:'add validation',exact:true}).waitFor();assert.equal(await page.locator('#next').isDisabled(),true);assert.match(await page.locator('#commit-facts').innerText(),new RegExp(fixture.first));
  await page.locator('#new-pane .comment-trigger[data-line="3"]').click();await page.getByLabel('行评论',{exact:true}).fill('最初版本为什么从零开始？');await page.getByRole('button',{name:'添加评论',exact:true}).click();await page.locator('#return').click();await page.getByRole('heading',{name:'已返回原 AI 会话',exact:true}).waitFor();result=await client.tool('git_ui_result',{session_id:range.session_id});assert.equal(result.line_comments.length,2);assert.equal(result.line_comments[0].commit,fixture.head);assert.equal(result.line_comments[1].commit,fixture.first);assert.equal(result.line_comments[1].path,'旧 逻辑.go');
  checks.push({name:'range history pages select one actual commit comparison at a time and comments retain exact historical identity',result:'pass'});
  const close=await client.tool('git_open_history',{worktree:fixture.worktree,wait_seconds:0});await page.goto(close.url);await page.getByRole('heading',{name:'adjust threshold',exact:true}).waitFor();await page.locator('#new-pane .comment-trigger').first().click();await page.getByLabel('行评论',{exact:true}).fill('未提交草稿');await page.locator('#close').click();await page.getByRole('button',{name:'继续评论',exact:true}).click();assert.equal(await page.getByLabel('行评论',{exact:true}).inputValue(),'未提交草稿');await page.locator('#close').click();await page.getByRole('button',{name:'丢弃并关闭',exact:true}).click();await page.getByRole('heading',{name:'已返回原 AI 会话',exact:true}).waitFor();const ended=await client.tool('git_ui_result',{session_id:close.session_id});assert.equal(ended.line_comments,undefined);assert.equal(ended.selection,undefined);assert.equal(fingerprint(),before);await new Promise(resolve=>setTimeout(resolve,1800));await assert.rejects(()=>fetch(close.url));
  checks.push({name:'discard draft, close listener, native Git histories only; files/index/refs unchanged',result:'pass'});
  await client.close();assert.deepEqual(pageErrors,[]);console.log('MCP history browser roundtrip: '+checks.length+' checks passed.');
} finally {
  await browser.close();
  for (const client of clients) { try { await client.close(); } catch {} }
  await writeFile(join(evidence, 'browser-demo.json'), JSON.stringify({ time: new Date().toISOString(), platform: process.platform + '/' + process.arch, binary_sha256: createHash('sha256').update(await readFile(cli)).digest('hex'), fixture_root: fixtureRoot, synthetic_only: true, model_invoked: false, checks, page_errors: pageErrors, events }, null, 2) + '\n');
}
