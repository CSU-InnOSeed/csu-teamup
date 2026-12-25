import { PNG } from 'pngjs'
import { test, expect, button, link, password, checkView } from './fixture.mjs'

const day = offset => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' })
  .format(new Date(Date.now() + offset * 86400000))
const endOfDay = date => new Date(date + 'T23:59:59+08:00').toISOString()

async function application(app) {
  const image = new PNG({ width: 320, height: 240 })
  image.data.fill(240)
  const asset = await app.upload(7, PNG.sync.write(image), 'VERIFICATION')
  return {
    school_id: '3001', campus_id: '4001', name: '测试同学', student_no: 'CARD2026',
    consent_version: 'test', asset_ids: [asset],
  }
}

test('证件到期日期不能早于北京时间今天，日期可以留空', async ({ app }) => {
  const student = await app.page(7, true, 'America/Los_Angeles')
  await student.goto('/me/verification')
  await button(student, '填写认证申请').click()
  const expiry = student.getByLabel('证件到期日期（选填）', { exact: true })
  await expect(expiry).toHaveAttribute('min', day(0))
  await expect(student.getByText(/请勿填写发证日期/)).toBeVisible()
  await checkView(student, 'student-card-expiry', student.locator('.field').filter({ has: expiry }))
  await button(student, '打开日历').click()
  await expect(button(student, day(0))).toBeEnabled()
  if (day(0).slice(0, 7) !== day(-1).slice(0, 7)) await button(student, '上个月').click()
  await expect(button(student, day(-1))).toBeDisabled()
  await student.keyboard.press('Escape')
  await expect(student.getByRole('dialog', { name: '证件到期日期（选填）' })).toBeHidden()
  await expiry.fill(day(-1))
  expect(await expiry.evaluate(input => input.validity.rangeUnderflow)).toBe(true)
  await expiry.fill(day(0))
  expect(await expiry.evaluate(input => input.validity.valid)).toBe(true)
  await expiry.clear()
  expect(await expiry.evaluate(input => input.validity.valid)).toBe(true)
  const input = await application(app)
  const err = await app.api(7, '/verification-requests', {
    ...input, card_expires_at: endOfDay(day(-1)),
  }, 'POST', 422)
  expect(err.code).toBe('verification_card_expired')
  await app.api(7, '/verification-requests', input, 'POST', 201)
})

test('同一北京时间日期不能重复更正，写入审核记录失败时整体回滚', async ({ app }) => {
  const date = day(7)
  const { id, version } = await app.api(7, '/verification-requests', {
    ...(await application(app)), card_expires_at: endOfDay(date),
  })
  const path = '/verification-requests/' + id
  const approve = (expiry, expected) => app.api('reviewer1', path + '/approve', {
    version, reason: '已核对证件', corrected_card_expires_at: expiry,
  }, 'POST', expected)
  const err = await approve(date + 'T01:00:00+08:00', 422)
  expect(err.code).toBe('unchanged_card_expiry')

  // Each test owns a disposable database. Fail the last audit write after the correction.
  await app.rows("ALTER TABLE audits ADD CONSTRAINT test_approval_failure CHECK (action <> 'verification_APPROVED')")
  await approve(endOfDay(day(14)), 503)
  const result = await app.api(7, '/me/verification')
  expect(result.verified).toBe(false)
  expect(result.requests[0]).toMatchObject({ status: 'PENDING', version })
  expect(Date.parse(result.requests[0].card_expires_at)).toBe(Date.parse(endOfDay(date)))
  expect(await app.rows("SELECT id FROM audits WHERE object_id=$1 AND action='verification_card_expiry_corrected'", [id])).toHaveLength(0)
})

for (const clear of [false, true]) {
  test('历史申请可在通过审核时' + (clear ? '清空' : '更正') + '过期的证件日期，并保留审计记录', async ({ app }) => {
    const { id, version } = await app.api(7, '/verification-requests', await application(app))
    const path = '/verification-requests/' + id
    // Simulate a pending application received before submission validation was added.
    const old = day(-10)
    const corrected = day(7)
    await app.rows('UPDATE verifications SET card_expires_at=$1 WHERE id=$2', [endOfDay(old), id])
    const reason = '已核对材料，原值为发证日期'
    const correction = { version, reason, clear_card_expiry: true }
    const approve = (data, status) => app.api('reviewer1', path + '/approve', data, 'POST', status)
    expect((await approve({ version, valid_until: endOfDay(day(30)) }, 422)).code).toBe('verification_card_expired')
    await approve({ ...correction, version: version + 1 }, 409)
    await approve({ ...correction, reason: '   ' }, 422)
    await approve({ ...correction, corrected_card_expires_at: endOfDay(corrected) }, 422)
    await approve({ version, reason, corrected_card_expires_at: endOfDay(day(-1)) }, 422)
    await approve({ ...correction, valid_until: endOfDay(day(-1)) }, 422)
    await app.api('reviewer1', path + '/reject', correction, 'POST', 422)
    await app.api(7, path + '/withdraw', correction, 'POST', 422)
    const audits = () => app.rows("SELECT reason FROM audits WHERE object_id=$1 AND action='verification_card_expiry_corrected'", [id])
    expect(await audits()).toHaveLength(0)
    const admin = await app.page('reviewer2', clear, 'America/Los_Angeles')
    await admin.goto('/admin' + path)
    await expect(admin.getByText(new RegExp(old + '.*已过期'))).toBeVisible()
    await button(admin, '通过审核').click()
    const modal = admin.getByRole('dialog')
    await expect(button(modal, '确认提交')).toBeDisabled()
    if (!clear) await checkView(admin, 'expired-card', modal)
    await modal.getByRole('radio', { name: clear ? '清空日期' : '更正日期' }).check()
    if (!clear) {
      const field = modal.getByLabel('更正后的证件到期日期')
      await expect(field).toHaveAttribute('min', day(0))
      await field.fill(corrected)
    }
    await modal.locator('[name=valid_until]').fill(day(30))
    await modal.locator('[name=reason]').fill(reason)
    await checkView(admin, clear ? 'clear-card-expiry' : 'correct-card-expiry', modal)
    await button(modal, clear ? '清空日期并通过' : '更正并通过').click()
    await expect(button(admin, '撤销用户认证')).toBeVisible()
    const result = await app.api(7, '/me/verification')
    expect(result.requests[0]).toMatchObject({ status: 'APPROVED', version: version + 1 })
    if (clear) expect(result.requests[0].card_expires_at).toBeUndefined()
    else expect(Date.parse(result.requests[0].card_expires_at)).toBe(Date.parse(endOfDay(corrected)))
    expect(Date.parse(result.identity.valid_until)).toBe(Date.parse(endOfDay(clear ? day(30) : corrected)))
    const rows = await audits()
    expect(rows).toHaveLength(1)
    expect(rows[0].reason).toContain(old)
    expect(rows[0].reason).toContain(clear ? '未填写' : corrected)
    expect(rows[0].reason).toContain(reason)
    await approve(correction, 409)
    expect(await audits()).toHaveLength(1)
    const student = await app.page(7, true)
    await student.goto('/me/verification')
    await button(student, '查看').click()
    await expect(student.getByRole('dialog')).toContainText('证件到期日期 ' + (clear ? '未填写' : corrected))
  })
}

test('管理端审核邮件开关保存后刷新仍生效，普通审核员无权修改', async ({ app }) => {
  const path = '/policy/verification-mail'
  const before = await app.api('reviewer1', path)
  const change = { enabled: !before.enabled, version: before.version }
  await app.api('reviewer2', path, undefined, 'GET', 403)
  await app.api('reviewer2', path, change, 'PUT', 403)
  expect(before.qq_enabled).toBe(false)
  expect(before.qq_configured).toBe(false)
  const bind = '/policy/verification-qq/bind'
  await app.api('reviewer2', bind, { version: before.version }, 'POST', 403)
  await app.api('reviewer2', '/policy/verification-qq/activate', { version: before.version, code: 'ABCDEF' }, 'POST', 403)
  await app.api('reviewer1', bind, { version: before.version }, 'POST', 422)
  const page = await app.page('reviewer1')
  await page.goto('/admin/policy')
  const toggle = page.getByRole('switch', { name: '校园认证审核邮件' })
  await expect(page.getByRole('heading', { name: 'QQ 群提醒' })).toBeVisible()
  await expect(page.getByRole('button', { name: '开始绑定 QQ 群' })).toHaveCount(0)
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
