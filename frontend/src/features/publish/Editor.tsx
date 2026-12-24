import { PublishDate } from './PublishDate'
import { examples } from './examples'
import { useState } from 'react'
import { Link } from 'react-router'
import {
  timeLabel,
  extraLabels,
  categoryNames,
  categoryOrder,
  feeNames,
  visibilityNames,
} from '../../shared/model'
import { navigateBack } from '../../shared/navigation'
import { Failure } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Icon } from '../../shared/ui/Icon'
import { ImageUpload } from '../../shared/ui/ImageUpload'
import { Header, Section } from '../../shared/ui/Layout'
import { SecureImage } from '../../shared/ui/Media'
import { Modal } from '../../shared/ui/Modal'
import { ContactFields } from '../recruitment/ContactFields'
import { TeamFacts } from '../recruitment/TeamFacts'
import { joinModes, length, toApiDate, toInputDate } from './form'
import { Options } from './Options'
import { type EditorProps, useRecruitEditor } from './useRecruitEditor'
import { DraftPicker } from './DraftPicker'
import { TemplateTools, SaveTemplate } from './TemplateTools'
import { ScheduleSheet } from './ScheduleSheet'
import './composer.css'
import { WeeklyPreview } from './WeeklyFields'
import { EditImpact } from './EditImpact'
import { RolePlan, RolePreview } from './RolePlan'

export function Editor(props: EditorProps) {
  const { source, me, reloadMe } = props
  const {
    applySchedule,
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
  } = useRecruitEditor(props)
  const [sheet, setSheet] = useState<'time' | 'place' | null>(null)
  const [draftsOpen, setDraftsOpen] = useState(false)
  const [savingTemplate, setSavingTemplate] = useState(false)
  const [templateRevision, setTemplateRevision] = useState(0)
  const example = form.seeking
    ? {
        title: '数学建模竞赛，编程手求组队',
        description: '熟悉 Python 和数据分析，有校赛经验，希望和擅长建模、写作的队友一起备赛。',
        tags: examples.COMPETITION.tags,
      }
    : examples[form.category] || examples.OTHER
  const existing = (source ? source.confirmed_count - source.external_count : 1) + form.external_count
  const remaining = Math.max(0, form.capacity - existing - (source?.reserved_count || 0))
  const text = (
    key: 'title' | 'description' | 'time_note' | 'location' | 'fee_note' | 'requirements',
    label: string,
    maxLength: number,
    multiline = false,
    required = false,
  ) => {
    const props = {
      value: form[key],
      placeholder:
        key === 'title'
          ? form.category
            ? '例如：' + example.title
            : '填写招募标题'
          : key === 'description'
            ? form.category
              ? '例如：' + example.description
              : '介绍一下活动内容，想找什么样的小伙伴…'
            : key === 'time_note'
              ? '例如：周末'
              : undefined,
      maxLength,
      'aria-required': required,
      'aria-invalid': Boolean(errors[key]),
      onChange: (event: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
        update(key, event.target.value),
    }
    return (
      <div id={'field-' + key}>
        <Field label={label} error={errors[key]} required={required}>
          {multiline ? <textarea rows={3} {...props} /> : <input {...props} />}
        </Field>
      </div>
    )
  }
  const reserved = source?.reserved_count || 0
  const time = form.time_type === 'FIXED' && !form.start_at && !form.end_at ? '' : timeLabel(form)
  const place =
    form.location_type === 'ONLINE'
      ? ['线上', form.location === '线上' ? '' : form.location].filter(Boolean).join(' · ')
      : form.location
  const extraSummary = [
    ...Object.entries(form.extra)
      .filter(([key]) =>
        form.seeking
          ? ['skills', 'goal'].includes(key)
          : !form.role_plan?.length || !['role', 'skills'].includes(key),
      )
      .map(([, value]) => value.trim()),
    ...payload.tags,
    form.requirements ? '已填参与要求' : '',
  ]
    .filter(Boolean)
    .join(' · ')
  const settingsSummary = [
    ...(!form.seeking ? [feeNames[form.fee_type], joinModes[form.join_mode as keyof typeof joinModes]] : []),
    visibilityNames[form.visibility],
    ...(form.seeking
      ? [form.linked_card ? '已关联名片' : '', form.deadline ? '已设截止时间' : '默认展示 7 天']
      : [
          !source ? (form.contacts.length ? '外部联系' : '站内联系') : '',
          form.external_count ? '已有队友 ' + form.external_count + ' 人' : '',
          form.role_plan?.length ? '按角色招募' : '',
          form.deadline ? '已设截止时间' : '',
        ]),
  ]
    .filter(Boolean)
    .join(' · ')
  const deadline = (
    <div id="field-deadline">
      <PublishDate
        label={form.seeking ? '求组队截止（选填）' : '招募截止（选填）'}
        error={errors.deadline}
        value={toInputDate(form.deadline)}
        onChange={(v) => update('deadline', toApiDate(v) || undefined)}
      />
    </div>
  )
  return (
    <>
      <Header
        title={preview ? '招募预览' : title}
        onBack={() => {
          if (!action.busy) {
            if (preview) setPreview(false)
            else {
              if (!dirty && !uploads) finishEditing()
              navigateBack(navigate, back)
            }
          }
        }}
        right={
          !preview && !source ? (
            <button
              type="button"
              className="link-button"
              aria-haspopup="dialog"
              aria-expanded={draftsOpen}
              disabled={action.busy}
              onClick={() => setDraftsOpen(true)}
            >
              草稿箱
            </button>
          ) : undefined
        }
      />
      <main className="page stack action-pad editor-page">
        {!me?.verification.verified && (
          <div className="banner">
            {info || '完成校园认证后即可发布招募，当前可以保存草稿。'}{' '}
            <button
              className="link-button accent"
              disabled={action.busy || uploads > 0}
              onClick={() =>
                void action.run(async () => {
                  const record = dirty || !saved ? await save() : saved
                  reloadMe()
                  navigateAfterSave(
                    '/me/verification?return_to=' + encodeURIComponent('/publish?draft=' + record.id),
                  )
                })
              }
            >
              去认证
            </button>
          </div>
        )}
        {me?.verification.verified && info && (
          <p className="banner" role="status">
            {info}
          </p>
        )}
        <Failure error={action.error} />
        {preview ? (
          <>
            {source && impact && <EditImpact impact={impact} />}
            <Section title={form.title}>
              {form.seeking && (
                <p className="banner">
                  个人求组队 · {visibilityNames[form.visibility]} ·{' '}
                  {form.linked_card ? '关联已开启的名片' : '不关联名片'}
                </p>
              )}
              {!source && !form.seeking && (
                <p className="banner">
                  已确认 {1 + form.external_count} 人 · 可招募 {form.capacity - 1 - form.external_count} 人 ·{' '}
                  {visibilityNames[form.visibility]}
                </p>
              )}
              <TeamFacts
                team={normalized}
                showIcons
                confirmed={
                  source
                    ? source.confirmed_count - source.external_count + form.external_count
                    : 1 + form.external_count
                }
              />
              {normalized.time_type === 'WEEKLY' && <WeeklyPreview form={normalized} source={source} />}
              <RolePreview form={normalized} source={source} />
            </Section>
            {form.asset_ids.length > 0 && (
              <Section title="活动图片">
                <div className="photo-grid">
                  {form.asset_ids.map((id, index) => (
                    <SecureImage
                      key={id}
                      previewable
                      path={'/assets/' + id + '/content'}
                      alt={'活动图片 ' + (index + 1)}
                      className="asset-photo"
                    />
                  ))}
                </div>
              </Section>
            )}
            {diffs.length > 0 && (
              <Section title="变更内容">
                <dl className="stack">
                  {diffs.map(([label, before, after]) => (
                    <div className="data-line" key={label}>
                      <dt>{label}</dt>
                      <dd>
                        <p>原先 {before || '未填写'}</p>
                        <p>更新为 {after || '未填写'}</p>
                      </dd>
                    </div>
                  ))}
                </dl>
              </Section>
            )}
            {!source && !form.seeking && (
              <p className="banner">
                {form.contact_mode === 'IN_APP'
                  ? '仅站内联系 · 成员可通过站内私聊联系你。'
                  : '外部联系方式 · 仅对有查看权限的当前成员开放。'}
              </p>
            )}
          </>
        ) : (
          <div className="composer">
            <div className="composer-copy">
              <fieldset id="field-category">
                <legend>招募分类 <b className="composer-required" aria-hidden="true">*</b></legend>
                <div className="composer-categories">
                  {categoryOrder
                    .filter(
                      (code) =>
                        categories.data?.some((category) => category.code === code && category.enabled) ||
                        source?.category === code,
                    )
                    .map((code) => (
                      <button
                        type="button"
                        onClick={() => update('category', code)}
                        disabled={Boolean(source)}
                        aria-pressed={form.category === code}
                        key={code}
                      >
                        {categories.data?.find((item) => item.code === code)?.name || categoryNames[code]}
                      </button>
                    ))}
                </div>
                {errors.category && <small className="field-error">{errors.category}</small>}
                <Failure error={categories.error} retry={categories.reload} />
              </fieldset>
              {form.category === 'COMPETITION' && (
                <fieldset>
                  <legend>发布类型</legend>
                  <div className="choice-grid competition-types">
                    {['队伍招人', '个人求组队'].map((label, index) => (
                      <button
                        key={label}
                        type="button"
                        disabled={!!source}
                        aria-pressed={!!form.seeking === (index === 1)}
                        onClick={() => update('seeking', index === 1)}
                      >
                        {label}
                      </button>
                    ))}
                  </div>
                </fieldset>
              )}
              {text('title', form.seeking ? '求组队标题' : '招募标题', 40, false, true)}
              {text('description', form.seeking ? '个人经历与组队期望' : '活动说明', 2000, true, true)}
              <div className="composer-media">
                <small>{length(form.description)}/2000</small>
                <ImageUpload
                  label="活动图片（最多 3 张，每张原图不超过 20 MB）"
                  ids={form.asset_ids}
                  purpose="RECRUITMENT"
                  onPendingChange={(delta) => setUploads((count) => count + delta)}
                  onChange={(ids) => update('asset_ids', ids)}
                />
              </div>
            </div>
            <div className="composer-core">
              {form.seeking ? (
                <>
                  <div id="field-extra" className="seek-core">
                    {Object.entries({
                      name: '赛事名称',
                      role: '意向角色',
                    }).map(([key, label]) => (
                      <Field key={key} label={label} required>
                        <input
                          placeholder="请填写"
                          maxLength={200}
                          value={form.extra[key] || ''}
                          onChange={(e) => update('extra', { ...form.extra, [key]: e.target.value })}
                        />
                      </Field>
                    ))}
                    {errors.extra && <small className="field-error">{errors.extra}</small>}
                  </div>
                  {text('time_note', '可投入时间', 100, false, true)}
                </>
              ) : (
                <>
                  <PickerRow
                    label="活动时间"
                    value={time}
                    icon="clock"
                    error={errors.start_at || errors.end_at || errors.time_note}
                    onClick={() => setSheet('time')}
                  />
                  {source?.sessions?.length ? (
                    <div className="stack">
                      <strong>活动地点 · {source.sessions[0].location || source.location}</strong>
                      <small>可在队伍日程中单独调整某场地点，原有安排会保留。</small>
                      <Link className="link-button accent" to={'/me/calendar?team_id=' + source.id}>
                        选择场次更换地点
                      </Link>
                    </div>
                  ) : (
                    <PickerRow
                      label="活动地点"
                      value={place}
                      icon="pin"
                      error={errors.location}
                      onClick={() => setSheet('place')}
                    />
                  )}
                  <div id="field-capacity">
                    <Counter
                      label="招募人数"
                      value={remaining}
                      min={source ? Math.max(0, 2 - existing - reserved) : 1}
                      max={100 - existing - reserved}
                      onChange={(value) => update('capacity', value + existing + reserved)}
                    />
                    {(source || form.external_count > 0) && (
                      <small>
                        已有人数 {existing} · 还招 {remaining} 人
                        {reserved > 0 && ' · 候补预留 ' + reserved + ' 席'}
                      </small>
                    )}
                    {errors.capacity && <small className="field-error">{errors.capacity}</small>}
                  </div>
                </>
              )}
            </div>
            <details className="composer-group" id="composer-extra">
              <summary>
                {form.seeking ? '补充个人信息' : '补充招募信息'}
                <small>
                  {extraSummary ||
                    (form.seeking
                      ? '擅长技能、参赛目标、标签'
                      : (form.category && extraLabels[form.category]
                          ? categoryNames[form.category] + '需求、'
                          : '') + '参与要求、标签')}
                </small>
                <Icon name="down" />
              </summary>
              <div className="form-grid">
                {!form.seeking && extraLabels[form.category] && (
                  <ExtraFields
                    key={form.category}
                    name={
                      categories.data?.find((item) => item.code === form.category)?.name ||
                      categoryNames[form.category]
                    }
                    fields={
                      form.role_plan?.length
                        ? Object.fromEntries(
                            Object.entries(extraLabels[form.category]).filter(
                              ([key]) => key !== 'role' && key !== 'skills',
                            ),
                          )
                        : extraLabels[form.category]
                    }
                    values={form.extra}
                    error={errors.extra}
                    onChange={(values) => update('extra', values)}
                  />
                )}

                {form.seeking ? (
                  <div id="field-optionalExtra" className="form-grid">
                    {Object.entries({ skills: '擅长技能', goal: '参赛目标' }).map(([key, label]) => (
                      <Field key={key} label={label}>
                        <input
                          maxLength={200}
                          value={form.extra[key] || ''}
                          onChange={(e) => update('extra', { ...form.extra, [key]: e.target.value })}
                        />
                      </Field>
                    ))}
                    {errors.optionalExtra && <small className="field-error">{errors.optionalExtra}</small>}
                  </div>
                ) : (
                  text('requirements', '参与要求（选填）', 500, true)
                )}
                <div className="form-grid" style={{ marginTop: 12 }} id="field-tags">
                  <div className="tag-examples" role="group" aria-label="推荐标签">
                    {example.tags.map((tag) => {
                      const selected = payload.tags.includes(tag)
                      const next = selected
                        ? payload.tags.filter((item) => item !== tag)
                        : [...payload.tags, tag]
                      return (
                        <button
                          type="button"
                          key={tag}
                          aria-pressed={selected}
                          disabled={!selected && (next.length > 5 || next.join('、').length > 90)}
                          onClick={() => setTags(next.join('、'))}
                        >
                          {tag}
                        </button>
                      )
                    })}
                  </div>
                  <Field label="标签（用顿号或逗号分隔）" error={errors.tags}>
                    <input
                      placeholder="最多 5 个，每个不超过 15 字"
                      maxLength={90}
                      value={tags}
                      onChange={(e) => setTags(e.target.value)}
                    />
                  </Field>
                </div>
              </div>
            </details>
            <details className="composer-group" id="composer-settings">
              <summary>
                {form.seeking ? '发布设置' : '招募设置'}
                <small>{settingsSummary}</small>
                <Icon name="down" />
              </summary>
              <div className="form-grid">
                {form.seeking ? (
                  <>
                    {deadline} <small>默认展示 7 天，最长 90 天。找到队伍后，可单独关闭这条帖子。</small>
                    <label className="inline">
                      <input
                        type="checkbox"
                        checked={!!form.linked_card}
                        onChange={(e) => update('linked_card', e.target.checked)}
                      />
                      关联我的组队名片
                    </label>
                    <small>仅在名片已开启且对方有查看权限时展示。未开启名片也能收到竞赛队伍邀请。</small>
                  </>
                ) : (
                  <>
                    <Counter
                      label="已有队友"
                      min={0}
                      max={100 - form.capacity + form.external_count}
                      value={form.external_count}
                      onChange={(value) => update('external_count', value)}
                    />
                    {form.category === 'COMPETITION' && (
                      <RolePlan form={form} source={source} update={(roles) => update('role_plan', roles)} />
                    )}
                    {deadline}
                    <small>
                      {form.time_type === 'WEEKLY'
                        ? '招募截止仅决定还能否报名。留空默认至最后一场结束，最长 90 天。'
                        : form.time_type === 'FIXED'
                          ? '留空默认招募至活动结束，最长 90 天。'
                          : '留空默认在发布后 7 天截止，最长 90 天。'}
                    </small>
                    <Options
                      label="加入方式"
                      value={form.join_mode}
                      options={joinModes}
                      disabled={Boolean(source)}
                      update={(value) => update('join_mode', value)}
                    />
                    <Options
                      label="费用"
                      value={form.fee_type}
                      options={feeNames}
                      update={(value) => update('fee_type', value)}
                    />
                    {form.fee_type !== 'FREE' && text('fee_note', '费用项目及金额', 200, false, true)}
                  </>
                )}
                <Options
                  label="可见范围"
                  value={form.visibility}
                  options={visibilityNames}
                  update={(value) => update('visibility', value)}
                />
                {!source && !form.seeking && (
                  <div id="field-contacts" className="form-grid">
                    <p className="muted">
                      联系方式仅当前有权限的成员可见，请避免把账号或二维码放进公开内容。
                    </p>
                    <ContactFields
                      openPickerOnQr
                      contacts={form.contacts}
                      onChange={(value) => update('contacts', value)}
                      onPendingChange={(delta) => setUploads((count) => count + delta)}
                    />
                    {errors.contacts && <small className="field-error">{errors.contacts}</small>}
                  </div>
                )}
                {!source && !form.seeking && (
                  <TemplateTools key={templateRevision} payload={payload} origin={props.origin} />
                )}
              </div>
            </details>
            {sheet && (
              <ScheduleSheet
                kind={sheet}
                initial={form}
                source={source}
                errors={errors}
                close={() => setSheet(null)}
                apply={applySchedule}
              />
            )}
          </div>
        )}
      </main>
      {draftsOpen && <DraftPicker current={saved?.id} close={() => setDraftsOpen(false)} />}
      {savingTemplate && (
        <SaveTemplate
          payload={payload}
          initial={props.initial}
          close={() => setSavingTemplate(false)}
          done={() => {
            setSavingTemplate(false)
            setTemplateRevision((n) => n + 1)
          }}
        />
      )}
      <footer className="bottom-actions publish-actions">
        {!preview && !source && saved && !dirty && (
          <small className="save-status" role="status">
            已保存
          </small>
        )}
        {!preview && !source && !form.seeking && (
          <>
            {templateRevision > 0 && (
              <small className="save-status" role="status" key={templateRevision}>
                模板已保存
              </small>
            )}
            <button
              type="button"
              className="button"
              aria-haspopup="dialog"
              disabled={action.busy || uploads > 0}
              onClick={() => setSavingTemplate(true)}
            >
              保存为模板
            </button>
          </>
        )}
        {preview ? (
          <>
            <button type="button" className="button" disabled={action.busy} onClick={() => setPreview(false)}>
              返回编辑
            </button>
            <button
              type="button"
              className="button primary"
              disabled={
                action.busy ||
                !me?.verification.verified ||
                (!!source && (!impact || form.capacity < impact.minimum))
              }
              onClick={() => void action.run(publish)}
            >
              {action.busy ? '正在提交…' : source ? '确认更新' : '确认发布'}
            </button>
          </>
        ) : (
          <>
            {!source && (
              <button
                type="button"
                className="button"
                disabled={action.busy || uploads > 0}
                onClick={() =>
                  void action.run(async () => {
                    await save()
                  })
                }
              >
                保存草稿
              </button>
            )}
            <button
              type="button"
              className="button primary"
              disabled={action.busy || uploads > 0}
              onClick={() => void action.run(() => openPreview(Date.now(), setSheet))}
            >
              {source ? '预览并更新' : '预览并发布'}
            </button>
          </>
        )}
      </footer>
      {blocker.state === 'blocked' && (
        <Modal title="离开招募编辑" onClose={blocker.reset}>
          <p>{uploads > 0 ? '图片仍在上传。' : '当前还有未保存的修改。'}</p>
          <Failure error={action.error} />
          <div className="inline wrap">
            <button type="button" className="button" onClick={blocker.reset}>
              继续编辑
            </button>
            <button
              type="button"
              className="button danger"
              disabled={action.busy}
              onClick={() => {
                finishEditing()
                blocker.proceed()
              }}
            >
              放弃修改
            </button>
            {!source && (
              <button
                type="button"
                disabled={action.busy || uploads > 0}
                className="button primary"
                onClick={() =>
                  void action.run(async () => {
                    await save()
                    blocker.proceed()
                  })
                }
              >
                保存并离开
              </button>
            )}
          </div>
        </Modal>
      )}
    </>
  )
}

function ExtraFields({
  name,
  fields,
  values,
  error,
  onChange,
}: {
  name: string
  fields: Record<string, string>
  values: Record<string, string>
  error?: string
  onChange: (values: Record<string, string>) => void
}) {
  return (
    <div id="field-extra" className="form-grid">
      <strong>{name}需求（选填）</strong>
      {Object.entries(fields).map(([key, label]) => (
        <Field key={key} label={label}>
          <input
            maxLength={200}
            value={values[key] || ''}
            onChange={(e) => onChange({ ...values, [key]: e.target.value })}
          />
        </Field>
      ))}
      {error && <small className="field-error">{error}</small>}
    </div>
  )
}

function PickerRow({
  label,
  value,
  icon,
  error,
  onClick,
}: {
  label: string
  value: string
  icon: string
  error?: string
  onClick: () => void
}) {
  return (
    <div>
      <button
        type="button"
        className="composer-row"
        aria-label={label}
        aria-haspopup="dialog"
        aria-description={'必填，' + (value || '请选择')}
        aria-invalid={!!error}
        onClick={onClick}
      >
        <Icon name={icon} size={19} />
        {label}<b className="composer-required" aria-hidden="true">*</b>
        <span data-empty={!value}>{value || '请选择'}</span>
        <Icon name="chevron" size={16} />
      </button>
      {error && <small className="field-error">{error}</small>}
    </div>
  )
}

function Counter({
  label,
  value,
  min,
  max,
  onChange,
}: {
  label: string
  value: number
  min: number
  max: number
  onChange: (value: number) => void
}) {
  const [editing, setEditing] = useState<string | null>(null)
  return (
    <div className="composer-row">
      <Icon name="users" size={19} />
      {label}
      <div className="composer-counter">
        <button
          type="button"
          aria-label={'减少' + label}
          disabled={value <= min}
          onClick={() => onChange(value - 1)}
        >
          −
        </button>
        <input
          aria-label={label}
          type="number"
          inputMode="numeric"
          min={min}
          max={max}
          value={editing ?? value}
          onFocus={(e) => e.target.select()}
          onBlur={() => setEditing(null)}
          onChange={(e) => {
            const next = e.target.value
            setEditing(next === '' ? '' : null)
            if (next !== '') onChange(Math.max(min, Math.min(max, Math.trunc(Number(next)))))
          }}
        />
        <button
          type="button"
          aria-label={'增加' + label}
          disabled={value >= max}
          onClick={() => onChange(value + 1)}
        >
          ＋
        </button>
      </div>
    </div>
  )
}
