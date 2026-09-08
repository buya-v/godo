import { execFileSync } from 'child_process';
import { copyFileSync, existsSync, mkdirSync, writeFileSync } from 'fs';
import path from 'path';
import { buildTimestamp } from './db-state';

/**
 * Server-log failure-artifact helpers. When a Playwright run fails we copy the
 * backend and frontend server logs into the artifact directory so the state
 * that produced the failure can be reproduced. This is a best-effort side
 * effect that must never mask the original test failure, so every error
 * degrades to a skipped result instead of throwing.
 */

export interface LogSource {
  /** Stable identifier used for the output file name. */
  name: string;
  /** Absolute filesystem path to copy when present (e.g. /tmp/godo-backend.log). */
  file?: string;
  /** Docker container whose logs are captured as a fallback. */
  container?: string;
}

export const DEFAULT_LOG_SOURCES: LogSource[] = [
  { name: 'backend', file: '/tmp/godo-backend.log', container: 'godo-backend' },
  { name: 'frontend', file: '/tmp/godo-frontend.log', container: 'godo-frontend' },
];

export interface LogCaptureResult {
  name: string;
  path: string;
  captured: boolean;
  source: string;
  error?: string;
}

/** Absolute destination path for a captured server log. */
export function buildLogPath(artifactDir: string, name: string, stamp: string): string {
  return path.join(artifactDir, `${name}-${stamp}.log`);
}

function copyFile(source: string, dest: string): boolean {
  try {
    copyFileSync(source, dest);
    return true;
  } catch {
    return false;
  }
}

function readContainerLogs(container: string): Buffer | null {
  try {
    return execFileSync('docker', ['logs', '--tail', '1000', container], {
      stdio: ['ignore', 'pipe', 'pipe'],
      timeout: 30_000,
      maxBuffer: 64 * 1024 * 1024,
    });
  } catch {
    return null;
  }
}

/**
 * Capture a single log source into `dir`. Prefers a filesystem log file and
 * falls back to `docker logs` for the named container. Never throws.
 */
export function captureLogSource(
  source: LogSource,
  dir: string,
  stamp: string,
): LogCaptureResult {
  const outPath = buildLogPath(dir, source.name, stamp);

  if (source.file && existsSync(source.file) && copyFile(source.file, outPath)) {
    return { name: source.name, path: outPath, captured: true, source: source.file };
  }

  if (source.container) {
    const stdout = readContainerLogs(source.container);
    if (stdout !== null) {
      try {
        writeFileSync(outPath, stdout);
        return {
          name: source.name,
          path: outPath,
          captured: true,
          source: `docker logs ${source.container}`,
        };
      } catch {
        // fall through to the skipped result below
      }
    }
  }

  return {
    name: source.name,
    path: outPath,
    captured: false,
    source: '',
    error: 'no log source available (tried log file and docker container)',
  };
}

/**
 * Capture backend and frontend server logs into `artifactDir` (defaults to
 * `test-results/logs`). Returns one result per source.
 */
export function captureServerLogs(artifactDir?: string): LogCaptureResult[] {
  const dir = artifactDir || path.join(process.cwd(), 'test-results', 'logs');
  mkdirSync(dir, { recursive: true });
  const stamp = buildTimestamp();
  return DEFAULT_LOG_SOURCES.map((source) => captureLogSource(source, dir, stamp));
}
