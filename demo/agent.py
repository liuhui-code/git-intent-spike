"""Exercise the agent argv/JSON boundary, without invoking a model."""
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

from fixture import create, run


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--cli', required=True)
    parser.add_argument('--evidence', required=True)
    opts = parser.parse_args()
    cli = str(Path(opts.cli).resolve())
    root = Path(tempfile.mkdtemp(prefix='git-intent-agent-')).resolve()
    events = []
    scenarios = []
    env = dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_SYSTEM=os.devnull,
               GIT_EDITOR='true', GIT_MERGE_AUTOEDIT='no')

    def call(repo, action, *args, expected=0):
        argv = [cli, 'agent', '-C', str(repo), action, *args]
        process = subprocess.run(argv, cwd=repo, env=env, text=True,
                                 capture_output=True, timeout=150)
        result = json.loads(process.stdout)  # also parse nonzero exits
        events.append({'time': datetime.datetime.now(datetime.timezone.utc).isoformat(),
                       'argv': argv, 'cwd': str(repo), 'exit_code': process.returncode,
                       'stdout': result, 'stderr': process.stderr})
        assert process.returncode == expected, events[-1]
        assert process.stderr == '', events[-1]
        assert result['protocol_version'] == 1 and result['exit_code'] == expected
        assert result['command_ok'] == (expected == 0) and result['verified'] is False
        return result

    try:
        for name, conflict in [('normal', False), ('conflict', True)]:
            repo = create(root / name, conflict)
            wt = repo.parent / 'task 中文 space'
            assert call(repo, 'status')['state'] == 'idle'
            created = call(repo, 'begin', name, str(wt), 'main')
            assert created['task']['worktree'] == str(wt)
            remote = run(repo, 'git', 'ls-remote', 'origin')
            result = call(repo, 'sync', expected=1 if conflict else 0)
            if conflict:
                assert result['state'] == 'awaiting_conflict'
                assert result['worktree']['unmerged_paths'] == ['message.txt']
                (wt / 'message.txt').write_text('hello feature and upstream\n', encoding='utf-8')
                result = call(repo, 'continue', expected=1)
                assert result['worktree']['unmerged_paths'] == ['message.txt']
                run(wt, 'git', 'add', '--', 'message.txt')
                result = call(repo, 'continue')
            assert result['state'] == 'awaiting_candidate'
            assert run(repo, 'git', 'ls-remote', 'origin') == remote
            candidate = call(repo, 'candidate', 'refs/remotes/origin/main', '--', 'message.txt')
            assert candidate['candidate']['content_current'] is True
            assert candidate['candidate']['validation_passed'] is False
            literal = 'literal 中文 space `not shell` $(not shell) "quote"'
            expected_text = 'hello feature and upstream\n' if conflict else 'hello feature\n'
            validated = call(repo, 'validate', '--', sys.executable, '-c',
                             'from pathlib import Path; import sys; '
                             'assert Path("message.txt").read_text() == sys.argv[2]; '
                             'print(sys.argv[1], end="")', literal, expected_text)
            assert validated['candidate']['validation']['stdout'] == literal
            assert validated['candidate']['validation_passed'] is True
            failed = call(repo, 'validate', '--', sys.executable, '-c', 'raise SystemExit(7)', expected=1)
            assert failed['candidate']['validation']['exit_code'] == 7
            assert failed['candidate']['validation_passed'] is False
            (wt / 'message.txt').write_text('changed after validation\n', encoding='utf-8')
            stale = call(repo, 'status')
            assert stale['state'] == 'review_stale'
            assert stale['candidate']['validation_passed'] is False
            assert stale['task']['task_id'] == created['task']['task_id']
            scenarios.append({'name': name, 'result': 'pass'})
            print(name + ': agent argv/JSON pass', flush=True)
        result = call(repo, 'not-an-action', expected=2)
        assert result['error']['kind'] == 'invalid_request'
    finally:
        report = {'time': datetime.datetime.now(datetime.timezone.utc).isoformat(),
                  'platform': platform.platform(), 'fixture_root': str(root),
                  'binary_sha256': hashlib.sha256(Path(cli).read_bytes()).hexdigest(),
                  'scenarios': scenarios, 'events': events,
                  'limits': 'No model invocation, human Crit review or native Windows run.'}
        Path(opts.evidence).write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
        print('Preserved fixture:', root, flush=True)


if __name__ == '__main__':
    main()
