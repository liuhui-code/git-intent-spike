"""Run real CLI/Git Town paths on fresh, local-only disposable fixtures."""
import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import platform
import subprocess
import sys
import tempfile

from fixture import create


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--cli', required=True)
    parser.add_argument('--evidence', required=True)
    opts = parser.parse_args()
    cli = str(Path(opts.cli).resolve())
    evidence = Path(opts.evidence).resolve()
    evidence.mkdir(parents=True, exist_ok=True)
    root = Path(tempfile.mkdtemp(prefix='git-intent-demo-'))
    env = dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_SYSTEM=os.devnull,
               GIT_EDITOR='true', GIT_MERGE_AUTOEDIT='no')
    events = []
    scenarios = []

    def call(cwd, args, expected=0):
        p = subprocess.run(args, cwd=cwd, env=env, text=True, capture_output=True, timeout=150)
        out = p.stdout
        if args[0] == cli and p.returncode == 0:
            data = json.loads(out)
            task = data['task']
            out = {'observed_state': data['observed_state'], 'observed_reason': data['observed_reason'],
                   'task_id': task['task_id'], 'start_head_oid': task['start_head_oid'],
                   'rounds': task['rounds'], 'operation': task.get('operation')}
            # Full task record is separately retained once per scenario.
        events.append({'time': datetime.datetime.now(datetime.timezone.utc).isoformat(),
                       'cwd': str(cwd), 'argv': args, 'exit_code': p.returncode,
                       'stdout': out, 'stderr': p.stderr,
                       'raw_stdout_sha256': hashlib.sha256(p.stdout.encode()).hexdigest()})
        if p.returncode != expected:
            raise AssertionError(f'{args!r}: expected {expected}, got {p.returncode}\n{p.stdout}\n{p.stderr}')
        return p.stdout

    def intent(repo, *args, expected=0):
        return call(repo, [cli, '-C', str(repo), *args], expected)

    def fixture(name, conflict=False):
        repo = create(root / name, conflict)
        worktree = repo.parent / 'task 中文 space'
        intent(repo, 'begin', name, str(worktree), 'main')
        return repo, worktree

    def keep(repo, name):
        state = repo / '.git' / 'git-intent' / 'task.json'
        (evidence / (name + '-task.json')).write_text(state.read_text(), encoding='utf-8')
        scenarios.append({'scenario': name, 'result': 'pass', 'task_evidence': name + '-task.json'})
        print(name + ': pass', flush=True)

    try:
        repo, wt = fixture('normal')
        remote_before = call(repo, ['git', 'ls-remote', 'origin'])
        intent(repo, 'begin', 'second', str(root / 'second'), 'main', expected=1)
        intent(repo, 'sync')
        intent(repo, 'sync', expected=1)
        assert call(repo, ['git', 'ls-remote', 'origin']) == remote_before
        intent(repo, 'candidate', 'refs/remotes/origin/main', '--', 'message.txt')
        intent(repo, 'validate', '--', sys.executable, '-c',
               "from pathlib import Path; assert Path('message.txt').read_text() == 'hello feature\\n'")
        (wt / 'message.txt').write_text('hello revised\n', encoding='utf-8')
        assert json.loads(intent(repo, 'status'))['observed_state'] == 'review_stale'
        intent(repo, 'candidate', 'refs/remotes/origin/main', '--', 'message.txt')
        status = json.loads(intent(repo, 'status'))
        assert len(status['task']['rounds']) == 2
        assert not status['task']['rounds'][-1]['validation_valid']
        keep(repo, 'normal-two-candidates')

        repo, wt = fixture('conflict', True)
        remote_before = call(repo, ['git', 'ls-remote', 'origin'])
        intent(repo, 'sync', expected=1)
        unmerged = call(wt, ['git', 'ls-files', '--unmerged', '-z'])
        assert 'message.txt' in unmerged
        (wt / 'message.txt').write_text('hello feature and upstream\n', encoding='utf-8')
        intent(repo, 'continue', expected=1)  # removing markers does not resolve index
        call(wt, ['git', 'add', '--', 'message.txt'])
        intent(repo, 'continue')
        assert not call(wt, ['git', 'ls-files', '--unmerged', '-z'])
        assert call(repo, ['git', 'ls-remote', 'origin']) == remote_before
        intent(repo, 'candidate', 'refs/remotes/origin/main', '--', 'message.txt')
        intent(repo, 'validate', '--', sys.executable, '-c',
               "from pathlib import Path; assert Path('message.txt').read_text() == 'hello feature and upstream\\n'")
        keep(repo, 'conflict-continue-no-push')

        repo, wt = fixture('undo')
        before = call(wt, ['git', 'for-each-ref', '--format=%(refname) %(objectname)', 'refs/heads/'])
        intent(repo, 'sync')
        (wt / 'ignored.txt').write_text('keep ignored\n', encoding='utf-8')
        intent(repo, 'undo-operation')
        assert call(wt, ['git', 'for-each-ref', '--format=%(refname) %(objectname)', 'refs/heads/']) == before
        assert (wt / 'ignored.txt').read_text() == 'keep ignored\n'
        keep(repo, 'undo-immediate')

        for name, commit in [('undo-dirty', False), ('undo-later-candidate', True)]:
            repo, wt = fixture(name)
            intent(repo, 'sync')
            (wt / 'message.txt').write_text('later user change\n', encoding='utf-8')
            if commit:
                intent(repo, 'candidate', 'refs/remotes/origin/main', '--', 'message.txt')
            before = call(wt, ['git', 'rev-parse', 'HEAD'])
            intent(repo, 'undo-operation', expected=1)
            assert call(wt, ['git', 'rev-parse', 'HEAD']) == before
            assert (wt / 'message.txt').read_text() == 'later user change\n'
            keep(repo, name)

        repo, wt = fixture('undo-operation-mismatch')
        intent(repo, 'sync')
        town = os.environ.get('GIT_INTENT_TOWN', 'git-town')
        call(wt, [town, 'set-parent', 'main', '--non-interactive'])
        before = call(wt, ['git', 'rev-parse', 'HEAD'])
        intent(repo, 'undo-operation', expected=1)
        assert call(wt, ['git', 'rev-parse', 'HEAD']) == before
        keep(repo, 'undo-operation-mismatch')

        repo, wt = fixture('fetch-failure')
        # ls-remote still works, but fetch fails for a nonexistent remote branch.
        call(repo, ['git', 'config', '--replace-all', 'remote.origin.fetch',
                    'refs/heads/does-not-exist:refs/remotes/origin/missing'])
        intent(repo, 'sync', expected=1)
        status = json.loads(intent(repo, 'status'))
        assert status['observed_state'] in ('failed', 'unknown')
        assert not status['task']['operation']['complete']
        intent(repo, 'sync', expected=1)  # never rerun an uncertain/failed operation blindly
        keep(repo, 'fetch-failure-no-success')
    finally:
        report = {'time': datetime.datetime.now(datetime.timezone.utc).isoformat(),
                  'platform': platform.platform(), 'python': sys.version, 'fixture_root': str(root),
                  'project_commit': subprocess.check_output(['git', 'rev-parse', 'HEAD'], text=True).strip(),
                  'code_state': 'uncommitted implementation; source digest in manifest.json',
                  'scenarios': scenarios, 'events': events,
                  'limits': 'No human Crit review, no Windows execution, no resource measurements.'}
        (evidence / 'demo.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
        print('Preserved fixture:', root, flush=True)


if __name__ == '__main__':
    main()
