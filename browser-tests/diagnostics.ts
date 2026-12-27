import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { test as base, type BrowserContext, type Request } from '@playwright/test';

const SLOW_REQUEST_MS = 1000;
// Fonts and CDN scripts are fetched on every page; only the ones that actually cost time are worth a line.
const THIRD_PARTY_NOTABLE_MS = 200;
const MAX_BODY_CHARS = 300;
const STATIC_ASSET = /\.(css|js|png|jpe?g|svg|ico|woff2?|webmanifest)(\?|$)/;

type DiagnosticEvent = { at: number; text: string };

type DiagnosticsWorkerFixtures = {
  browserEventLog: DiagnosticEvent[];
};

type DiagnosticsTestFixtures = {
  failureDiagnostics: void;
};

function redact(body: string): string {
  return body.replace(/(password[^=&]*=)[^&]*/gi, '$1<redacted>').slice(0, MAX_BODY_CHARS);
}

function describeRequest(request: Request, baseURL: string | undefined): string {
  const url = baseURL && request.url().startsWith(baseURL) ? request.url().slice(baseURL.length) : request.url();
  const body = request.postData();
  return `${request.method()} ${url}${body ? ` body=${redact(body)}` : ''}`;
}

function watchContext(context: BrowserContext, log: DiagnosticEvent[], baseURL: string | undefined) {
  const record = (text: string) => log.push({ at: Date.now(), text });

  context.on('console', message => {
    if (message.type() === 'error' || message.type() === 'warning') {
      record(`console.${message.type()} ${message.text()}`);
    }
  });
  context.on('weberror', webError => record(`uncaught ${webError.error().message}`));
  context.on('requestfailed', request => {
    record(`request-failed ${describeRequest(request, baseURL)} (${request.failure()?.errorText ?? 'unknown'})`);
  });
  context.on('requestfinished', async request => {
    const response = await request.response().catch(() => null);
    const status = response?.status() ?? 0;
    const duration = Math.round(request.timing().responseEnd);
    const isThirdParty = !!baseURL && !request.url().startsWith(baseURL);
    const isInteresting = isThirdParty
      ? status >= 400 || duration >= THIRD_PARTY_NOTABLE_MS
      : status >= 400 ||
        duration >= SLOW_REQUEST_MS ||
        request.method() !== 'GET' ||
        !STATIC_ASSET.test(request.url());
    if (isInteresting) {
      const flags = [status >= 400 ? 'ERROR' : '', duration >= SLOW_REQUEST_MS ? 'SLOW' : ''].filter(Boolean).join(' ');
      record(`${status} ${duration}ms ${describeRequest(request, baseURL)}${flags ? ` [${flags}]` : ''}`);
    }
  });
}

function formatTimeline(events: DiagnosticEvent[], origin: number): string[] {
  return events.map(event => `${String(event.at - origin).padStart(7)}  ${event.text}`);
}

/**
 * Records a timeline of browser-side events (requests with status and duration, failed or
 * cancelled requests, console errors, uncaught exceptions) for every context a worker creates,
 * including ones created in beforeAll hooks and custom fixtures. When a test does not end with
 * its expected status, the timeline since the previous test finished is attached to the report
 * together with a snapshot of machine load. If a beforeAll hook fails, no test fixture runs, so
 * the timeline is written to <outputDir>/unclaimed-diagnostics/ instead.
 */
export const test = base.extend<DiagnosticsTestFixtures, DiagnosticsWorkerFixtures>({
  browserEventLog: [
    async ({ browser }, use, workerInfo) => {
      const log: DiagnosticEvent[] = [];
      const baseURL = workerInfo.project.use.baseURL;
      const originalNewContext = browser.newContext.bind(browser);
      browser.newContext = async options => {
        const context = await originalNewContext(options);
        watchContext(context, log, baseURL);
        return context;
      };
      await use(log);
      browser.newContext = originalNewContext;

      // Events no test claimed: a beforeAll hook failed before any test fixture was set up.
      if (log.length > 0) {
        const file = path.join(
          workerInfo.project.outputDir,
          'unclaimed-diagnostics',
          `${workerInfo.project.name}-worker${workerInfo.workerIndex}.txt`.replace(/\s+/g, '-'),
        );
        fs.mkdirSync(path.dirname(file), { recursive: true });
        fs.writeFileSync(file, formatTimeline(log, log[0].at).join('\n'));
      }
    },
    { scope: 'worker', auto: true },
  ],

  failureDiagnostics: [
    async ({ browserEventLog }, use, testInfo) => {
      const testStart = Date.now();
      const loadAtStart = os.loadavg()[0];
      await use();

      const events = browserEventLog.splice(0);
      if (testInfo.status === testInfo.expectedStatus) {
        return;
      }

      const header = [
        `test: ${testInfo.titlePath.join(' > ')}`,
        `project: ${testInfo.project.name}, worker: ${testInfo.workerIndex}, parallel slot: ${testInfo.parallelIndex}, retry: ${testInfo.retry}`,
        `status: ${testInfo.status} (expected ${testInfo.expectedStatus}), duration: ${testInfo.duration}ms, timeout: ${testInfo.timeout}ms`,
        `workers: ${testInfo.config.workers}, cpus: ${os.cpus().length}`,
        `load average (1m): ${loadAtStart.toFixed(2)} at start, ${os.loadavg()[0].toFixed(2)} at end`,
        `free memory: ${Math.round(os.freemem() / 1024 / 1024)} MB of ${Math.round(os.totalmem() / 1024 / 1024)} MB`,
        '',
        'Timeline (ms relative to test start; negative = beforeAll hooks or fixture setup):',
      ];
      await testInfo.attach('diagnostics', {
        body: [...header, ...formatTimeline(events, testStart)].join('\n'),
        contentType: 'text/plain',
      });
    },
    { auto: true },
  ],
});
