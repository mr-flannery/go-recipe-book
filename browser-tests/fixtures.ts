import type { APIRequestContext, Browser, Page, PlaywrightWorkerArgs, WorkerInfo } from '@playwright/test';
import { logIn } from './api';
import { test as base } from './diagnostics';
import { TEST_USERS } from './test-users';

type TestUser = (typeof TEST_USERS)[keyof typeof TEST_USERS];

type WorkerFixtures = {
  /** Logged-in HTTP clients, for creating test data without a browser. */
  user1Api: APIRequestContext;
  user2Api: APIRequestContext;
};

type TestFixtures = {
  user1Page: Page;
  user2Page: Page;
};

async function provideApi(
  user: TestUser,
  { playwright }: Pick<PlaywrightWorkerArgs, 'playwright'>,
  use: (api: APIRequestContext) => Promise<void>,
  workerInfo: WorkerInfo,
) {
  const api = await playwright.request.newContext({ baseURL: workerInfo.project.use.baseURL });
  await logIn(api, user);
  await use(api);
  await api.dispose();
}

async function providePage(browser: Browser, api: APIRequestContext, use: (page: Page) => Promise<void>) {
  const context = await browser.newContext({ storageState: await api.storageState() });
  await use(await context.newPage());
  await context.close();
}

export const test = base.extend<TestFixtures, WorkerFixtures>({
  user1Api: [
    async ({ playwright }, use, workerInfo) => provideApi(TEST_USERS.approved1, { playwright }, use, workerInfo),
    { scope: 'worker' },
  ],
  user2Api: [
    async ({ playwright }, use, workerInfo) => provideApi(TEST_USERS.approved2, { playwright }, use, workerInfo),
    { scope: 'worker' },
  ],
  user1Page: async ({ browser, user1Api }, use) => providePage(browser, user1Api, use),
  user2Page: async ({ browser, user2Api }, use) => providePage(browser, user2Api, use),
});

export { expect } from '@playwright/test';
