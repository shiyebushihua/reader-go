import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './tests',
  testMatch: '**/*.spec.mjs',
  workers: 1,
  use: {
    channel: process.env.READER_BROWSER || undefined,
    viewport: { width: 375, height: 812 },
    hasTouch: true,
    isMobile: true,
    screenshot: 'only-on-failure',
  },
})
