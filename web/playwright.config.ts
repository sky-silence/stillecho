import { defineConfig } from '@playwright/test';
import { existsSync } from 'node:fs';

export default defineConfig({
  testDir: './tests',
  timeout: 180_000,
  expect: { timeout: 20_000 },
  workers: 1,
  fullyParallel: false,
  reporter: [['list']],
  use: {
    channel: process.env.PLAYWRIGHT_CHANNEL
      || (existsSync('/Applications/Google Chrome.app') ? 'chrome' : undefined),
    viewport: { width: 1280, height: 900 },
    launchOptions: {
      args: [
        '--use-angle=swiftshader', '--enable-webgl',
        '--ignore-gpu-blocklist', '--enable-unsafe-swiftshader',
      ],
    },
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
});
