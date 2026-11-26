"""Pinned Crit interface probe. Synthetic comments/finishes are NOT human review."""
import argparse
import datetime
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time
import urllib.request

from fixture import create, run


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--crit', required=True)
    parser.add_argument('--evidence', required=True)
    opts = parser.parse_args()
    if (Path.home() / '.crit.config.json').exists():
        raise SystemExit('Probe requires no global Crit config (avoid invoking personal hooks).')
    crit = str(Path(opts.crit).resolve())
    root = Path(tempfile.mkdtemp(prefix='git-intent-crit-')).resolve()
    repo = create(root / 'fixture')
    wt = root / 'task 中文 space'
    run(repo, 'git', 'worktree', 'add', '-b', 'crit-probe', str(wt), 'feature')
    base = run(wt, 'git', 'rev-parse', 'main')
    first = run(wt, 'git', 'rev-parse', 'HEAD')
    env = dict(os.environ, CRIT_NO_UPDATE_CHECK='1', CRIT_NO_INTEGRATION_CHECK='1',
               GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_SYSTEM=os.devnull)
    events = []
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    daemon_url = None
    daemon_pid = None
    client = None
    client_stdout = None
    client_stderr = None

    def call(args):
        p = subprocess.run(args, cwd=wt, env=env, text=True, capture_output=True, timeout=30)
        events.append({'time': datetime.datetime.now(datetime.timezone.utc).isoformat(),
                       'cwd': str(wt), 'argv': args, 'exit_code': p.returncode,
                       'stdout': p.stdout, 'stderr': p.stderr})
        if p.returncode:
            raise RuntimeError(str(events[-1]))
        return p.stdout

    def api(path, payload=None):
        data = None if payload is None else json.dumps(payload).encode()
        req = urllib.request.Request(daemon_url + path, data=data,
                                     headers={'Content-Type': 'application/json'})
        with opener.open(req, timeout=5) as response:
            body = json.load(response)
        events.append({'http': req.method + ' ' + req.full_url, 'payload': payload, 'response': body})
        return body

    def start(head, n):
        nonlocal client, daemon_url, daemon_pid, client_stdout, client_stderr
        output = root / ('data-' + str(n))
        argv = [crit, 'review', '--range', base + '..' + head, '--no-open', '--output', str(output)]
        client_stdout = root / ('client-' + str(n) + '.stdout')
        client_stderr = root / ('client-' + str(n) + '.stderr')
        with client_stdout.open('w') as out, client_stderr.open('w') as err:
            client = subprocess.Popen(argv, cwd=wt, env=env, text=True, stdout=out, stderr=err)
        events.append({'started_argv': argv, 'cwd': str(wt)})
        for _ in range(450):
            if client.poll() is not None:
                raise RuntimeError('Crit client exited before readiness')
            p = subprocess.run([crit, 'status', '--json'], cwd=wt, env=env,
                               text=True, capture_output=True)
            if p.returncode == 0:
                status = json.loads(p.stdout)
                matches = status.get('sessions', [])
                if len(matches) == 1:
                    s = matches[0]
                    daemon_pid = s['pid']
                    daemon_url = 'http://127.0.0.1:' + str(s['port'])
                    try:
                        info = api('/api/session')
                    except Exception as error:
                        if not any('readiness_error' in event for event in events):
                            events.append({'readiness_error': repr(error), 'body': error.read().decode() if hasattr(error, 'read') else ''})
                        time.sleep(0.2)
                        continue
                    if info['focus'].get('head_sha') == head:
                        assert info['focus']['base_sha'] == base
                        events.append({'status_json': status})
                        return s['id']
            time.sleep(0.2)
        events.append({'last_status_stdout': p.stdout, 'last_status_stderr': p.stderr})
        raise RuntimeError('Crit session did not become ready')

    def finish_client():
        client.wait(timeout=15)
        stdout, stderr = client_stdout.read_text(), client_stderr.read_text()
        events.append({'client_exit_code': client.returncode, 'stdout': stdout, 'stderr': stderr})
        assert client.returncode == 0
        return stderr

    try:
        call([crit, '--version'])
        key = start(first, 1)
        call([crit, 'comment', '--session', key, 'message.txt:1', 'SYNTHETIC PROBE: include upstream greeting'])
        comments = json.loads(call([crit, 'comments', '--session', key, '--json']))
        assert comments
        feedback = api('/api/finish', {})
        assert feedback['approved'] is False
        assert 'approved: false' in finish_client()
        api('/api/shutdown?pid=' + str(daemon_pid), {})
        daemon_url = None
        (wt / 'message.txt').write_text('hello feature and upstream\n', encoding='utf-8')
        run(wt, 'git', 'add', '--', 'message.txt')
        run(wt, 'git', 'commit', '-m', 'synthetic feedback revision')
        second = run(wt, 'git', 'rev-parse', 'HEAD')
        start(second, 2)
        # Mimic the existing UI's focus picker. The daemon keeps the original
        # session identity while displaying a different, still valid range.
        api('/api/focus', {'kind': 'range', 'base_sha': base, 'head_sha': first})
        switched = api('/api/session')
        assert switched['focus']['head_sha'] == first
        result = api('/api/finish', {})
        assert result['approved'] is True
        assert 'approved: true' in finish_client()
        assert 'head_sha' not in result and 'base_sha' not in result
        print('Crit pinned range/comments work; finish-focus binding remains blocked.', flush=True)
    finally:
        if daemon_url:
            try:
                api('/api/shutdown?pid=' + str(daemon_pid), {})
            except Exception:
                pass  # An approved client normally already stops its own daemon.
        if client:
            if client.poll() is None:
                client.terminate()
            client.wait(timeout=10)
            stdout, stderr = client_stdout.read_text(), client_stderr.read_text()
            events.append({'cleanup_exit_code': client.returncode, 'stdout': stdout, 'stderr': stderr})
        report = {'time': datetime.datetime.now(datetime.timezone.utc).isoformat(),
                  'fixture_root': str(root), 'synthetic_only': True,
                  'human_review_result': 'blocked: not performed', 'events': events}
        Path(opts.evidence).write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    main()
