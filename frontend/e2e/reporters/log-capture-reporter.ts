import { FullResult, Reporter } from '@playwright/test';
import { captureServerLogs } from '../helpers/logs';

/**
 * On a non-passing run, capture backend and frontend server logs so browser
 * failures can be reproduced. The capture is deliberately best-effort:
 * reporting a failed capture must not hide the underlying test failure.
 */
export default class LogCaptureReporter implements Reporter {
  onEnd(result: FullResult): void {
    if (result.status === 'passed') {
      return;
    }

    const captures = captureServerLogs();
    for (const capture of captures) {
      if (capture.captured) {
        console.log(`[log-capture-reporter] ${capture.name} log written: ${capture.path}`);
      } else {
        console.warn(`[log-capture-reporter] ${capture.name} log skipped: ${capture.error}`);
      }
    }
  }
}
