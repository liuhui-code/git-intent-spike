"""Disposable local-only fixture. Refuses to reuse an existing directory."""
import json
import os
from pathlib import Path
import subprocess
import sys


def run(cwd, *args):
    env = dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_SYSTEM=os.devnull,
               GIT_TERMINAL_PROMPT='0', GIT_EDITOR='true', GIT_MERGE_AUTOEDIT='no')
    p = subprocess.run(args, cwd=cwd, env=env, text=True, capture_output=True)
    if p.returncode:
        raise RuntimeError(f'{list(args)!r}: {p.returncode}\n{p.stdout}{p.stderr}')
    return p.stdout.strip()


def create(root, conflict=False):
    root = Path(root).resolve()
    root.mkdir(parents=True, exist_ok=False)
    remote, repo, writer = (root / p for p in ('remote.git', 'source', 'upstream'))
    run(root, 'git', 'init', '--bare', '--initial-branch=main', str(remote))
    run(root, 'git', 'clone', str(remote), str(repo))
    for cwd in (repo,):
        run(cwd, 'git', 'config', 'user.name', 'Spike Fixture')
        run(cwd, 'git', 'config', 'user.email', 'spike@example.invalid')
    (repo / '.gitignore').write_text('ignored.txt\n', encoding='utf-8')
    (repo / '.gitattributes').write_text('* text eol=lf\n', encoding='utf-8')
    (repo / 'message.txt').write_text('hello base\n', encoding='utf-8')
    run(repo, 'git', 'add', '--', '.gitignore', '.gitattributes', 'message.txt')
    run(repo, 'git', 'commit', '-m', 'fixture base')
    run(repo, 'git', 'push', '-u', 'origin', 'main')
    run(root, 'git', 'clone', str(remote), str(writer))
    run(writer, 'git', 'config', 'user.name', 'Spike Fixture')
    run(writer, 'git', 'config', 'user.email', 'spike@example.invalid')
    run(repo, 'git', 'checkout', '-b', 'feature')
    (repo / 'message.txt').write_text('hello feature\n', encoding='utf-8')
    run(repo, 'git', 'add', '--', 'message.txt')
    run(repo, 'git', 'commit', '-m', 'feature greeting')
    path = 'message.txt' if conflict else 'upstream.txt'
    (writer / path).write_text('hello upstream\n', encoding='utf-8')
    run(writer, 'git', 'add', '--', path)
    run(writer, 'git', 'commit', '-m', 'upstream update')
    run(writer, 'git', 'push', 'origin', 'main')
    settings = {'main-branch': 'main', 'sync-feature-strategy': 'merge',
                'sync-upstream': 'false', 'push-branches': 'false',
                'perennial-branches': ''}
    for key, value in settings.items():
        run(repo, 'git', 'config', 'git-town.' + key, value)
    (repo / 'ignored.txt').write_text('preserve me\n', encoding='utf-8')
    return repo


if __name__ == '__main__':
    if len(sys.argv) not in (2, 3):
        raise SystemExit('usage: python3 demo/fixture.py NEW_DIRECTORY [conflict]')
    print(create(sys.argv[1], len(sys.argv) == 3 and sys.argv[2] == 'conflict'))
