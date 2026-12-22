import os, pathlib, subprocess, tarfile, tempfile

src=pathlib.Path(__file__).resolve().parents[2]
sha='a'*40
with tempfile.TemporaryDirectory() as root:
 root=pathlib.Path(root); home=root/'home'; base=home/'kvmm/BACK_2026_2_KVMM'; inc=home/'.kvmm-ci/incoming'/sha
 (base/'deploy').mkdir(parents=True); inc.mkdir(parents=True)
 for name in ('.env','.env.postgres','postgres-exporter.env'): (base/'deploy'/name).write_text('')
 (inc/'image.tar.gz').touch()
 with tarfile.open(inc/'release.tar.gz','w:gz') as archive:
  for name in ('compose.yaml','deploy/ci/compose.images.yaml','deploy/ci/deploy.sh'):
   archive.add(src/name,arcname=name)
  info=tarfile.TarInfo('db/migrations'); info.type=tarfile.DIRTYPE; archive.addfile(info)
 bindir=root/'bin'; bindir.mkdir(); log=root/'log'
 docker='''#!/bin/bash\nset -e\nprintf 'docker %s\\n' "$*" >> "$TEST_LOG"\nif [[ "$1" = inspect && "$3" = *Config.Env* ]]; then\n echo '["POSTGRES_USER=kvmm","POSTGRES_PASSWORD=special@:/?#","POSTGRES_DB=kvmm"]'\nelif [[ "$1" = inspect && "$3" = *State.Running* ]]; then\n echo 'true false'\nelif [[ "$1" = inspect ]]; then\n echo 'back_2026_2_kvmm'\nfi\n'''
 (bindir/'docker').write_text(docker)
 (bindir/'migrate').write_text('#!/bin/bash\nprintf "migrate\\n" >> "$TEST_LOG"\nexit "${MIGRATE_FAIL:-0}"\n')
 (bindir/'curl').write_text('#!/bin/bash\nprintf "curl\\n" >> "$TEST_LOG"\n')
 for f in bindir.iterdir(): f.chmod(0o755)
 env={**os.environ,'HOME':str(home),'PATH':str(bindir)+':'+os.environ['PATH'],'TEST_LOG':str(log)}
 deploy=src/'deploy/ci/deploy.sh'
 result=subprocess.run(['bash',str(deploy),sha],env=env,capture_output=True,text=True)
 assert result.returncode==0,(result.stdout,result.stderr)
 text=log.read_text(); assert 'up -d --no-build --no-deps --force-recreate' in text and 'curl' in text
 assert 'special@:/?#' not in result.stdout+result.stderr+text
 log.write_text(''); env['MIGRATE_FAIL']='1'
 inc.mkdir(parents=True,exist_ok=True)
 (inc/'image.tar.gz').touch()
 with tarfile.open(inc/'release.tar.gz','w:gz') as archive:
  for name in ('compose.yaml','deploy/ci/compose.images.yaml','deploy/ci/deploy.sh'):
   archive.add(src/name,arcname=name)
  info=tarfile.TarInfo('db/migrations'); info.type=tarfile.DIRTYPE; archive.addfile(info)
 result=subprocess.run(['bash',str(deploy),sha],env=env,capture_output=True,text=True)
 assert result.returncode!=0 and 'Migration failed' in result.stderr
 assert 'up -d --no-build' not in log.read_text()
 print('Deploy simulation: success, migration failure, and secret handling passed')
