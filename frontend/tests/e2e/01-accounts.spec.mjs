import { test, expect, button, link, dialog, password, checkView } from './fixture.mjs'

test('仅注册可选填昵称，切回登录后不提交昵称或占用改名次数', async ({ app }) => {
  const page = await app.page(null, true)
  await page.goto('/login')
  const nickname = page.getByPlaceholder('留空即默认与用户名相同')
  await expect(page.getByPlaceholder('用户名或邮箱')).toHaveAccessibleDescription(/登录凭证.*不能与他人相同.*不可自行修改/)
  await expect(page.getByLabel(/昵称/)).toHaveCount(0)
  await expect(page.locator('#nickname-help')).toHaveCount(0)
  await checkView(page, 'login-help')
  await button(page, '注册').click()
  await expect(nickname).toBeVisible()
  await expect(nickname).toHaveAccessibleDescription(/展示给他人.*可以与他人相同.*每周仅可修改一次.*留空则使用用户名/)
  await checkView(page, 'register-help')
  await nickname.fill('注册时的昵称')
  await page.locator('.segments').getByText('登录', { exact: true }).click()
  await expect(nickname).toHaveCount(0)
  const original = await app.row('SELECT nickname, nickname_next_at FROM users WHERE id=102')
  const [request] = await Promise.all([
    page.waitForRequest(req => req.method() === 'POST' && new URL(req.url()).pathname.endsWith('/auth/login')),
    login(page, password),
  ])
  expect(Object.hasOwn(request.postDataJSON(), 'nickname')).toBe(false)
  expect(await app.row('SELECT nickname, nickname_next_at FROM users WHERE id=102')).toEqual(original)
})

for (const nickname of ['', '小麓同学']) {
  test(nickname ? '注册时保存自选昵称' : '注册时昵称留空则使用用户名', async ({ app }) => {
    const page = await app.page(null, true)
    const username = 'campusnew'
    const email = username + '@example.test'
    await page.goto('/login')
    await button(page, '注册').click()
    await page.locator('input[type=email]').fill(email)
    await button(page, '获取验证码').click()
    await expect.poll(async () => (await app.mail()).proofs[email]).toBeTruthy()
    await page.locator('[autocomplete=one-time-code]').fill((await app.mail()).proofs[email])
    await page.locator('[autocomplete=username]').fill(username)
    if (nickname) await page.getByLabel('昵称（选填）').fill(nickname)
    for (const field of await page.locator('[autocomplete=new-password]').all()) await field.fill(password)
    await page.locator('input[type=checkbox]').check()
    await button(page, '注册并登录').click()
    await expect(page).not.toHaveURL(/\/login/)
    expect(await app.row('SELECT nickname FROM users WHERE username=$1', [username])).toEqual({
      nickname: nickname || username,
    })
  })
}

async function fillReset(app, page) {
  await button(page, '忘记密码').click()
  await expect(dialog(page).locator('input[type=email]')).toBeVisible()
  if (page.viewportSize().width < 500) await checkView(page, '01-reset')
  const form = dialog(page)
  const email = 'student2@example.test'
  await form.locator('input[type=email]').fill(email)
  await button(form, '获取验证码').click()
  await expect(form.getByText(/若该邮箱可用于找回/)).toBeVisible()
  const code = (await app.mail()).proofs[email]
  expect(code).toMatch(/^\d{6}$/)
  await form.locator('[autocomplete=one-time-code]').fill(code)
  await form.locator('[autocomplete=new-password]').first().fill('Changed-2026')
  await form.locator('[autocomplete=new-password]').last().fill('different')
  await expect(form.getByText('两次输入的密码不一致')).toBeVisible()
  await form.locator('[autocomplete=new-password]').last().fill('Changed-2026')
  return form
}

async function login(page, pass) {
  await page.getByPlaceholder('用户名或邮箱').fill('student2')
  await page.locator('[autocomplete=current-password]').fill(pass)
  await page
    .locator('form')
    .filter({ has: page.getByPlaceholder('用户名或邮箱') })
    .locator('button.primary')
    .click()
  await expect(page).not.toHaveURL(/\/login/)
}

test('01 找回后回到原招募，退出其他设备和主动改密', async ({ app }) => {
  const team = await app.publish({ visibility: 'PUBLIC' })
  const path = '/recruitments/' + team.id
  await app.api(2, path + '/applications', { message: '我是后卫', version: 1 })
  const page = await app.page(null, true)
  const second = await app.page(2)
  await page.goto(path)
  await link(page, '登录后加入').click()
  const form = await fillReset(app, page)
  await button(form, '重设密码').click()
  await expect(page.getByText(/密码已更新/)).toBeVisible()
  await login(page, 'Changed-2026')
  await expect(page).toHaveURL(new RegExp(path))
  await expect(page.getByText(/申请待审核/)).toBeVisible()
  expect((await app.row('select user_id from applications')).user_id).toBe('102')
  await second.goto('/me/settings')
  await login(second, 'Changed-2026')
  await page.goto('/me/settings')
  page.once('dialog', (d) => d.accept())
  await button(page, '退出其他设备').click()
  await expect(page.getByText(/其他设备已退出/)).toBeVisible()
  await page.reload()
  await expect(button(page, '修改密码')).toBeVisible()
  await second.reload()
  await expect(second).toHaveURL(/\/login/)
  await login(second, 'Changed-2026')
  await button(page, '修改密码').click()
  const change = dialog(page)
  await change.locator('[autocomplete=current-password]').fill(password)
  for (const input of await change.locator('[autocomplete=new-password]').all())
    await input.fill('Final-key-2026')
  await button(change, '确认修改').click()
  await expect(change.getByText(/当前密码不正确/)).toBeVisible()
  await change.locator('[autocomplete=current-password]').fill('Changed-2026')
  await button(change, '确认修改').click()
  await expect(page).toHaveURL(/login/)
  await second.reload()
  await expect(second).toHaveURL(/login/)
  await app.jobs()
  await app.jobs()
  const messages = (await app.mail()).notices
  expect(messages.filter((m) => m.to === 'student2@example.test')).toHaveLength(2)
  expect(JSON.stringify(messages)).not.toContain('Changed-2026')
  await login(page, 'Final-key-2026')
  expect(await app.rows('select user_id from identities where user_id=102')).toHaveLength(1)
  expect((await app.api('reviewer1', '/stats/weekly')).recovery).toMatchObject({ sample: 1, success: 1 })
})
test('01 失效验证码不能重置原账号', async ({ app }) => {
  const page = await app.page()
  await page.goto('/login')
  const form = await fillReset(app, page)
  await app.control('expire-reset')
  await button(form, '重设密码').click()
  await expect(form.getByText(/验证码.*(失效|过期|不正确)/)).toBeVisible()
  await button(form, '关闭').click()
  await expect(form).toHaveCount(0)
  await login(page, password)
  await app.jobs()
  expect((await app.mail()).notices).toHaveLength(0)
})

for (const queryStatus of [false, true]) {
  test(queryStatus ? '邮箱查询受限账号申诉进度' : '邮箱提交受限账号申诉', async ({ app }) => {
    await app.rows("UPDATE users SET status='DISABLED' WHERE id=102")
    if (queryStatus) {
      await app.rows(`INSERT INTO appeals (id,user_id,type,object_id,message,status,created_at)
        VALUES (901,102,'ACCOUNT',102,'请协助核查账号受限的原因','OPEN',now())`)
    }
    const page = await app.page(null, true)
    const email = 'student2@example.test'
    await page.goto('/account-appeal')
    await page.locator('input[type=email]').fill(email)
    await expect(page.getByText(/手机号|短信验证码/)).toHaveCount(0)
    await button(page, '获取验证码').click()
    await expect(page.getByText(/验证码已发送/)).toBeVisible()
    const code = (await app.mail()).proofs[email]
    await page.locator('[autocomplete=one-time-code]').fill(code)
    if (queryStatus) {
      await button(page, '查询申诉进度').click()
      await expect(page.getByText(/手机号|短信验证码/)).toHaveCount(0)
      await page.getByLabel(/申诉编号/).fill('901')
      await button(page, '查询进度').click()
    } else {
      await page.getByLabel(/申诉说明/).fill('请协助核查账号受限的原因')
      await button(page, '提交申诉').click()
    }
    await expect(page.getByText(/编号 \d+ · 待处理/)).toBeVisible()
  })
}
