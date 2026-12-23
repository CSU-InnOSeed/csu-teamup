import assert from 'node:assert/strict'
import test from 'node:test'
import { readFeed } from '../src/features/discover/feed.ts'
import { blank, toApiDate, toInputDate, weeklySchedule, weekdayOf } from '../src/features/publish/form.ts'
import { extraFacts, timeLabel } from '../src/shared/model.ts'

test('时间转换拒绝非法日期和超长年份，保留北京时间的闰日与午夜', () => {
  for (const value of ['', '10000-01-01T10:00', '2027-02-29T10:00', '2026-04-31T12:00', '2026-12-01T24:00']) {
    assert.equal(toApiDate(value), null)
  }
  assert.equal(toApiDate('2028-02-29T00:00'), '2028-02-28T16:00:00.000Z')
  assert.equal(toApiDate('2028-02-29T23:59:30'), '2028-02-29T15:59:30.000Z')
})

const weekly = {
  ...blank,
  time_type: 'WEEKLY',
  start_at: toApiDate('2026-12-27T00:00'),
  end_at: toApiDate('2026-12-27T02:00'),
  weekday: 7,
  repeat_until: '2027-01-10',
}

test('每周预览按北京日期包含截止日，跨年午夜仍是星期日', () => {
  const { slots, error } = weeklySchedule(weekly)
  assert.equal(error, '')
  assert.equal(weekdayOf('2027-01-03'), 7)
  assert.equal(weekdayOf('2027-01-04'), 1)
  assert.deepEqual(
    slots.map((slot) => toInputDate(slot.start_at)),
    ['2026-12-27T00:00', '2027-01-03T00:00', '2027-01-10T00:00'],
  )
  assert.equal(slots[2].end_at, '2027-01-09T18:00:00.000Z')
  assert.equal(weeklySchedule({ ...weekly, repeat_until: '2027-01-09' }).slots.length, 2)
})

test('最多生成 26 个周次，星期不匹配、跨天和倒置的周次不能通过', () => {
  assert.equal(weeklySchedule({ ...weekly, repeat_until: '2027-06-20' }).slots.length, 26)
  for (const changes of [
    { weekday: 1 },
    { end_at: weekly.start_at },
    { end_at: toApiDate('2026-12-28T00:00') },
    { repeat_until: '2026-12-26' },
    { repeat_until: '2027-06-27' },
    { start_at: null },
  ]) {
    const result = weeklySchedule({ ...weekly, ...changes })
    assert.ok(result.error)
    assert.deepEqual(result.slots, [])
  }
})

test('招募只展示当前分类的非空字段，按表单顺序排列', () => {
  const extra = { skills: ' Python ', role: '数据分析', goal: ' ', level: '新手' }
  assert.deepEqual(extraFacts({ category: 'COMPETITION', extra }), [
    { key: 'role', label: '角色', value: '数据分析' },
    { key: 'skills', label: '技能', value: 'Python' },
  ])
  assert.deepEqual(extraFacts({ category: 'SPORT', extra }), [{ key: 'level', label: '水平', value: '新手' }])
  assert.deepEqual(extraFacts({ category: 'OTHER', extra: null }), [])
  assert.deepEqual(extraFacts({ category: 'UNKNOWN', extra }), [])
})

const fixed = (start_at, end_at) => timeLabel({ time_type: 'FIXED', start_at, end_at })

test('按北京时间判断同一天，只显示一次日期', () => {
  const label = fixed('2026-12-19T17:30:00Z', '2026-12-20T01:40:00Z')
  assert.match(label, /^12月20日\s*01:30–09:40$/)
})

test('跨日或跨年保留两端日期，协商时间沿用说明', () => {
  const label = fixed('2026-12-31T15:30:00Z', '2026-12-31T16:30:00Z')
  assert.match(label, /2026年12月31日\s*23:30 至 2027年1月1日\s*00:30/)
  assert.equal(timeLabel({ time_type: 'FLEXIBLE', time_note: '周末商量' }), '周末商量')
  assert.equal(fixed(null, null), '')
})

test('加载下一页时沿用游标，更新重复的招募且不重复显示', async () => {
  const first = await readFeed(async () => ({ items: [{ id: '1' }], next_cursor: 'next' }), 1)
  const second = await readFeed(
    async (cursor) => {
      assert.equal(cursor, 'next')
      return { items: [{ id: '1', remaining_count: 3 }, { id: '2' }] }
    },
    1,
    first,
  )
  assert.deepEqual(second.items, [{ id: '1', remaining_count: 3 }, { id: '2' }])
  assert.equal(second.pages, 2)
  assert.deepEqual(first.items, [{ id: '1' }])
})

test('返回发现页时从第一页刷新至原深度，移除失效条目并使用最新游标', async () => {
  const cursors = []
  const fetchPage = async (cursor) => {
    cursors.push(cursor)
    if (!cursor) return { items: [{ id: 'new' }], next_cursor: 'changed' }
    return { items: [{ id: '2', remaining_count: 1 }], next_cursor: 'more' }
  }
  const refreshed = await readFeed(fetchPage, 2)
  assert.deepEqual(cursors, [undefined, 'changed'])
  assert.deepEqual(refreshed.items, [{ id: 'new' }, { id: '2', remaining_count: 1 }])
  assert.equal(refreshed.next_cursor, 'more')
  assert.equal(refreshed.pages, 2)
})

test('队伍减少到一页时提前结束刷新，不沿用旧游标', async () => {
  let calls = 0
  const refreshed = await readFeed(async () => {
    calls++
    return { items: [] }
  }, 3)
  assert.equal(calls, 1)
  assert.equal(refreshed.pages, 1)
  assert.equal(refreshed.next_cursor, undefined)
  assert.deepEqual(refreshed.items, [])
})
