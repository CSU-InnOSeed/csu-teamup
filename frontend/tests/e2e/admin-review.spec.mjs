import { PNG } from 'pngjs'
import { test, expect, button, link, password } from './fixture.mjs'

test('管理端审核邮件开关保存后刷新仍生效，普通审核员无权修改', async ({ app }) => {
  const path = '/policy/verification-mail'
  const before = await app.api('reviewer1', path)
  const change = { enabled: !before.enabled, version: before.version }
  await app.api('reviewer2', path, undefined, 'GET', 403)
  await app.api('reviewer2', path, change, 'PUT', 403)
  const page = await app.page('reviewer1')
  await page.goto('/admin/policy')
  const toggle = page.getByRole('switch', { name: '校园认证审核邮件' })
  await expect(toggle).toHaveAttribute('aria-checked', String(before.enabled))
  await toggle.click()
  await expect(toggle).toHaveAttribute('aria-checked', String(change.enabled))
  expect(await app.api('reviewer1', path)).toMatchObject({ enabled: change.enabled, version: before.version + 1 })
  await app.api('reviewer1', path, { enabled: before.enabled, version: before.version }, 'PUT', 409)
  await page.reload()
  await expect(toggle).toHaveAttribute('aria-checked', String(change.enabled))
})

test('校园认证从待审核切换到全部，刷新后仍显示已通过的申请', async ({ app }) => {
  const page = await app.page('reviewer1')
  await page.goto('/admin/verification-requests')
  const status = page.getByLabel('状态')
  const approved = page.getByRole('cell', { name: '已通过', exact: true }).first()
  await expect(status).toHaveValue('PENDING')
  await status.selectOption({ label: '全部' })
  await expect(approved).toBeVisible()
  await page.reload()
  await expect(status).toHaveValue('')
  await expect(approved).toBeVisible()
})

if (process.env.TEAMUP_E2E_SPLIT === '1') {
  test('旧学生站审核链接跳到独立后台，登录和刷新保留申请，退出后可返回学生站', async ({ app, baseURL }) => {
    const admin = 'http://127.0.0.1:' + Number(process.env.TEAMUP_E2E_ADMIN_PORT || 25932)
    const sample = new PNG({ width: 320, height: 240 })
    sample.data.fill(250)
    const image = await app.upload(7, PNG.sync.write(sample), 'VERIFICATION')
    const { id } = await app.api(7, '/verification-requests', {
      school_id: '3001', campus_id: '4001', name: '测试同学', student_no: 'SPLIT2026',
      consent_version: 'test', asset_ids: [image],
    })
    const path = '/admin/verification-requests/' + id + '?status=PENDING&offset=20'
    const page = await app.page()
    const studentRequests = []
    // Only the old bookmark gets the student SPA fallback. All assets, API calls and the
    // destination page use the actual preview servers and the isolated Go service.
    await page.route('**/*', async route => {
      const url = new URL(route.request().url())
      if (![baseURL, admin].includes(url.origin)) return route.abort()
      if (url.origin === baseURL && url.pathname.startsWith('/api/')) studentRequests.push(url.pathname)
      if (url.origin === baseURL && url.pathname + url.search === path)
        return route.fulfill({ response: await page.request.get('/') })
      return route.continue()
    })
    await page.goto(path + '#document')
    await expect(page).toHaveURL(admin + path + '#document')
    await page.getByLabel('管理员账号').fill('reviewer1')
    await page.getByLabel('密码').fill(password)
    await button(page, '登录后台').click()
    const heading = page.getByRole('heading', { name: '申请单 ' + id })
    await expect(heading).toBeVisible()
    await page.reload()
    await expect(heading).toBeVisible()
    await expect(page).toHaveURL(admin + path + '#document')
    expect(studentRequests).toEqual([])
    await button(page, '退出').click()
    await link(page, '返回学生端').click()
    await expect(page).toHaveURL(baseURL + '/')
    await expect(page.getByRole('navigation', { name: '主导航' })).toBeVisible()
  })
}
