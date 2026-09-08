import { execFileSync } from 'child_process';
import { mkdirSync, writeFileSync } from 'fs';
import path from 'path';

/**
 * Failure-artifact helpers for browser tests. When a Playwright run ends in
 * failure we snapshot the development database so the state that produced the
 * failure can be reproduced locally. The snapshot is a best-effort side effect:
 * it must never mask the original test failure, so all errors degrade to a
 * skipped result rather than throwing.
 */

export interface DbDumpResult {
  /** Absolute path the dump was written to (or would have been written to). */
  path: string;
  /** True when no database dump tool was available. */
  skipped: boolean;
  /** Human-readable reason the dump was skipped, when applicable. */
  error?: string;
}

/** Stable timestamp usable inside a filesystem path. */
export function buildTimestamp(now: Date = new Date()): string {
  return now.toISOString().replace(/[:.]/g, '-');
}

/** Absolute destination path for a database snapshot. */
export function buildDumpPath(artifactDir: string, stamp: string): string {
  return path.join(artifactDir, `godo-db-${stamp}.sql`);
}

function runDump(cmd: string, args: string[]): Buffer | null {
  try {
    return execFileSync(cmd, args, {
      stdio: ['ignore', 'pipe', 'pipe'],
      timeout: 60_000,
      maxBuffer: 512 * 1024 * 1024,
    });
  } catch {
    return null;
  }
}

/**
 * Snapshot the development database into `artifactDir` (defaults to
 * `test-results/db-state`). Prefers the running `godo-postgres` container and
 * falls back to a host `pg_dump` against the mapped development port.
 */
export function dumpDatabaseState(artifactDir?: string): DbDumpResult {
  const dir =
    artifactDir || path.join(process.cwd(), 'test-results', 'db-state');
  mkdirSync(dir, { recursive: true });

  const outPath = buildDumpPath(dir, buildTimestamp());

  const candidates: Array<{ cmd: string; args: string[] }> = [
    {
      cmd: 'docker',
      args: ['exec', 'godo-postgres', 'pg_dump', '-U', 'godo', '-d', 'godo'],
    },
    {
      cmd: 'pg_dump',
      args: ['-h', 'localhost', '-p', '5434', '-U', 'godo', '-d', 'godo'],
    },
  ];

  for (const candidate of candidates) {
    const stdout = runDump(candidate.cmd, candidate.args);
    if (stdout !== null) {
      writeFileSync(outPath, stdout);
      return { path: outPath, skipped: false };
    }
  }

  return {
    path: outPath,
    skipped: true,
    error: 'no database dump tool available (tried godo-postgres and pg_dump)',
  };
}
