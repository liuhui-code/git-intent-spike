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
async function makeFixture(name, conflict) {
  const root = join(fixtureRoot, name), source = join(root, 'source'), worktree = join(root, 'task 中文 space');
  await mkdir(source, { recursive: true });
  git(source, 'init', '--initial-branch=main'); git(source, 'config', 'user.name', 'Visual Fixture'); git(source, 'config', 'user.email', 'fixture@example.invalid');
  await writeFile(join(source, 'message.txt'), 'base\n'); git(source, 'add', '--', 'message.txt'); git(source, 'commit', '-m', 'base');
  git(source, 'worktree', 'add', '-b', 'visual-task', worktree, 'main');
  if (conflict) {
    git(worktree, 'branch', 'incoming'); await writeFile(join(worktree, 'message.txt'), 'local greeting\n'); git(worktree, 'add', '--', 'message.txt'); git(worktree, 'commit', '-m', 'local greeting');
    git(worktree, 'checkout', 'incoming'); await writeFile(join(worktree, 'message.txt'), 'incoming greeting\n'); git(worktree, 'add', '--', 'message.txt'); git(worktree, 'commit', '-m', 'incoming greeting');
    git(worktree, 'checkout', 'visual-task'); const r = run(worktree, 'git', 'merge', '--no-edit', 'incoming'); assert.notEqual(r.status, 0);
  } else {
    await writeFile(join(worktree, 'message.txt'), 'modified for visual review\n');
    await writeFile(join(worktree, '用户 选择.txt'), 'new text file\n');
  }
  return { source, worktree };
}
async function connect() {
  const child = spawn(cli, ['mcp', '--no-open'], { env, stdio: ['pipe', 'pipe', 'pipe'] });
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
  const page = await browser.newPage({ viewport: { width: 1280, height: 950 } }); page.on('pageerror', error => pageErrors.push(error.message));
  const fixture = await makeFixture('conflicts', true); const client = await connect();
  const tools = await client.list(); assert.deepEqual(tools.tools.map(t => t.name).sort(), ['git_resolve_conflicts', 'git_ui_result', 'git_open_history', 'git_open_changes'].sort());
  const originalIndex = git(fixture.worktree, 'ls-files', '--stage', '-z');
  const interaction = await client.tool('git_resolve_conflicts', { task_id: 'synthetic-conflict-task', worktree: fixture.worktree, wait_seconds: 0, prompt: 'SYNTHETIC: decide how to combine both greetings', suggestions: [{ path: 'message.txt', content: 'local and incoming greeting\n', explanation: 'Synthetic candidate; a model was not invoked.' }] });
  assert.equal(interaction.status, 'awaiting_user');
  await page.goto(interaction.url); await page.getByRole('heading', { name: '合并冲突' }).waitFor(); await noOverflow(page);
  const panes=await page.locator('.pane').evaluateAll(nodes=>nodes.map(n=>{const r=n.getBoundingClientRect();return {x:r.x,y:r.y,width:r.width}}));assert.equal(panes.length,3);assert.equal(panes[0].y,panes[1].y);assert.equal(panes[1].y,panes[2].y);assert.ok(panes[0].x<panes[1].x&&panes[1].x<panes[2].x);assert.equal(await page.locator('aside,#feedback,#comment').count(),0);
  await writeFile(join(evidence, 'conflict-accessibility.txt'), await page.locator('body').ariaSnapshot());
  await page.getByRole('button', { name: '使用 AI 提案', exact: true }).click();
  assert.equal(await page.getByRole('textbox', { name: '最终合并结果' }).inputValue(), 'local and incoming greeting\n');
  await page.getByRole('button', { name: '确认此文件的结果', exact: true }).click();
  await page.context().setOffline(true);
  await page.evaluate(()=>panelLifecycle.start({...payload.result,expires_at:new Date(Date.now()+100).toISOString()}));
  await page.waitForFunction(()=>!document.querySelector('#error').hidden&&document.querySelector('#error').textContent.includes('连接'));
  assert.equal(await page.getByRole('textbox',{name:'最终合并结果'}).inputValue(),'local and incoming greeting\n');
  assert.equal(await page.getByRole('button',{name:'保存已确认结果，返回 AI'}).isDisabled(),true);
  assert.equal(git(fixture.worktree,'ls-files','--stage','-z'),originalIndex);
  await page.context().setOffline(false);
  await page.evaluate(()=>window.dispatchEvent(new Event('focus')));
  await page.waitForFunction(()=>document.querySelector('#error').hidden);
  assert.equal(await page.getByRole('button',{name:'保存已确认结果，返回 AI'}).isDisabled(),false);
  checks.push({name:'connection loss preserves confirmed merge draft and index, disables saving, and recovers without automatic save',result:'pass'});
  await page.screenshot({ animations: 'disabled', path: join(evidence, 'screenshots', 'conflicts-desktop.png'), fullPage: true });
  await page.setViewportSize({ width: 320, height: 900 }); await noOverflow(page);
  await page.screenshot({ animations: 'disabled', path: join(evidence, 'screenshots', 'conflicts-mobile.png'), fullPage: true });
  await page.setViewportSize({ width: 1280, height: 950 });

  const waiting = client.tool('git_ui_result', { session_id: interaction.session_id, wait_seconds: 30 });
  await page.getByRole('button', { name: '保存已确认结果，返回 AI' }).click(); await page.getByRole('heading', { name: '你的结果已交回 AI' }).waitFor();
  const result = await waiting; assert.equal(result.user_action, 'saved_not_staged'); assert.equal(result.task_id, 'synthetic-conflict-task'); assert.equal(result.repository_changed, true); assert.equal(result.index_changed, false); assert.equal(result.content_current, true);
  assert.equal(await readFile(join(fixture.worktree, 'message.txt'), 'utf8'), 'local and incoming greeting\n'); assert.equal(git(fixture.worktree, 'ls-files', '--stage', '-z'), originalIndex);
  checks.push({ name: 'conflict browser response returns to waiting MCP call without staging', result: 'pass' });
  await client.close();

  assert.deepEqual(pageErrors, []);
  console.log('MCP visual browser roundtrip: ' + checks.length + ' checks passed.');
} finally {
  await browser.close();
  for (const client of clients) { try { await client.close(); } catch {} }
  await writeFile(join(evidence, 'browser-demo.json'), JSON.stringify({ time: new Date().toISOString(), platform: process.platform + '/' + process.arch, binary_sha256: createHash('sha256').update(await readFile(cli)).digest('hex'), fixture_root: fixtureRoot, synthetic_only: true, model_invoked: false, checks, page_errors: pageErrors, events }, null, 2) + '\n');
}
