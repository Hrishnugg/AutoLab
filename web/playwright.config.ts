import { defineConfig, devices } from '@playwright/test';

// E2E smoke tests for the operator UI. Runs against a live backend + frontend
// stack (postgres service, migrations, seed fixtures, backend on :8080,
// frontend on :5173). CI wires this up in .github/workflows/e2e.yml.
//
// Local usage (requires `make db-up && make migrate && make seed && make run`
// plus `make web-dev` in separate terminals):
//   cd web && npx playwright test
//
// Pass --ui to open the interactive runner.

const useSystemChrome = process.env.PLAYWRIGHT_USE_SYSTEM_CHROME === '1';

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  workers: process.env.CI ? 1 : undefined,
  reporter: process.env.CI ? [['github'], ['html', { open: 'never' }]] : 'list',
  timeout: 30_000,
  expect: { timeout: 10_000 },
  use: {
    baseURL: process.env.PLAYWRIGHT_BASE_URL ?? 'http://localhost:5173',
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
    video: useSystemChrome ? 'off' : 'retain-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      use: {
        ...devices['Desktop Chrome'],
        ...(useSystemChrome ? { channel: 'chrome' } : {}),
      },
    },
  ],
});
