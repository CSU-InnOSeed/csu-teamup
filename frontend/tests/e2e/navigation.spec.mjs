import { test, expect } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.route('**/api/v1/**', route => route.fulfill({ status: 401, json: {} }))
})

test('从帮助页进入登录后，返回保留原地址且不会新增历史记录', async ({ page }) => {
  const source = '/me/help?source=inbox#faq'
  await page.goto(source)
  await page.getByRole('button', { name: '提反馈' }).click()
  await page.getByRole('link', { name: '登录后反馈' }).click()
  await expect(page).toHaveURL(/\/login\?/)
  await page.reload()
  await page.getByLabel('返回', { exact: true }).click()
  await expect(page).toHaveURL(source)
  await page.goForward()
  await expect(page).toHaveURL(/\/login\?/)
})

test('直接打开帮助页时返回我的，浏览器后退不会再次进入帮助页', async ({ page }) => {
  await page.goto('/login')
  await page.goto('/me/help')
  await page.getByLabel('返回', { exact: true }).click()
  await expect(page).toHaveURL('/me')
  await page.goBack()
  await expect(page).toHaveURL('/login')
})
