import { useEffect, useState } from 'react'
import { Link } from 'react-router'
import { event, query, student } from '../../shared/api'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import { contactNames, type Contact, type Recruitment, validContacts } from '../../shared/model'
import { Failure } from '../../shared/ui/Feedback'
import { Icon } from '../../shared/ui/Icon'
import { SecureImage } from '../../shared/ui/Media'
import { Modal } from '../../shared/ui/Modal'
import { ContactFields } from './ContactFields'

type ContactProps = { team: Recruitment; changed: () => void }
type ContactList = (Contact & { id: string })[]

export type ContactPhase = 'open' | 'closing' | 'closed'

export function ContactsPanel({
  team,
  changed,
  phase,
  setPhase,
}: ContactProps & { phase: ContactPhase; setPhase: (phase: ContactPhase) => void }) {
  const open = phase === 'open'
  const path = '/recruitments/' + team.id + '/contacts'
  const internal = team.contact_mode === 'IN_APP'
  // Details and contacts may refresh in either order. Never pair an older
  // response with a newer version when the owner starts editing.
  const contacts = useResource<ContactList>(
    phase === 'closed' || internal ? null : query(path, { version: team.version }),
    student,
    30000,
  )
  const expanded = open && !contacts.loading

  useEffect(() => {
    if (phase !== 'closing') return
    const timer = window.setTimeout(() => setPhase('closed'), 180)
    return () => window.clearTimeout(timer)
  }, [phase, setPhase])

  if (internal)
    return team.capabilities.can_edit ? (
      <ContactContent
        key={'chat-' + team.version}
        team={team}
        changed={changed}
        contacts={contacts}
        path={path}
      />
    ) : (
      <small>本队仅站内联系</small>
    )
  return (
    <div className="contacts-disclosure">
      <button
        className="button primary"
        aria-expanded={expanded}
        aria-controls="team-contacts"
        onClick={() => {
          if (!open) {
            event('contact_opened', team.id)
            setPhase('open')
          } else {
            const instant = contacts.loading || window.matchMedia('(prefers-reduced-motion: reduce)').matches
            setPhase(instant ? 'closed' : 'closing')
          }
        }}
      >
        <Icon name={open ? 'eye-off' : 'eye'} size={18} />
        {open ? (contacts.loading ? '正在加载联系方式…' : '收起联系方式') : '查看联系方式'}
      </button>
      <div id="team-contacts" className="contacts-reveal" inert={!expanded}>
        <div>
          {phase !== 'closed' && (
            <ContactContent team={team} changed={changed} contacts={contacts} path={path} />
          )}
        </div>
      </div>
    </div>
  )
}

function ContactContent({
  team,
  changed,
  contacts,
  path,
}: ContactProps & { contacts: ReturnType<typeof useResource<ContactList>>; path: string }) {
  const [editing, setEditing] = useState<Contact[]>()
  const [editVersion, setEditVersion] = useState(team.version)
  const [copied, setCopied] = useState('')
  const [qr, setQr] = useState<Contact>()
  const [uploads, setUploads] = useState(0)
  const action = useAction()
  const command = useCommand()
  return (
    <section aria-label="队伍联系方式" className="team-contacts">
      <Failure error={contacts.error} retry={contacts.reload} />
      {!contacts.error && contacts.data?.length === 0 && <small>暂未添加联系方式</small>}
      {contacts.error
        ? null
        : contacts.data?.map((item) => (
            <div className="contact-row" key={item.id}>
              <div className="contact-heading">
                <h3>{contactNames[item.type]}</h3>
                <Link
                  className="link-button"
                  aria-label={'举报此联系入口：' + contactNames[item.type]}
                  to={query('/reports/new', {
                    object_type: 'CONTACT',
                    object_id: item.id,
                    context_id: team.id,
                  })}
                >
                  <Icon name="flag" size={14} />
                  举报
                </Link>
              </div>
              {item.value && (
                <div className="contact-value">
                  <span>{item.value}</span>
                  <button
                    className="link-button accent"
                    onClick={() =>
                      void action.run(async () => {
                        await navigator.clipboard.writeText(item.value || '')
                        setCopied(item.id)
                        event('contact_copied', team.id, item.type)
                      })
                    }
                  >
                    <Icon name={copied === item.id ? 'check' : 'clipboard'} size={16} />
                    {copied === item.id ? '已复制' : '复制'}
                  </button>
                </div>
              )}
              {item.asset_id && (
                <button className="button" onClick={() => setQr(item)}>
                  查看二维码
                </button>
              )}
              {item.note && <small>{item.note}</small>}
            </div>
          ))}
      <Failure error={action.error} />
      {!contacts.error && team.capabilities.can_edit && (team.contact_mode === 'IN_APP' || contacts.data) && (
        <button
          className="button"
          onClick={() => {
            action.clear()
            setEditVersion(team.version)
            setEditing(
              contacts.data?.map(({ type, value, asset_id, note }) => ({ type, value, asset_id, note })) ||
                [],
            )
          }}
        >
          {team.contact_mode === 'IN_APP' ? '管理联系入口' : '更新联系入口'}
        </button>
      )}
      {editing && (
        <Modal title="更新联系入口" onClose={() => setEditing(undefined)} closeDisabled={action.busy}>
          <div className="form-grid">
            {editVersion !== team.version && (
              <p className="banner" role="alert">
                队伍信息有更新，请关闭后重新核对联系入口。
              </p>
            )}
            <ContactFields
              contacts={editing}
              onChange={setEditing}
              onPendingChange={(delta) => setUploads((count) => count + delta)}
            />
            <Failure error={action.error} />
            <button
              className="button primary"
              disabled={
                action.busy ||
                editVersion !== team.version ||
                uploads > 0 ||
                (!!editing.length && !validContacts(editing))
              }
              onClick={() =>
                void action.run(async () => {
                  await command(
                    path,
                    {
                      version: editVersion,
                      contacts: editing,
                      contact_mode: editing.length ? 'EXTERNAL' : 'IN_APP',
                    },
                    'PUT',
                  )
                  setEditing(undefined)
                  if (editing.length && team.contact_mode !== 'IN_APP') contacts.reload()
                  changed()
                })
              }
            >
              保存联系入口
            </button>
          </div>
        </Modal>
      )}
      {qr?.asset_id && !contacts.error && (
        <Modal title={contactNames[qr.type]} onClose={() => setQr(undefined)}>
          <SecureImage
            path={'/assets/' + qr.asset_id + '/content'}
            alt={contactNames[qr.type]}
            className="asset-photo"
          />
          <button
            className="button"
            onClick={() =>
              void action.run(async () => {
                const image = await student.blob('/assets/' + qr.asset_id + '/content')
                const url = URL.createObjectURL(image)
                const download = Object.assign(document.createElement('a'), {
                  href: url,
                  download: '组队联系二维码.' + (image.type.split('/')[1] || 'png'),
                })
                download.click()
                window.setTimeout(() => URL.revokeObjectURL(url), 1000)
              })
            }
          >
            保存二维码
          </button>
          <Failure error={action.error} />
        </Modal>
      )}
    </section>
  )
}
