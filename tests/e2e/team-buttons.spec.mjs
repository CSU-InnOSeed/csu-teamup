import { test, expect, button, dialog, link } from './fixture.mjs'

// Keep both handlers installed when a second request is released before the first.
// Removing the last route can resume other pending requests in Chromium.
async function hold(page, url) {
  const gate = Promise.withResolvers()
  const started = Promise.withResolvers()
  await page.route(url, async (route) => {
    started.resolve()
    await gate.promise
    await route.continue()
  })
  return { started: started.promise, release: gate.resolve }
}

const refocus = (page) => page.evaluate(() => window.dispatchEvent(new Event('focus')))
async function setup(app, full = false) {
  const team = await app.publish({ join_mode: 'DIRECT', visibility: 'PUBLIC' })
  const path = '/recruitments/' + team.id
  if (full) await app.api(3, path + '/join', { version: 1 })
  const page = await app.page(2, true)
  await page.goto(path)
  await expect(button(page, full ? '加入候补' : '直接加入')).toBeVisible()
  return { page, path, team }
}

test('收藏和取消收藏丢失回执时，重试只核对原意，不反向写入', async ({ app }) => {
  const { page, path, team } = await setup(app)
  const star = button(page, '收藏')
  const methods = []
  const detail = '**/api/v1' + path
  await page.route('**/api/v1/me/favorites/' + team.id, async (route) => {
    methods.push(route.request().method())
    const result = await route.fetch()
    expect(result.ok()).toBeTruthy()
    await page.route(detail, (r) => r.abort(), { times: 1 })
    await route.abort()
  })
  for (const saved of [true, false]) {
    await star.focus()
    await page.keyboard.press('Enter')
    await expect(dialog(page)).toBeVisible()
    if (saved) {
      await button(page, '重试').click()
    } else {
      await refocus(page)
    }
    await expect(dialog(page)).toHaveCount(0)
    await expect(star).toHaveAttribute('aria-pressed', String(saved))
    await expect(star).toBeFocused()
    expect((await app.api(2, path)).favorited).toBe(saved)
  }
  expect(methods).toEqual(['PUT', 'DELETE'])
})

test('刷新失败保留留言，提交期间锁定输入，成功后不重复开放报名', async ({ app }) => {
  const { page, path } = await setup(app)
  const detail = '**/api/v1' + path
  await button(page, '直接加入').click()
  const message = dialog(page).locator('textarea')
  const submit = button(page, '确认加入')
  await message.fill('可以带足球')
  await expect(submit).toBeEnabled()
  await page.route(detail, (r) => r.fulfill({ status: 503, json: {} }), { times: 1 })
  await refocus(page)
  await expect(dialog(page).getByText(/已保留留言/)).toBeVisible()
  await expect(submit).toBeDisabled()
  await button(dialog(page), '重试').click()
  await expect(submit).toBeEnabled()
  await expect(message).toHaveValue('可以带足球')
  const joining = await hold(page, detail + '/join')
  const refreshing = await hold(page, detail)
  await submit.click()
  await joining.started
  await expect(message).toBeDisabled()
  await expect(button(page, '关闭')).toBeDisabled()
  joining.release()
  await refreshing.started
  await expect(button(page, '直接加入')).toHaveCount(0)
  await expect(button(page, '申请加入')).toHaveCount(0)
  await expect(button(page, '核对中…')).toBeDisabled()
  refreshing.release()
  await expect(link(page, '成员名单')).toBeVisible()
  await expect(dialog(page)).toHaveCount(0)
})

test('慢私聊不抢候补，窄屏等待时按钮不移位，关闭后键盘焦点回到入口', async ({ app }) => {
  const { page, path } = await setup(app, true)
  await page.setViewportSize({ width: 304, height: 680 })
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect(button(page, '私聊发起人')).toBeVisible()
  await expect(page.getByText('有空位时直接加入')).toBeVisible()
  const chat = await hold(page, '**' + path + '/conversations')
  const settings = await hold(page, '**/me/notification-preferences')
  const wait = button(page, '加入候补')
  const height = (await wait.boundingBox()).height
  await button(page, '私聊发起人').click()
  await chat.started
  await expect(button(page, '正在打开私聊')).toBeDisabled()
  expect((await wait.boundingBox()).height).toBe(height)
  await wait.focus()
  await page.keyboard.press('Enter')
  await settings.started
  const confirm = button(page, '确认登记候补')
  await expect(confirm).toBeVisible()
  const top = (await confirm.boundingBox()).y
  settings.release()
  await expect(dialog(page).getByRole('checkbox')).toBeEnabled()
  expect((await confirm.boundingBox()).y).toBeCloseTo(top, 0)
  chat.release()
  await expect(page.locator('.join-actions > button[aria-busy]')).toHaveAttribute('aria-busy', 'false')
  await expect(confirm).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(wait).toBeFocused()
  await expect(page).toHaveURL(new RegExp(path + '$'))
})

test('私聊失败就近重试，生成海报时标识进行中的操作', async ({ app }) => {
  const { page, path } = await setup(app)
  await page.route('**' + path + '/conversations', (r) => r.fulfill({ status: 503, json: {} }))
  await button(page, '私聊发起人').click()
  await expect(button(page, '重试')).toBeInViewport()
  await button(page, '分享').click()
  await expect(button(page, '生成海报')).toBeVisible()
  const poster = await hold(page, '**' + path + '/share')
  await button(page, '生成海报').click()
  await poster.started
  await expect(button(page, '生成中…')).toHaveAttribute('aria-busy', 'true')
  await expect(button(page, '复制链接')).toBeDisabled()
  poster.release()
  await expect(link(page, '下载 PNG')).toBeVisible()
})
