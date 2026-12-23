import { useState } from 'react'
import { useNavigate } from 'react-router'
import { student } from '../../shared/api'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import type { Preferences } from '../account/NotificationSettings'
import { dateLabel, type TeamSummary } from '../../shared/model'
import { Failure } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { RoleChoice, RoleSummary } from '../recruitment/RoleChoices'
import { Modal } from '../../shared/ui/Modal'

export function WaitButton({
  team,
  convert,
  role,
  reload,
  label,
  onOpen,
  refreshError,
  refresh,
}: {
  team: TeamSummary
  convert?: string
  role?: string
  reload: () => void
  label?: string
  onOpen?: () => void
  refreshError?: Error
  refresh?: () => void
}) {
  const [open, setOpen] = useState(false)
  const act = useAction()
  const command = useCommand()
  const navigate = useNavigate()
  const direct = team.join_mode === 'DIRECT'
  const path = '/me/notification-preferences'
  const settings = useResource<Preferences>(open ? path : null)
  const [retry, setRetry] = useState<{ id: string; offers: boolean }>()
  function finish(id: string) {
    reload()
    navigate('/me/applications?tab=waitlist&focus=' + id)
  }
  async function saveEmail(id: string, offers: boolean) {
    try {
      const latest = await student.getJson<Preferences>(path)
      if (latest.offers !== offers)
        await student.getJson(path, { method: 'PUT', body: { ...latest, offers } })
      finish(id)
    } catch {
      setRetry({ id, offers })
    }
  }
  return (
    <>
      <button
        type="button"
        className="button primary"
        onClick={() => {
          onOpen?.()
          act.clear()
          setOpen(true)
        }}
      >
        {label || (convert ? '转为候补' : '加入候补')}
      </button>
      {retry ? (
        <Modal title="已登记候补" closeDisabled={act.busy} onClose={() => finish(retry.id)}>
          <p role="status">邮件偏好保存失败。你已在候补队列中，站内提醒正常。</p>
          <button
            className="button primary"
            type="button"
            aria-busy={act.busy}
            disabled={act.busy}
            onClick={() => void act.run(() => saveEmail(retry.id, retry.offers))}
          >
            {act.busy ? '保存邮件设置中…' : '仅重试邮件设置'}
          </button>
          <button className="button" disabled={act.busy} onClick={() => finish(retry.id)}>
            查看候补
          </button>
        </Modal>
      ) : (
        open && (
          <Modal title="登记候补" onClose={() => setOpen(false)} closeDisabled={act.busy}>
            <form
              className="form-grid"
              onSubmit={(e) => {
                e.preventDefault()
                if (act.busy || refreshError) return
                const fields = new FormData(e.currentTarget)
                void act.run(async () => {
                  const result = await command<{ id: string }>('/recruitments/' + team.id + '/waitlist', {
                    version: team.version,
                    convert_id: convert,
                    role: fields.get('role') || '',
                    role_id: fields.get('role_id') || undefined,
                    skills: String(fields.get('skills') || '')
                      .split(/[,，、]/)
                      .map((x) => x.trim())
                      .filter(Boolean),
                  })
                  const offers = fields.has('offers')
                  if (settings.data && !settings.error && settings.data.offers !== offers)
                    await saveEmail(result.id, offers)
                  else finish(result.id)
                })
              }}
            >
              <strong>{team.title}</strong>
              <p>
                {direct ? '有空位时按登记顺序通知。' : '有空位时由队长挑选。'}收到邀约后最多保留 30
                分钟，临近截止可能更短。
              </p>
              <small>
                站内提醒已开启，可在「消息」的「待处理」中确认。邮件提醒需绑定邮箱，并遵循免打扰设置。
              </small>
              <div className="wait-preferences">
                <label className="check-label" aria-busy={settings.loading} aria-hidden={!!settings.error}>
                  <input
                    key={settings.data ? 'loaded' : 'loading'}
                    type="checkbox"
                    name="offers"
                    defaultChecked={settings.data?.offers}
                    disabled={act.busy || !settings.data || !!settings.error}
                  />
                  为本次和今后的候补邀约开启邮件提醒
                </label>
                {settings.error && (
                  <div role="alert">
                    邮件设置读取失败
                    <button type="button" className="link-button accent" disabled={act.busy} onClick={settings.reload}>
                      重试
                    </button>
                  </div>
                )}
              </div>
              <small role="status">
                {settings.loading ? '读取中，登记将沿用原偏好。' : '未修改时沿用原偏好。'}
              </small>
              <p>招募截止 · 北京时间 {dateLabel(team.deadline, true)}</p>
              {convert && (
                <p className="banner">
                  转候补将结束本次申请，暂时保留的标记也会清除。关闭此窗口可保留原申请。
                </p>
              )}
              <fieldset className="form-grid wait-fields" disabled={act.busy}>
                {team.role_availability && (
                  <>
                    <RoleSummary team={team} />
                    <RoleChoice team={team} label="候补角色" />
                    {direct && <small>只按所选岗位的空位顺序补位，其他岗位空出时保留原顺位。</small>}
                  </>
                )}
                {!direct && (
                  <>
                    <small>以下内容仅向现任队长展示，可留空。</small>
                    {!team.role_availability && (
                      <Field label="候补角色">
                        <input name="role" defaultValue={role} maxLength={30} />
                      </Field>
                    )}
                    <Field label="候补技能（逗号分隔）">
                      <input name="skills" maxLength={210} />
                    </Field>
                  </>
                )}
              </fieldset>
              <Failure error={refreshError || act.error} retry={refreshError ? refresh : undefined} />
              <button type="submit" className="button primary" aria-busy={act.busy} disabled={act.busy || !!refreshError}>
                {act.busy ? '登记中…' : '确认登记候补'}
              </button>
            </form>
          </Modal>
        )
      )}
    </>
  )
}
