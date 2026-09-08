import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'fs';
import { tmpdir } from 'os';
import path from 'path';
import { describe, expect, it } from 'vitest';
import { buildDumpPath, buildTimestamp } from '../../e2e/helpers/db-state';
import { buildLogPath, captureLogSource, DEFAULT_LOG_SOURCES } from '../../e2e/helpers/logs';
import playwrightConfig from '../../playwright.config';

describe('failure-artifact preservation', () => {
  it('builds a path-safe timestamp with no path separators or dots', () => {
    const stamp = buildTimestamp(new Date('2026-09-06T11:21:16.566Z'));
    expect(stamp).toBe('2026-09-06T11-21-16-566Z');
    expect(stamp).not.toMatch(/[/\\:. ]/);
  });

  it('writes database snapshots under the artifact directory with a .sql suffix', () => {
    const dumpPath = buildDumpPath('/tmp/e2e-artifacts/db-state', 'stamp');
    expect(dumpPath).toBe('/tmp/e2e-artifacts/db-state/godo-db-stamp.sql');
  });

  it('configures Playwright to retain screenshots, video, and traces on failure', () => {
    const use = (playwrightConfig as any).use;
    expect(use.screenshot).toBe('only-on-failure');
    expect(use.video).toBe('retain-on-failure');
    expect(use.trace).toBe('retain-on-failure');
  });

  it('registers the database-state snapshot reporter and never opens the HTML report', () => {
    const reporters = (playwrightConfig as any).reporter;
    expect(reporters).toBeDefined();
    expect(JSON.stringify(reporters)).toContain('db-state-reporter.ts');
    expect(JSON.stringify(reporters)).toContain('"open":"never"');
  });

  it('builds a server-log path under the artifact directory with a .log suffix', () => {
    const logPath = buildLogPath('/tmp/e2e-artifacts/logs', 'backend', 'stamp');
    expect(logPath).toBe('/tmp/e2e-artifacts/logs/backend-stamp.log');
  });

  it('declares backend and frontend server-log sources', () => {
    const names = DEFAULT_LOG_SOURCES.map((source) => source.name);
    expect(names).toContain('backend');
    expect(names).toContain('frontend');
  });

  it('captures an existing server-log file into the artifact directory', () => {
    const dir = mkdtempSync(path.join(tmpdir(), 'godo-log-'));
    const source = path.join(dir, 'backend.log');
    writeFileSync(source, 'log line\n');

    const result = captureLogSource({ name: 'backend', file: source }, dir, 'stamp');

    expect(result.captured).toBe(true);
    expect(result.source).toBe(source);
    expect(readFileSync(result.path, 'utf8')).toBe('log line\n');

    rmSync(dir, { recursive: true, force: true });
  });

  it('skips gracefully when no server-log source is available', () => {
    const dir = mkdtempSync(path.join(tmpdir(), 'godo-log-'));
    const missing = path.join(dir, 'missing.log');

    const result = captureLogSource({ name: 'backend', file: missing }, dir, 'stamp');

    expect(result.captured).toBe(false);
    expect(result.error).toBeDefined();

    rmSync(dir, { recursive: true, force: true });
  });

  it('registers the server-log capture reporter', () => {
    const reporters = (playwrightConfig as any).reporter;
    expect(reporters).toBeDefined();
    expect(JSON.stringify(reporters)).toContain('log-capture-reporter.ts');
  });
});
