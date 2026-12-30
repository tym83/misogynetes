import { defineConfig } from '@playwright/test';

// LAB_URL tests a lab that is already served somewhere, such as in a cluster.
const url = process.env.LAB_URL ?? 'http://127.0.0.1:8099/';

export default defineConfig({
  testDir: '.',
  workers: 1,
  timeout: 90_000,
  expect: { timeout: 30_000 },
  reporter: 'list',
  use: { baseURL: url, viewport: { width: 1280, height: 900 } },
  webServer: process.env.LAB_URL ? undefined : { command: 'node serve.js', url },
});
