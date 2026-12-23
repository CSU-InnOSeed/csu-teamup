import { button, checkView, expect, link, test } from './fixture.mjs'
import { edit } from './admissions.mjs'

test('B2 竞赛切换角色计划后只搜索当前公开的岗位和技能，新订阅采用相同规则', async ({ app }) => {
  const subscribe = (q) => app.api(2, '/me/subscriptions', { name: q, q })
  await subscribe('海报美工')
  await subscribe('板绘')
  const planned = await subscribe('编程 go')
  // An existing v1 rule does not opt into searching structured positions.
  await app.rows(`INSERT INTO subscriptions
    (id, user_id, fingerprint, school_id, campus_id, city_id, category, keyword, time_filter, location_type,
     join_mode, include_full, name, paused, created_at, updated_at, version)
    VALUES (8201,102,'legacy-role',0,0,0,'','编程','','','',false,'旧版编程',false,now(),now(),1),
           (8202,102,'hidden-role',0,0,0,'','海报美工','','','',false,'隐藏岗位',false,now(),now(),1)`)

  const owner = await app.page(1)
  await owner.goto('/publish?category=COMPETITION')
  await owner.locator('#field-title input').fill('校园创新赛招募')
  const extra = owner.locator('#field-extra')
  await owner.locator('#composer-extra summary').click()
  await extra.getByLabel('赛事名称').fill('北斗杯')
  await extra.getByLabel('角色').fill('海报美工')
  await extra.getByLabel('技能').fill('板绘')
  await owner.locator('#field-description textarea').fill('一起来完成创意作品参加比赛。')
  await button(owner, '活动时间').click()
  await button(owner, '时间协商').click()
  await owner.locator('#field-time_note input').fill('周末下午大家一起商议时间')
  await button(owner, '确定').click()
  await button(owner, '活动地点').click()
  await owner.locator('#field-location input').fill('科技楼')
  await button(owner, '确定').click()
  await owner.locator('#composer-settings summary').click()
  await owner.getByLabel('按角色招募').check()
  await owner.getByLabel(/角色名/).fill('编程')
  await owner.getByLabel(/技能要求/).fill('Go')
  await button(owner, '填写外部联系方式').click()
  await owner.locator('#field-contacts input').first().fill('campus-team')
  await button(owner, '预览并发布').click()
  await expect(owner.getByText(/编程 · 计划 1 人.*Go/)).toBeVisible()
  await expect(owner.getByRole('main')).not.toContainText(/海报美工|板绘/)
  const [published] = await Promise.all([
    owner.waitForResponse((r) => r.url().endsWith('/api/v1/recruitments') && r.request().method() === 'POST'),
    button(owner, '确认发布').click(),
  ])
  expect(published.status()).toBe(201)
  const team = await published.json()
  expect(team.extra).toMatchObject({ role: '海报美工', skills: '板绘' })
  const search = async (q) => (await app.api(2, '/recruitments?' + new URLSearchParams({ q }))).items
  for (const q of ['海报美工', '板绘', '编程 板绘', team.role_plan[0].id, '编程Go']) {
    expect(await search(q)).toEqual([])
  }
  for (const [q, reason] of [
    ['编程', '角色 · 编程'],
    ['go', '技能 · Go'],
    ['北斗', '分类补充 · 北斗杯'],
  ]) {
    expect(await search(q)).toMatchObject([{ id: team.id, match_reasons: [reason] }])
  }
  const page = await app.page(2, true)
  await page.goto('/?' + new URLSearchParams({ q: '编程 go' }))
  await expect(link(page, team.title)).toBeVisible()
  const card = page.locator('.team-card')
  await expect(card.getByText('角色 · 编程', { exact: true })).toBeVisible()
  await expect(card.getByText('技能 · Go', { exact: true })).toBeVisible()
  await expect(card).not.toContainText(/海报美工|板绘/)
  await checkView(page, 'b2-role-search-mobile')
  expect(
    await app.rows('SELECT subscription_id FROM subscription_matches WHERE recruitment_id=$1', [team.id]),
  ).toEqual([{ subscription_id: planned.id }])

  await edit(app, team, { role_plan: [] })
  expect(await search('编程')).toEqual([])
  expect(await search('go')).toEqual([])
  const textMatch = [{ id: team.id, match_reasons: ['角色 · 海报美工', '技能 · 板绘'] }]
  expect(await search('海报美工 板绘')).toMatchObject(textMatch)
  // Migrated teams can have SQL NULL or a serialized JSON null instead of an empty array.
  for (const missing of [null, 'null']) {
    await app.rows('UPDATE recruitments SET role_plan=$1::jsonb WHERE id=$2', [missing, team.id])
    expect(await search('海报美工 板绘')).toMatchObject(textMatch)
  }
})
