import { FullResult, Reporter } from '@playwright/test';
import { dumpDatabaseState } from '../helpers/db-state';

/**
 * On a non-passing run, snapshot the development database so browser failures
 * can be reproduced. The dump is deliberately best-effort: reporting a failed
 * dump must not hide the underlying test failure.
 */
export default class DbStateReporter implements Reporter {
  onEnd(result: FullResult): void {
    if (result.status === 'passed') {
      return;
    }

    const dump = dumpDatabaseState();
    if (dump.skipped) {
      console.warn(`[db-state-reporter] database snapshot skipped: ${dump.error}`);
      return;
    }
    console.log(`[db-state-reporter] database snapshot written: ${dump.path}`);
  }
}
