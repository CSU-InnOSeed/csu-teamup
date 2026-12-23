import { useEffect, useRef, useState } from 'react'
import { type NavigateOptions, useBlocker, useLocation, useNavigate } from 'react-router'
import { ApiError, event, student } from '../../shared/api'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import {
  dateLabel,
  feeNames,
  timeLabel,
  type Category,
  type AdmissionImpact,
  type Draft,
  type Me,
  type RecruitInput,
  type RecruitTemplate,
  type Recruitment,
  validContacts,
  visibilityNames,
} from '../../shared/model'
import { safePath } from '../../shared/navigation'
import { blank, seekingDefaults, length, list, locations, weeklySchedule } from './form'
import { rolePreview, rolePlanNames } from '../recruitment/roles'

export type EditorProps = {
  entry?: 'DRAFT' | 'HISTORY' | 'TEMPLATE' | 'EXAMPLE' | 'BLANK'
  seed?: Partial<RecruitInput>
  origin?: string
  initial?: RecruitTemplate
  draft?: Draft
  source?: Recruitment
  me?: Me
  reloadMe: () => void
}

export function useRecruitEditor({ draft, source, me, reloadMe, seed, entry }: EditorProps) {
  const [openedAt] = useState(() => performance.now())
  function finishEditing(publishedId?: string) {
    if (source || !entry) return
    const seconds = Math.floor((performance.now() - openedAt) / 1000)
    event(publishedId ? 'editor_published' : 'editor_cancelled', publishedId || '0', entry, seconds)
  }
  const navigate = useNavigate()
  const here = useLocation()
  const allowNavigation = useRef(false)
  const categories = useResource<Category[]>('/categories')
  const [form, setForm] = useState<RecruitInput>(() => {
    const original = draft?.payload || source || seed
    if (!original) return blank
    const contacts =
      !original.seeking && draft && draft.payload.contact_mode !== 'IN_APP'
        ? draft.payload.contacts || []
        : []
    return {
      ...blank,
      ...Object.fromEntries(
        Object.keys(blank)
          .filter((key) => key in original)
          .map((key) => [key, original[key as keyof typeof original]]),
      ),
      deadline: original.deadline && !original.deadline.startsWith('0001-') ? original.deadline : undefined,
      time_type: original.time_type || blank.time_type,
      location_type: original.location_type || blank.location_type,
      join_mode: original.join_mode || blank.join_mode,
      visibility: original.visibility || blank.visibility,
      fee_type: original.fee_type || blank.fee_type,
      capacity: original.capacity || blank.capacity,
      contact_mode: source ? source.contact_mode : contacts.length ? 'EXTERNAL' : 'IN_APP',
      contacts,
      tags: original.tags || [],
      extra: original.extra || {},
      asset_ids: original.asset_ids || [],
    }
  })
  const modes = useRef<Partial<Record<'team' | 'seek', RecruitInput>>>({})
  const categoryExtras = useRef(new Map<string, RecruitInput['extra']>())
  const competitionRoles = useRef(form.role_plan)
  const [tags, setTagText] = useState(form.tags.join('、'))
  const [saved, setSaved] = useState(draft)
  const [baseline, setBaseline] = useState(() => JSON.stringify(form))
  const [preview, setPreview] = useState(false)
  const [impact, setImpact] = useState<AdmissionImpact>()
  const [uploads, setUploads] = useState(0)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [info, setInfo] = useState('')
  const action = useAction()
  const command = useCommand()
  const payload: RecruitInput = { ...form, tags: list(tags) }
  const dirty = JSON.stringify(payload) !== baseline
  const blocker = useBlocker(() => (dirty || uploads > 0) && !allowNavigation.current)
  const title = form.seeking
    ? source
      ? '编辑求组队'
      : '发布求组队'
    : source
      ? '编辑招募'
      : seed
        ? '发布新招募'
        : '发布招募'
  const back = source
    ? '/recruitments/' + source.id
    : saved
      ? '/me/drafts'
      : safePath(here.state?.from || null)
  useEffect(() => {
    if (!dirty && !uploads) return
    const prevent = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', prevent)
    return () => window.removeEventListener('beforeunload', prevent)
  }, [dirty, uploads])

  function update<K extends keyof RecruitInput>(key: K, value: RecruitInput[K]) {
    if (key === 'seeking' || (key === 'category' && form.seeking && value !== 'COMPETITION')) {
      const seek = key === 'seeking' && value === true
      if (seek === !!form.seeking || source) return
      modes.current[form.seeking ? 'seek' : 'team'] = payload
      const next = modes.current[seek ? 'seek' : 'team'] || {
        ...blank,
        category: 'COMPETITION',
        ...(seek && seekingDefaults),
      }
      if (key === 'category' && typeof value === 'string') {
        categoryExtras.current.set('COMPETITION', next.extra)
        competitionRoles.current = next.role_plan
        setForm({ ...next, category: value, extra: categoryExtras.current.get(value) || {}, role_plan: [] })
      } else setForm(next)
      setTagText(next.tags.join('、'))
      setErrors({})
      setInfo('')
      return
    }
    if (key === 'category' && typeof value === 'string') {
      if (value === form.category) return
      categoryExtras.current.set(form.category, form.extra)
      const extra = categoryExtras.current.get(value) || {}
      if (form.category === 'COMPETITION') competitionRoles.current = form.role_plan
      setForm((previous) => ({
        ...previous,
        category: value,
        extra,
        role_plan: value === 'COMPETITION' ? competitionRoles.current : [],
      }))
    } else if (key === 'external_count' && typeof value === 'number') {
      setForm((previous) => ({
        ...previous,
        external_count: value,
        capacity: previous.capacity + value - previous.external_count,
      }))
    } else if (key === 'contacts' && Array.isArray(value)) {
      setForm((previous) => ({
        ...previous,
        contact_mode: value.length ? 'EXTERNAL' : 'IN_APP',
        contacts: value as RecruitInput['contacts'],
      }))
    } else {
      setForm((previous) => ({ ...previous, [key]: value }))
    }
    setErrors((previous) => ({
      ...previous,
      [key]: '',
      ...(['category', 'extra'].includes(key) ? { extra: '', optionalExtra: '' } : {}),
    }))
    setInfo('')
  }

  function setTags(value: string) {
    setTagText(value)
    setInfo('')
    setErrors((previous) => ({ ...previous, tags: '' }))
  }

  async function save() {
    const result = await student.getJson<Draft>(saved ? '/me/drafts/' + saved.id : '/me/drafts', {
      method: saved ? 'PATCH' : 'POST',
      body: { version: saved?.version || 0, payload },
    })
    setSaved(result)
    setBaseline(JSON.stringify(payload))
    setInfo('')
    return result
  }

  function navigateAfterSave(path: string, options?: NavigateOptions) {
    allowNavigation.current = true
    void navigate(path, options)
    allowNavigation.current = false
  }

  async function openPreview(now: number, showSheet: (sheet: 'time' | 'place') => void) {
    const problems: Record<string, string> = {}
    if (
      !form.category ||
      (!source && !categories.data?.some((item) => item.code === form.category && item.enabled))
    )
      problems.category = '请选择招募分类'
    if (form.seeking && (!form.extra.name?.trim() || !form.extra.role?.trim()))
      problems.extra = '请填写赛事名称和意向角色'
    if (!form.title.trim()) problems.title = '请填写标题'
    else if (length(form.title) > 40) problems.title = '标题最多 40 字'
    const descriptionLabel = form.seeking ? '个人经历与组队期望' : '活动说明'
    if (!form.description.trim()) problems.description = '请填写' + descriptionLabel
    else if (length(form.description) > 2000) problems.description = descriptionLabel + '最多 2000 字'
    const privateValues = form.contacts.flatMap((item) =>
      item.value?.trim() && item.value.trim().length >= 5 ? [item.value.trim().toLowerCase()] : [],
    )
    for (const field of [
      'title',
      'description',
      'requirements',
      'location',
      'time_note',
      'fee_note',
    ] as const) {
      if (
        (field === 'fee_note' && form.fee_type === 'FREE') ||
        (field === 'time_note' && ['WEEKLY', 'FIXED'].includes(form.time_type))
      )
        continue
      const text = form[field].toLowerCase()
      if (/(?:^|\D)1[3-9]\d{9}(?:$|\D)/u.test(text) || privateValues.some((value) => text.includes(value)))
        problems[field] ||= '请把联系信息填写在受控联系入口'
    }
    for (const [key, value] of Object.entries(form.extra)) {
      if (
        /(?:^|\D)1[3-9]\d{9}(?:$|\D)/u.test(value) ||
        privateValues.some((contact) => value.toLowerCase().includes(contact))
      ) {
        const field = form.seeking && ['skills', 'goal'].includes(key) ? 'optionalExtra' : 'extra'
        problems[field] ||= '请勿在公开内容中填写联系方式'
        break
      }
    }
    let end = form.time_type === 'FIXED' && form.end_at ? Date.parse(form.end_at) : undefined
    if (form.time_type === 'WEEKLY') {
      const { slots, error } = weeklySchedule(form)
      if (error) problems.start_at = error
      else {
        end = Date.parse(slots[slots.length - 1].end_at)
        if (
          end <= now ||
          ((source?.time_type !== 'WEEKLY' || form.start_at !== source.start_at) &&
            Date.parse(slots[0].start_at) <= now)
        )
          problems.start_at = '请选择未来的首次活动时间'
      }
    }
    if (form.time_type === 'FIXED') {
      if (!form.start_at || end === undefined || !(Date.parse(form.start_at) < end))
        problems.start_at = '请填写起止时间，结束须晚于开始'
      else if (end <= now) problems.end_at = '活动结束时间须晚于当前时间'
    }
    if (!['FIXED', 'WEEKLY'].includes(form.time_type) && !form.time_note.trim())
      problems.time_note = form.seeking ? '请填写可投入时间' : '请填写时间说明'
    if (form.location_type === 'OFFLINE' && !form.location.trim())
      problems.location = '请填写公共活动地点'
    if (
      !Number.isInteger(form.capacity) ||
      !Number.isInteger(form.external_count) ||
      form.capacity < 2 ||
      form.capacity > 100 ||
      form.external_count < 0 ||
      (!source && form.capacity <= 1 + form.external_count)
    )
      problems.capacity = '请核对总人数、已有队友与可招募名额'
    const roleError = rolePreview(form, source).errors.find(Boolean)
    if (roleError) problems.role_plan = roleError
    const published = source ? Date.parse(source.published_at) : now
    const limit = published + 90 * 86400000
    const deadline = form.deadline
      ? Date.parse(form.deadline)
      : end === undefined
        ? published + 7 * 86400000
        : Math.min(end, limit)
    if (!Number.isFinite(deadline) || (deadline <= now && form.deadline !== source?.deadline))
      problems.deadline = '招募截止时间须晚于当前时间'
    else if (deadline > limit) problems.deadline = '招募截止时间不能超过发布后 90 天'
    else if (end !== undefined && deadline > end) problems.deadline = '招募截止时间不能晚于活动结束'
    if (form.fee_type !== 'FREE' && !form.fee_note.trim()) problems.fee_note = '请说明费用项目及预估金额'
    if (!source && form.contact_mode !== 'IN_APP' && !validContacts(form.contacts))
      problems.contacts = '请填写至少一个完整的联系入口，最多三个，或切换到仅站内联系。'
    if (payload.tags.length > 5 || payload.tags.some((tag) => length(tag) > 15))
      problems.tags = '最多 5 个标签，每个不超过 15 字'
    setErrors(problems)
    if (Object.keys(problems).length) {
      const first = Object.keys(problems)[0]
      if (!form.seeking && ['start_at', 'end_at', 'time_note', 'location'].includes(first)) {
        showSheet(first === 'location' ? 'place' : 'time')
        return
      }
      const field = document.getElementById('field-' + first)
      field?.closest('details')?.setAttribute('open', '')
      requestAnimationFrame(() => {
        field?.scrollIntoView({ block: 'center' })
        field?.querySelector<HTMLElement>('input, textarea, select, button')?.focus({ preventScroll: true })
      })
      return
    }
    if (!me?.verification.verified) {
      setInfo('请先完成校园认证，草稿可以继续保存。')
      window.scrollTo(0, 0)
      return
    }
    if (source) {
      const impact = await student.getJson<AdmissionImpact>('/recruitments/' + source.id + '/preview-edit', {
        method: 'POST',
        body: { ...normalized, contacts: undefined, version: source.version },
      })
      setImpact(impact)
      setInfo('')
    } else {
      if (
        seed?.time_note &&
        !['FIXED', 'WEEKLY'].includes(form.time_type) &&
        form.time_note.trim() === seed.time_note.trim() &&
        !window.confirm('时间说明仍与来源相同。确认它适用于这次新活动？')
      )
        return
      try {
        await student.getJson('/me/recruitment-preview', { method: 'POST', body: normalized })
      } catch (error) {
        categories.reload()
        window.scrollTo(0, 0)
        throw error
      }
    }
    setPreview(true)
    window.scrollTo(0, 0)
  }

  const normalized: RecruitInput = {
    ...payload,
    location: payload.location.trim() || '线上',
    start_at: form.time_type === 'FLEXIBLE' ? null : form.start_at,
    end_at: ['FIXED', 'WEEKLY'].includes(form.time_type) ? form.end_at : null,
    time_note: ['FIXED', 'WEEKLY'].includes(form.time_type) ? '' : form.time_note.trim(),
    weekday: form.time_type === 'WEEKLY' ? form.weekday : 0,
    repeat_until: form.time_type === 'WEEKLY' ? form.repeat_until : '',
    fee_note: form.fee_type === 'FREE' ? '' : form.fee_note.trim(),
  }
  const locationLabel = (item: Pick<RecruitInput, 'location_type' | 'location'>) =>
    (item.location_type === 'ONLINE' ? locations.ONLINE : locations.OFFLINE) + ' · ' + item.location
  const before = impact?.before ?? source
  const after = impact?.after ?? normalized
  const diffs = before
    ? [
        ['活动时间', timeLabel({ ...before, sessions: undefined }), timeLabel(after)],
        ['活动地点', locationLabel(before), locationLabel(after)],
        ['招募截止', dateLabel(before.deadline, true), dateLabel(after.deadline, true)],
        ['队伍总人数', String(before.capacity), String(after.capacity)],
        ['已有队友人数', String(before.external_count), String(after.external_count)],
        ['岗位分工', rolePlanNames(before.role_plan), rolePlanNames(after.role_plan)],
        [
          '费用',
          [feeNames[before.fee_type], before.fee_note].filter(Boolean).join(' · '),
          [feeNames[after.fee_type], after.fee_note].filter(Boolean).join(' · '),
        ],
        ['参与要求', before.requirements, after.requirements],
        ['可见范围', visibilityNames[before.visibility], visibilityNames[after.visibility]],
      ].filter(([, before, after]) => before !== after)
    : []
  async function publish() {
    const path = source ? '/recruitments/' + source.id : '/recruitments'
    const result = await command<{ id: string }>(
      path,
      {
        ...normalized,
        contacts: source ? undefined : normalized.contacts,
        version: source?.version,
        preview_token: source ? impact?.token : undefined,
        confirm_changes: source ? true : undefined,
        draft_id: saved?.id,
        draft_version: saved?.version,
      },
      source ? 'PATCH' : 'POST',
    ).catch((error: unknown) => {
      if (error instanceof ApiError && error.preview && source) {
        setImpact(error.preview as AdmissionImpact)
        setInfo('报名情况已变化，请核对最新人数后再次确认。')
        window.scrollTo(0, 0)
        return
      }
      throw error
    })
    if (!result) return
    finishEditing(result.id)
    reloadMe()
    navigateAfterSave('/recruitments/' + result.id, {
      replace: true,
      state: { success: source ? '招募已更新' : '招募已发布' },
    })
  }
  return {
    applySchedule: (values: Partial<RecruitInput>) => {
      setForm((previous) => ({ ...previous, ...values }))
      setErrors((previous) => ({
        ...previous,
        ...('location' in values ? { location: '' } : { start_at: '', end_at: '', time_note: '' }),
      }))
      setInfo('')
    },
    navigate,
    categories,
    form,
    tags,
    setTags,
    saved,
    preview,
    impact,
    setPreview,
    uploads,
    setUploads,
    errors,
    info,
    action,
    dirty,
    blocker,
    finishEditing,
    title,
    back,
    update,
    save,
    navigateAfterSave,
    openPreview,
    normalized,
    diffs,
    publish,
    payload,
  }
}
