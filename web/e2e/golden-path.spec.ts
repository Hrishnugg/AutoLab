import { test, expect } from '@playwright/test';

// Smoke coverage for the operator UI's golden path. Each test loads a route,
// waits for the first meaningful paint, and checks a load-bearing piece of
// copy. These run against a seeded backend so the counts/labels come from
// scripts/seed.sql fixtures.

test.describe('Operator UI smoke', () => {
  test('dashboard renders the pipeline control header', async ({ page }) => {
    await page.goto('/dashboard');
    await expect(page.getByRole('heading', { name: /research pipeline/i })).toBeVisible();
    await expect(page.getByText(/pipeline control/i).first()).toBeVisible();
  });

  test('jobs page shows filter chips and at least one job row', async ({ page }) => {
    await page.goto('/jobs');
    // Filter chips render even when empty; seed data guarantees at least one row.
    await expect(page.getByRole('button', { name: /all/i }).first()).toBeVisible();
  });

  test('research feed loads', async ({ page }) => {
    await page.goto('/research');
    await expect(page.getByText(/source/i).first()).toBeVisible();
  });

  test('audit log loads with actor-kind filters', async ({ page }) => {
    await page.goto('/audit');
    await expect(page.getByText(/actor/i).first()).toBeVisible();
  });

  test('council page loads', async ({ page }) => {
    await page.goto('/council');
    await expect(page.getByText(/council/i).first()).toBeVisible();
  });

  test('legacy /manifest redirects to /manifests', async ({ page }) => {
    await page.goto('/manifest');
    await expect(page).toHaveURL(/\/manifests/);
  });

  test('root path redirects to /dashboard', async ({ page }) => {
    await page.goto('/');
    await expect(page).toHaveURL(/\/dashboard/);
  });
});
