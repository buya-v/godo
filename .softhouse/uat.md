# godo — UAT definition

godo's acceptance suite already exists and is a single command. UAT here means
running it on the MERGED tree and reading all fourteen legs.

## Deploy / refresh the system under test

The gate builds and restarts the reviewer server itself from the tree under
test, so no separate deploy step is needed:

    env VERIFY_NO_WAIT=1 VERIFY_LEAN=0 bash scripts/verify-run.sh

Run it detached so it survives a tool timeout, and poll for the process to exit:

    nohup python3 -c 'import os,sys; os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
      env VERIFY_NO_WAIT=1 VERIFY_LEAN=0 bash scripts/verify-run.sh \
      > test-results/verify/run.log 2>&1 < /dev/null &

## Binary proof

Satisfied by the gate itself: the `reviewer server :8081` leg reports
`ok (rebuilt from this tree)`, which is the proof that the running server
carries this run's code rather than a stale image. Quote that line in the UAT
log. If it reports anything else, the suite result is not evidence.

## Pre-flight

1. All five godo containers running and healthy:
   `docker ps --filter health=healthy --format '{{.Names}}' | grep -c '^godo-'` is 5.
   If one has exited, `docker start` it and wait for health — a single container
   dying is invisible to the daemon check and the differentials SKIP when the
   reference is unreachable, so a suite can report a cheerful `ok` with 100+
   skips while testing almost nothing.
2. Host load below ~12 (`uptime`). Above that the browser specs crash. Waiting
   is cheaper than diagnosing.
3. Reference reachable: `curl -s -o /dev/null -w '%{http_code}' http://localhost:8070/web/login` is 303.

## Pass criteria

All fourteen legs `ok`. In particular:

- `backend integration` must read `fail=0 skip=0 package_failures=0`. A non-zero
  skip count is a FAILURE here, not a pass: skips mean the reference was
  unreachable or a guard fired.
- `browser specs` must read `72 passed`.
- `reference state` must match the committed fingerprint, after the
  `reference residue` leg has purged.

## Confirming tests ran

A green suite is not proof a specific test ran. For every test added or changed,
confirm it by name against the event log, and that it did not skip:

    python3 - <<'PY'
    import json
    ran=passed=skipped=set()
    # read test-results/backend/integration.json, collect Action run/pass/skip per Test
    PY

Check the event log's mtime falls inside this run's window — a stale
`integration.json` from an earlier gate will happily confirm anything.

## Residue

The gate purges reference residue itself. Afterwards confirm zero ZQ7 records
remain on both sides for every model the run touched, with `active_test=False`
where applicable — archived residue hides behind Odoo's default active filter.
