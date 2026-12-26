import { defineConfig } from '@playwright/test'

const port = Number(process.env.TEAMUP_E2E_PORT || 25931)
const baseURL = 'http://127.0.0.1:' + port
const adminDir = process.env.TEAMUP_ADMIN_DIR
const adminPort = Number(process.env.TEAMUP_E2E_ADMIN_PORT || 25932)
const adminSite = 'http://127.0.0.1:' + adminPort
const api = '127.0.0.1:' + Number(process.env.TEAMUP_E2E_API_PORT || 28910)
process.env.TEAMUP_E2E_API = api
process.env.TEAMUP_E2E_SITE = baseURL
export default defineConfig({
  testDir: './tests/e2e',
  forbidOnly: !!process.env.CI,
  globalSetup: './tests/e2e/setup.mjs',
  workers: 1,
  timeout: 90000,
  expect: { timeout: 8000 },
  reporter: 'list',
  outputDir: process.env.TEAMUP_E2E_OUTPUT || 'test-results',
  use: {
    actionTimeout: 10000,
    baseURL,
    timezoneId: 'Asia/Shanghai',
    locale: 'zh-CN',
    launchOptions: { executablePath: process.env.TEAMUP_CHROME || undefined },
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
  },
  webServer: [
    {
      command: 'npm run preview -- --config tests/e2e/preview.mjs --host 127.0.0.1 --port ' + port + ' --strictPort',
      url: baseURL,
      env: { TEAMUP_BACKEND: 'http://' + api, TEAMUP_ADMIN_SITE: adminDir ? adminSite : '' },
    },
    ...(adminDir ? [{
      cwd: adminDir,
      command: 'npm run preview -- --host 127.0.0.1 --port ' + adminPort + ' --strictPort',
      url: adminSite + '/admin/',
      env: { TEAMUP_BACKEND: 'http://' + api },
    }] : []),
  ],
})
