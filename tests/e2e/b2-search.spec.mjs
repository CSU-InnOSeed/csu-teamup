import { test, expect, button, dialog, link, checkView } from './fixture.mjs'

const example = {
  title: '羽毛球运动招募',
  description: '周六一起参加双打练习',
  requirements: '新手友好，请自备球拍',
  location: '南区体育馆',
}
const date = (n) => new Date(Date.now() + n * 86400000).toISOString().slice(0, 10)
const fixed = (n, from = '19:00', to = '21:00') => ({
  time_type: 'FIXED',
  start_at: date(n) + 'T' + from + ':00+08:00',
  end_at: date(n) + 'T' + to + ':00+08:00',
})
const weekly = () => ({
  ...example,
  ...fixed(10),
  capacity: 4,
  join_mode: 'DIRECT',
  time_type: 'WEEKLY',
  weekday: new Date(date(10)).getUTCDay() || 7,
  repeat_until: date(24),
})
const search = (app, filters, user = 2) => app.api(user, '/recruitments?' + new URLSearchParams(filters))

test('B2 多词跨字段匹配、可见性及订阅去重', async ({ app }) => {
  const r = await app.publish(example)
  const hits = async (q, user = 2) =>
    (await app.api(user, '/recruitments?q=' + encodeURIComponent(q))).items.map((x) => x.id)
  for (const q of ['羽毛球', '双打', '新手', '南区体育馆', '羽毛球 双打', ' 新手　 羽毛球 新手 '])
    expect(await hits(q)).toEqual([r.id])
  for (const q of ['新手 足球', '!', '%', '_', 'campus-team']) expect(await hits(q)).toEqual([])
  expect(await hits('南区体育馆', 5)).toEqual([])
  const p = await app.page(2, true)
  await p.goto('/?q=羽毛球%20新手')
  await expect(link(p, r.title)).toBeVisible()
  await expect(p.locator('.team-card')).toContainText('新手友好')
  await checkView(p, 'b2-results')
  const save = (q) => app.api(2, '/me/subscriptions', { q, name: q })
  const sub = await save('羽毛球 新手')
  expect((await save(' 新手 羽毛球')).id).toBe(sub.id)
  await save('南区体育馆')
  await app.publish({ ...example, title: '新一期羽毛球双打' })
  expect(
    await app.rows("SELECT id FROM notifications WHERE user_id=102 AND type='SUBSCRIPTION_MATCH'"),
  ).toHaveLength(1)
})

test('B2 同一场次同时匹配日期与地点，私密说明和已取消场次不参与', async ({ app }) => {
  const team = await app.publish(weekly())
  const [first, second] = (await app.api(1, '/me/calendar')).items
  const change = {
    scope: 'ONE',
    team_version: team.version,
    version: first.version,
    location: '北区体育馆',
    location_type: 'OFFLINE',
    meeting_note: '东门蓝旗集合',
  }
  const path = '/occurrences/' + first.id
  const preview = await app.api(1, path + '/preview-location', change)
  await app.api(1, path + '/location', { ...change, preview_token: preview.token })
  const filters = { q: '南区体育馆', time: date(17), evening: 'true', fee_type: 'FREE' }
  expect((await search(app, { ...filters, time: date(10) })).items).toEqual([])
  expect((await search(app, { q: change.meeting_note })).items).toEqual([])
  const { items } = await search(app, filters)
  expect(items).toHaveLength(1)
  expect(items[0]).toMatchObject({ id: team.id, matched_session: { id: second.id, location: '南区体育馆' } })
  expect(JSON.stringify(items)).not.toContain(change.meeting_note)
  const p = await app.page(2)
  await p.goto('/?' + new URLSearchParams(filters))
  await expect(link(p, team.title)).toBeVisible()
  const [, month, day] = date(17).split('-').map(Number)
  await expect(p.locator('.team-card')).toContainText(month + '月' + day + '日')
  await expect(p.locator('.team-card')).toContainText('南区体育馆')
  await expect(p.locator('.team-card')).not.toContainText('北区体育馆')
  await app.api(1, '/occurrences/' + second.id + '/cancel', {
    scope: 'ONE',
    team_version: team.version + 1,
    version: second.version,
    confirm: true,
  })
  expect((await search(app, filters)).items).toEqual([])
  await p.reload()
  await expect(p.locator('.feed-empty')).toBeVisible()
})

test('B2 个人冲突只隐藏重叠场次，两边请假和首尾相接均不冲突', async ({ app }) => {
  const team = await app.publish(weekly())
  const [first, second] = (await app.api(1, '/me/calendar')).items
  await app.publish({ ...fixed(10), title: '晚间读书会' }, 2)
  await app.publish({ ...fixed(17, '17:00', '19:00'), title: '隔周读书会' }, 2)
  const [other] = (await app.api(2, '/me/calendar')).items
  const path = '/recruitments/' + team.id
  const filter = { q: '羽毛球', hide_conflicts: 'true' }
  const firstOnly = { ...filter, time: date(10) }
  await app.api(null, '/recruitments?hide_conflicts=true', undefined, 'GET', 422)
  expect((await search(app, firstOnly)).items).toEqual([])
  expect((await search(app, filter)).items[0]).toMatchObject({
    id: team.id,
    conflicting_count: 1,
    matched_session: { id: second.id },
  })
  expect((await search(app, firstOnly, 3)).items[0].id).toBe(team.id)
  const p = await app.page(2, true)
  await p.goto('/?' + new URLSearchParams(filter))
  await expect(p.locator('.team-card')).toContainText('另有 1 场与我的日程冲突')
  await expect(p.locator('.team-card')).not.toContainText('晚间读书会')
  await app.api(2, path + '/join', { version: team.version, confirm_conflict: true })
  const respond = (o, response) =>
    app.api(2, '/occurrences/' + o.id + '/attendance', { version: o.version, response })
  const conflicts = () => app.api(2, path + '/conflicts')
  expect(await conflicts()).toHaveLength(1)
  await respond(first, 'LEAVE')
  expect(await conflicts()).toEqual([])
  expect((await search(app, firstOnly)).items[0].matched_session.id).toBe(first.id)
  await respond(first, 'PENDING')
  expect((await search(app, firstOnly)).items).toEqual([])
  await respond(other, 'LEAVE')
  expect(await conflicts()).toEqual([])
  expect((await search(app, firstOnly)).items[0].matched_session.id).toBe(first.id)
})

test('B2 按相关性和最近开始分别翻三页，短语、同城和时间并列无重漏', async ({ app }) => {
  const publish = (title, schedule, owner) =>
    app.publish({ ...example, ...schedule, title, visibility: 'PUBLIC' }, owner)
  const teams = [
    await publish('羽毛球 双打第一期', fixed(14), 6),
    await publish('羽毛球第二期', fixed(10), 6),
    await publish('羽毛球 双打第三期', fixed(12), 1),
    await publish('羽毛球 双打第四期', fixed(10), 6),
    await publish('羽毛球第五期', {}, 1),
  ]
  for (const [sort, order] of [
    ['', [2, 3, 0, 4, 1]],
    ['start', [3, 1, 2, 0, 4]],
  ]) {
    const filters = { q: '羽毛球 双打', preferred_city_id: '2001', limit: '2', sort }
    const ids = []
    for (const size of [2, 2, 1]) {
      const page = await search(app, filters)
      expect(page.items).toHaveLength(size)
      ids.push(...page.items.map((item) => item.id))
      if (size === 2) expect(page.next_cursor).toMatch(/^s2\./)
      else expect(page.next_cursor).toBeUndefined()
      filters.cursor = page.next_cursor
    }
    expect(ids).toEqual(order.map((index) => teams[index].id))
  }
})

test('B2 时间待定会取消晚上，搜索、订阅和回访均拒绝矛盾条件', async ({ app }) => {
  const both = { evening: true, time: 'undated' }
  await app.api(2, '/recruitments?time=undated&evening=true', undefined, 'GET', 422)
  await app.api(2, '/me/subscriptions', { name: '时间测试', ...both }, 'POST', 422)
  await app.api(2, '/me/discovery-resume', both, 'PUT', 422)
  const p = await app.page(2)
  await p.goto('/?q=羽毛球&evening=true')
  await button(p, '订阅此类招募').click()
  const modal = dialog(p)
  const evening = modal.getByLabel(/晚上 18:00 起/)
  await expect(evening).toBeChecked()
  await modal.getByLabel('活动时间').selectOption('undated')
  await expect(evening).not.toBeChecked()
  await expect(evening).toBeDisabled()
  await button(p, '保存订阅').click()
  await expect(p.getByText('订阅已保存，只提醒未来发布的招募')).toBeVisible()
  expect(await app.api(2, '/me/subscriptions')).toMatchObject([{ time: 'undated', evening: false }])
})

test('B2 旧订阅编辑、暂停保持原规则，主动升级后只匹配新发布', async ({ app }) => {
  // Use the pre-v16 columns. The API signs the first edit with this test server's random key.
  await app.rows(`INSERT INTO subscriptions
    (id, user_id, fingerprint, school_id, campus_id, city_id, category, keyword, time_filter, location_type,
     join_mode, include_full, name, paused, created_at, updated_at, version)
    VALUES (8101,102,'seed-a',0,0,0,'','旧条件甲','','','',false,'球友',false,now(),now(),1),
           (8102,102,'seed-b',0,0,0,'','旧条件乙','','','',false,'其他',false,now(),now(),1)`)
  const path = '/me/subscriptions/'
  const filters = { name: '球友', q: '羽毛球 新手' }
  const legacy = await app.api(2, path + '8101', { ...filters, version: 1 }, 'PATCH')
  expect(legacy).toMatchObject({ id: '8101', match_version: 1 })
  const duplicate = await app.api(2, path + '8102', { ...filters, version: 1 }, 'PATCH')
  expect(duplicate).toMatchObject({ existing: true, id: legacy.id })
  const key = () => app.row('SELECT fingerprint FROM subscriptions WHERE id=8101')
  const original = await key()
  const paused = await app.api(
    2,
    path + legacy.id,
    { ...filters, paused: true, version: legacy.version },
    'PATCH',
  )
  expect(paused).toMatchObject({ paused: true, match_version: 1, id: legacy.id })
  expect(await key()).toEqual(original)
  const phrase = { ...example, title: '羽毛球 新手入门' }
  await app.publish(phrase)
  await app.api(2, path + legacy.id, { ...filters, paused: false, version: paused.version }, 'PATCH')
  await app.publish(example)
  const notices = () =>
    app.rows("SELECT id FROM notifications WHERE user_id=102 AND type='SUBSCRIPTION_MATCH'")
  expect(await notices()).toEqual([])
  const modern = await app.api(2, '/me/subscriptions', filters)
  expect(modern.match_version).toBe(2)
  expect(modern.id).not.toBe(legacy.id)
  const overlap = await app.publish(phrase)
  expect(
    await app.rows(
      'SELECT subscription_id FROM subscription_matches WHERE recruitment_id=$1 ORDER BY subscription_id',
      [overlap.id],
    ),
  ).toEqual([{ subscription_id: legacy.id }, { subscription_id: modern.id }])
  expect(await notices()).toHaveLength(1)
  await app.api(2, path + modern.id, { version: modern.version }, 'DELETE')
  const p = await app.page(2)
  await p.goto('/me/subscriptions?focus=' + legacy.id)
  await button(p, '修改条件').click()
  await dialog(p)
    .getByLabel(/升级匹配方式/)
    .check()
  await button(p, '保存订阅').click()
  await expect(p.getByText('订阅已更新')).toBeVisible()
  expect(await app.api(2, '/me/subscriptions?focus=8101')).toMatchObject([{ match_version: 2 }])
  expect(await notices()).toHaveLength(1)
  await app.publish(example)
  expect(await notices()).toHaveLength(2)
})

test('B2 校园资格或地区失效后须本人确认，正常提前续期不打断提醒', async ({ app }) => {
  const filters = { name: '本校球友', school_id: '3001', q: '羽毛球' }
  const school = await app.api(2, '/me/subscriptions', filters)
  const campus = await app.api(2, '/me/subscriptions', { ...filters, campus_id: '4001' })
  const city = await app.api(2, '/me/subscriptions', { name: '同城', city_id: '2001' })
  const open = await app.api(2, '/me/subscriptions', { name: '公开课', q: '公开课' })
  const pending = async () =>
    (await app.api(2, '/me/subscriptions'))
      .filter((sub) => sub.needs_update)
      .map((sub) => sub.id)
      .sort()
  const matches = () => app.rows('SELECT subscription_id FROM subscription_matches WHERE user_id=102')

  await app.rows(`INSERT INTO verifications SELECT (jsonb_populate_record(NULL::verifications,to_jsonb(v)||
    jsonb_build_object('id',n))).* FROM verifications v CROSS JOIN (VALUES(2002),(3002)) AS renewals(n)
    WHERE v.user_id=102 AND v.id=1102`)
  await app.rows(
    "UPDATE identities SET verification_id=2002, valid_until=now()+interval '3 years' WHERE user_id=102",
  )
  expect(await pending()).toEqual([])
  await app.rows("UPDATE identities SET valid_until=now()-interval '1 day' WHERE user_id=102")
  // No list read, matching pass or scheduled job between expiry and renewal.
  await app.rows(
    "UPDATE identities SET verification_id=3002, valid_until=now()+interval '1 year' WHERE user_id=102",
  )
  expect(await pending()).toEqual([school.id, campus.id].sort())
  await app.rows('UPDATE cities SET enabled=false WHERE id=2001')
  await app.rows('UPDATE cities SET enabled=true WHERE id=2001')
  expect(await pending()).toEqual([school.id, campus.id, city.id].sort())
  await app.publish({ title: '羽毛球公开课', visibility: 'PUBLIC' })
  expect(await matches()).toEqual([{ subscription_id: open.id }])

  const path = '/me/subscriptions/' + school.id
  const current = (await app.api(2, '/me/subscriptions?focus=' + school.id))[0]
  const paused = await app.api(2, path, { ...filters, paused: true, version: current.version }, 'PATCH')
  expect(paused.needs_update).toBe(true)
  await app.api(2, path, { ...filters, paused: false, version: paused.version }, 'PATCH', 409)
  const page = await app.page(2)
  await page.goto('/me/subscriptions?focus=' + school.id)
  await expect(button(page, '恢复订阅')).toBeDisabled()
  await button(page, '修改条件').click()
  await button(page, '确认并保存订阅').click()
  await expect(button(page, '恢复订阅')).toBeEnabled()
  await button(page, '恢复订阅').click()
  await expect(button(page, '暂停订阅')).toBeVisible()
  expect(await matches()).toHaveLength(1)
  await app.publish(example)
  expect(await matches()).toContainEqual({ subscription_id: school.id })
  expect(await matches()).toHaveLength(2)
})

test('B2 标签筛选和隐藏冲突同时生效，时间待定分组只展示所选标签', async ({ app }) => {
  const fixedTeam = await app.publish({ ...example, ...fixed(10), tags: ['晚场'] })
  const pending = await app.publish({ ...example, title: '羽毛球待定时间', tags: ['晚场', '双打'] })
  const other = await app.publish({ ...example, title: '羽毛球时间协商', tags: ['周末'] })
  const page = await app.page(2, true)
  await page.goto('/?q=羽毛球')
  const tags = page.getByRole('group', { name: '标签筛选' })
  const undated = page.getByRole('heading', { name: '时间待定 · 无法判断冲突' })
  const openFilters=()=>page.locator('.discover-filter-toggle').click()
  const finish=()=>dialog(page).getByRole('button',{name:/^完成/}).click()
  await openFilters()
  await button(tags, '晚场').click()
  await finish()
  await expect(link(page, other.title)).toHaveCount(0)
  await openFilters()
  await button(dialog(page),'隐藏与我冲突的场次').click()
  await expect(button(tags, '晚场')).toHaveAttribute('aria-pressed', 'true')
  await finish()
  await expect(link(page, fixedTeam.title)).toBeVisible()
  await expect(undated).toBeVisible()
  await expect(link(page, pending.title)).toBeVisible()
  await expect(link(page, other.title)).toHaveCount(0)
  await checkView(page, 'b2-tags-with-conflicts')
  await openFilters()
  await button(tags, '周末').click()
  await finish()
  await expect(link(page, other.title)).toBeVisible()
  await expect(link(page, fixedTeam.title)).toHaveCount(0)
  await expect(link(page, pending.title)).toHaveCount(0)
  await openFilters()
  await button(tags, '全部').click()
  await finish()
  await expect(page.locator('.team-card')).toHaveCount(3)
  await openFilters()
  await button(dialog(page),'隐藏与我冲突的场次').click()
  await finish()
  await expect(undated).toHaveCount(0)
  await expect(page.getByRole('searchbox')).toHaveValue('羽毛球')
  await expect(button(page, '推荐')).toBeVisible()
})
