import { useState } from 'react'
import { useAction, useCommand } from '../../shared/hooks'
import { slotLabel, type Slot } from '../../shared/model'
import { Failure } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Modal } from '../../shared/ui/Modal'
import type { Detail } from './model'

type Preview = {
  token: string
  members: number
  reconfirm: number
  applications: number
  invitations: number
  waiters: number
  changes: (Slot & { id: string; location: string; moved: boolean; reconfirm: number; leave: number })[]
}

export function PlaceChange({
  snapshot,
  close,
  changed,
}: {
  snapshot: Detail
  close: () => void
  changed: () => void
}) {
  const [scope, setScope] = useState('ONE')
  const [location, setLocation] = useState(snapshot.team.location)
  const [kind, setKind] = useState(snapshot.team.location_type)
  const [note, setNote] = useState(snapshot.meeting_note || '')
  const [preview, setPreview] = useState<Preview>()
  const command = useCommand()
  const action = useAction()
  const path = '/occurrences/' + snapshot.id
  const data = {
    scope,
    version: snapshot.version,
    team_version: snapshot.team.version,
    location: location.trim(),
    location_type: kind,
    note_only:
      note !== (snapshot.meeting_note || '') &&
      location.trim() === snapshot.team.location &&
      kind === snapshot.team.location_type,
    ...(note !== (snapshot.meeting_note || '') && { meeting_note: note.trim() }),
  }
  const place = location.trim() || '线上'
  const moved = preview?.changes.some((row) => row.moved)
  async function save() {
    if (!data.note_only && /(?:^|\D)1[3-9]\d{9}(?:$|\D)/u.test(location))
      throw new Error('活动地点对外展示，请移除手机号。')
    if (!preview) {
      setPreview(await command<Preview>(path + '/preview-location', data))
      return
    }
    try {
      await command(path + '/location', { ...data, preview_token: preview.token })
      changed()
    } catch (error) {
      setPreview(undefined)
      throw error
    }
  }
  return (
    <Modal title={preview ? '核对地点变更' : '更换地点'} onClose={close} closeDisabled={action.busy}>
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          void action.run(save)
        }}
      >
        <strong>{snapshot.team.title}</strong>
        {!preview ? (
          <>
            <span>
              {slotLabel(snapshot, true)} · {snapshot.team.location}
            </span>
            {snapshot.team.time_type === 'WEEKLY' && (
              <Field label="生效范围">
                <select value={scope} onChange={(e) => setScope(e.target.value)}>
                  <option value="ONE">仅本场</option>
                  <option value="FUTURE">本场及以后</option>
                </select>
              </Field>
            )}
            <Field label="活动方式">
              <select value={kind} onChange={(e) => setKind(e.target.value)}>
                <option value="OFFLINE">线下</option>
                <option value="ONLINE">线上</option>
              </select>
            </Field>
            <Field label="活动地点">
              <input
                value={location}
                minLength={2}
                maxLength={100}
                required={kind === 'OFFLINE'}
                onChange={(e) => setLocation(e.target.value)}
              />
            </Field>
            <Field label="成员集合说明">
              <textarea
                value={note}
                maxLength={200}
                rows={2}
                placeholder="如东门集合，仅当前成员可见"
                onChange={(e) => setNote(e.target.value)}
              />
            </Field>
            <small>更改公开地点或活动方式后，已确认的成员需要重新回应。仅更新集合说明时保留出席记录。</small>
            {data.note_only && scope === 'FUTURE' && <p>保留各场原有地点和活动方式，仅更新集合说明。</p>}
          </>
        ) : (
          <>
            <strong>
              {scope === 'ONE' ? '仅本场' : '本场及以后'} · 变更 {preview.changes.length} 场
            </strong>
            {preview.changes.map((row) => (
              <div className="banner" key={row.id}>
                <strong>{slotLabel(row, true)}</strong>
                <p>
                  {row.moved
                    ? (row.location_type === 'ONLINE' ? '线上 · ' : '线下 · ') +
                      row.location +
                      ' → ' +
                      (kind === 'ONLINE' ? '线上 · ' : '线下 · ') +
                      place
                    : '仅更新集合说明'}
                </p>
                <small>
                  {row.reconfirm} 人需重新确认 · 保留 {row.leave} 人请假
                </small>
              </div>
            ))}
            {data.meeting_note !== undefined && <p>成员集合说明 · {data.meeting_note || '清空'}</p>}
            <p>
              通知 {preview.members} 位其他成员 · 共 {preview.reconfirm} 人需重新确认出席
            </p>
            {moved && (
              <small>
                需确认新条件的申请 {preview.applications} 份、邀请 {preview.invitations} 封、候补{' '}
                {preview.waiters} 人。已下载的日历需重新导出。
              </small>
            )}
            <button
              className="button"
              type="button"
              onClick={() => setPreview(undefined)}
              disabled={action.busy}
            >
              返回修改
            </button>
          </>
        )}
        <Failure error={action.error} />
        <button className="button primary" disabled={action.busy}>
          {preview ? '确认更换' : '预览变更'}
        </button>
      </form>
    </Modal>
  )
}
