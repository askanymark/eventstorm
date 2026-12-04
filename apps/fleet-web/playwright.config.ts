import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
  testDir: './tests',
  testMatch: '*.e2e.ts',
  timeout: 75_000,
  expect: { timeout: 12_000 },
  use: {
    ...devices['Desktop Chrome'],
    baseURL: process.env.FLEET_WEB_URL ?? 'http://127.0.0.1:18084',
    launchOptions: { args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader'] },
    trace: 'retain-on-failure',
  },
});
