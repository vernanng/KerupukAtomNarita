import subprocess,pathlib
for stage in ['claim','worker','review','full']:
    disk=stage+'.raw'
    if pathlib.Path(disk).exists():raise SystemExit('refuse reuse')
    with subprocess.Popen(['sh','boot.sh',disk],stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True) as p:
        for line in p.stdout:
            print(line.strip(),flush=True)
            if line.strip()=='CUT '+stage:
                p.kill()
                assert p.wait()==-9
                break
        else:raise SystemExit('guest failed')
