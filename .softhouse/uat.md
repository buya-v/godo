# godo — UAT definition

godo's acceptance suite already exists and is a single command. UAT here means
running it on the MERGED tree and reading all nine legs.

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

1. The three godo containers running and healthy (`godo-postgres`,
   `godo-postgres-test`, `godo-redis`):
   `docker ps --filter health=healthy --format '{{.Names}}' | grep -c '^godo-'` is 3.
   If one has exited, `docker start` it and wait for health.
2. Host load below ~12 (`uptime`). Above that the browser specs crash. Waiting
   is cheaper than diagnosing.

## Pass criteria

All nine legs `ok`. In particular:

- `backend integration` must read `fail=0 skip=0 package_failures=0`. A non-zero
  skip count is a FAILURE here, not a pass: a skip means a guard fired or a
  dependency was missing, and the test proved nothing.
- `browser specs` must read `72 passed`.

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
