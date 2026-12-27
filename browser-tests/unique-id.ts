import { randomUUID } from 'crypto';
import { test } from '@playwright/test';

/**
 * Id for data created by a test or a beforeAll hook, unique across projects, workers and runs.
 * Lowercase because the app lowercases tags.
 */
export function uniqueId(): string {
  const { project, workerIndex } = test.info();
  const projectName = project.name.toLowerCase().replace(/[^a-z0-9]+/g, '-');
  return `${projectName}-w${workerIndex}-${randomUUID().slice(0, 8)}`;
}
