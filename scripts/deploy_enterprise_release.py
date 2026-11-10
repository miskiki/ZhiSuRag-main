"""Upgrade the existing local Compose deployment using verified release assets.

Default mode only prepares and validates the proposed overlay. --apply performs
backups and replaces app/frontend; --rollback restores the previous code/UI while
keeping additive enterprise tables and their migration files.
"""
import argparse
import hashlib
import json
import pathlib
import shutil
import subprocess
import sys
import time

import requests
import yaml


class OverrideList(list):
    pass


class Loader(yaml.SafeLoader):
    pass


class Dumper(yaml.SafeDumper):
    pass


Loader.add_constructor('!override', lambda loader, node: OverrideList(loader.construct_sequence(node)))
Dumper.add_representer(OverrideList, lambda dumper, data: dumper.represent_sequence('!override', data))


def run(args, **kwargs):
    return subprocess.run(args, check=True, **kwargs)


def counts():
    tables = ['users', 'tenants', 'knowledge_bases', 'knowledges', 'custom_agents', 'organizations', 'sessions', 'messages']
    sql = 'SELECT json_build_object(' + ','.join("'%s',(SELECT COUNT(*) FROM %s)" % (name, name) for name in tables) + ');'
    result = run(['docker', 'exec', '-i', 'ZhiShu-postgres', 'sh', '-c',
                  'exec psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 -At'],
                 input=sql.encode(), capture_output=True)
    return json.loads(result.stdout)


def overlay_mount(service, target, source):
    service['volumes'] = [v for v in service.get('volumes', [])
                          if not (isinstance(v, dict) and v.get('target') == target)]
    service['volumes'].append({'type': 'bind', 'source': source.as_posix(), 'target': target, 'read_only': True})


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--release-dir', type=pathlib.Path, required=True)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument('--apply', action='store_true')
    mode.add_argument('--rollback', action='store_true')
    args = parser.parse_args()
    root = pathlib.Path(__file__).resolve().parent.parent
    release = args.release_dir.resolve()
    backup = release / 'backup'
    assert release.is_dir() and backup.is_dir(), 'Prepare release and backups first'
    original = backup / 'docker-compose.override.yml'
    assert original.is_file(), 'Original deployment overlay backup is required'
    target = root / 'docker-compose.override.yml'
    previous = yaml.load(original.read_text(encoding='utf-8-sig'), Loader=Loader)
    # Even old code must be able to read version 91 after rollback. No DROP or
    # automatic database restore is attempted, so subsequent business writes survive.
    rollback = yaml.load(original.read_text(encoding='utf-8-sig'), Loader=Loader)
    overlay_mount(rollback['services']['app'], '/app/migrations/versioned', release / 'migrations/versioned')
    (release / 'compose.rollback.yml').write_text(yaml.dump(rollback, Dumper=Dumper, allow_unicode=True, sort_keys=False), encoding='utf-8')
    if args.rollback:
        shutil.copy2(release / 'compose.rollback.yml', target)
    else:
        for path in [release / 'ZhiShu', release / 'web/index.html', release / 'migrations/versioned/000091_enterprise_appointments.up.sql']:
            assert path.is_file(), 'Missing verified asset: ' + str(path)
        overlay_mount(previous['services']['app'], '/app/ZhiShu', release / 'ZhiShu')
        overlay_mount(previous['services']['app'], '/app/migrations/versioned', release / 'migrations/versioned')
        overlay_mount(previous['services']['frontend'], '/usr/share/nginx/html', release / 'web')
        previous['services']['app'].setdefault('environment', {})['ZHISHU_ENTERPRISE_ENABLED'] = 'true'
        proposal = release / 'compose.release.yml'
        proposal.write_text(yaml.dump(previous, Dumper=Dumper, allow_unicode=True, sort_keys=False), encoding='utf-8')
        result = run(['docker', 'compose', '-p', 'zhishu', '-f', str(root / 'docker-compose.yml'), '-f', str(proposal), 'config', '--format', 'json'], capture_output=True)
        config = json.loads(result.stdout)
        live = json.loads(run(['docker', 'inspect', 'ZhiShu-app'], capture_output=True).stdout)[0]
        old_environment = dict(item.split('=', 1) for item in live['Config']['Env'])
        new_environment = config['services']['app']['environment']
        changed = [key for key, value in new_environment.items() if key in old_environment
                   and str(value) != old_environment[key] and key not in ['ZHISHU_ENTERPRISE_ENABLED', 'ZHISHU_ENTERPRISE_NAME']]
        assert not changed, 'Unexpected runtime environment drift: ' + ', '.join(changed)
        assert config['services']['app']['image'] == live['Config']['Image'], 'Base runtime image must stay unchanged'
        if not args.apply:
            print(json.dumps({'prepared': True, 'app': 'ZhiShu-app', 'frontend': 'ZhiShu-frontend', 'environment_drift': changed}))
            return
        before = counts()
        (backup / 'business-counts-before.json').write_text(json.dumps(before, indent=2), encoding='utf-8')
        run(['docker', 'stop', '--time', '30', 'ZhiShu-app'], stdout=subprocess.DEVNULL)
        try:
            with (backup / 'final.dump').open('wb') as output:
                run(['docker', 'exec', 'ZhiShu-postgres', 'sh', '-c', 'exec pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc'], stdout=output)
            with (backup / 'files-and-report-tasks.tar.gz').open('wb') as output:
                run(['docker', 'run', '--rm', '--volumes-from', 'ZhiShu-app:ro', '--entrypoint', 'tar', live['Config']['Image'], '-czf', '-', '-C', '/data', 'files', 'report-tasks'], stdout=output)
        except BaseException:
            run(['docker', 'start', 'ZhiShu-app'], stdout=subprocess.DEVNULL)
            raise
        shutil.copy2(proposal, target)
    command = ['docker', 'compose', '-p', 'zhishu', '-f', str(root / 'docker-compose.yml'), '-f', str(target),
               'up', '-d', '--no-deps', '--no-build', '--pull', 'never', '--wait', '--wait-timeout', '120', 'app', 'frontend']
    try:
        run(command)
        for _ in range(30):
            try:
                if requests.get('http://127.0.0.1:18080/health', timeout=2).status_code == 200:
                    break
            except requests.RequestException:
                pass
            time.sleep(1)
        else:
            raise RuntimeError('Application health check failed')
        assert requests.get('http://localhost/', timeout=5).status_code == 200
        after = counts()
        (release / 'business-counts-after.json').write_text(json.dumps(after, indent=2), encoding='utf-8')
        if args.apply:
            assert all(after[name] >= count for name, count in before.items()), 'Business row counts decreased'
        evidence = {'healthy': True, 'rolled_back': args.rollback, 'counts': after}
        (release / 'deployment-result.json').write_text(json.dumps(evidence, indent=2), encoding='utf-8')
        print(json.dumps(evidence))
    except BaseException:
        if args.apply:
            print('Deployment verification failed; restoring previous application and UI.', file=sys.stderr)
            shutil.copy2(release / 'compose.rollback.yml', target)
            run(command)
        raise


if __name__ == '__main__':
    main()
