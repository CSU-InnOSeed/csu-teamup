import { useState } from 'react'
import { useAction, useCommand } from '../../shared/hooks'
import { useDeadlines, type DeadlineSource } from '../../shared/useDeadlines'
import {
  dateLabel,
  type Application,
  type Member,
  type RoleOffer,
  type TeamSummary,
} from '../../shared/model'
import { Failure } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Modal } from '../../shared/ui/Modal'
import { AdmissionConflicts, InvitationTerms } from './AdmissionTerms'
import { RoleChoice, RoleSummary } from './RoleChoices'
import { offeredRoles } from './roles'

const results: Record<string, string> = {
  ACCEPTED: '已接受',
  DECLINED: '已拒绝，原分工或申请保留',
  WITHDRAWN: '提议已撤回',
  EXPIRED: '提议已过期',
  INVALIDATED: '提议已失效',
  FULL: '未能调剂，目标岗位已齐或已留位',
}

type Props = {
  team: TeamSummary
  reload: () => void
  source: DeadlineSource & { error?: Error }
}

function useOfferStatus(offer: RoleOffer | undefined, source: Props['source']) {
  const remaining = useDeadlines(offer?.status === 'PENDING' ? [offer] : undefined, source)
  return offer?.status === 'PENDING' && remaining(offer) <= 0 ? 'EXPIRED' : offer?.status
}

export function CaptainOffer({
  team,
  application,
  member,
  reload,
  source,
}: Props & { application?: Application; member?: Member }) {
  const [open, setOpen] = useState(false)
  const [id, setID] = useState('')
  const [message, setMessage] = useState('')
  const action = useAction()
  const command = useCommand()
  const offer = application?.role_offer || member?.role_offer
  const status = useOfferStatus(offer, source)
  if (!team.role_availability?.length) return null
  const roles = offeredRoles(team)
  const from = application?.role_id || member?.role_id || 'general'
  const fromName = roles.find((r) => r.id === from)?.name || application?.intended_role || '暂不分岗'
  const target = roles.find((r) => r.id === id)
  const proposal = member ? '提出转岗' : '提议调剂'
  const canPropose =
    roles.some((r) => r.id !== from && r.remaining > 0) &&
    (!!member || (application?.status === 'PENDING' && application.flexible && team.status === 'OPEN'))
  return (
    <div className="stack">
      {application?.status === 'PENDING' && (
        <small>{application.flexible ? '愿意收到调剂提议' : '未选择调剂'}</small>
      )}
      {offer && status && (
        <div className="banner stack">
          <span>
            {offer.from_name} → {offer.to_name} · {results[status] || '等本人回应'}
          </span>
          {status === 'PENDING' && (
            <>
              <small>
                {offer.message} · {dateLabel(offer.expires_at, true)} 截止
              </small>
              <button
                type="button"
                className="button"
                disabled={action.busy}
                onClick={() =>
                  void action.run(async () => {
                    await command('/role-offers/' + offer.id + '/withdraw')
                    reload()
                  })
                }
              >
                撤回提议
              </button>
            </>
          )}
        </div>
      )}
      {!open && <Failure error={action.error} />}
      {status !== 'PENDING' && canPropose && (
        <div>
          <button
            type="button"
            className="button"
            onClick={() => {
              action.clear()
              setOpen(true)
            }}
          >
            {proposal}
          </button>
        </div>
      )}
      {open && (
        <Modal title={proposal} closeDisabled={action.busy} onClose={() => setOpen(false)}>
          <form
            className="form-grid"
            onSubmit={(e) => {
              e.preventDefault()
              void action.run(async () => {
                try {
                  await command('/recruitments/' + team.id + '/role-offers', {
                    version: team.version,
                    application_id: application?.id,
                    membership_id: member?.id,
                    to_id: id,
                    message,
                  })
                  setOpen(false)
                  setMessage('')
                  setID('')
                } finally {
                  reload()
                }
              })
            }}
          >
            <RoleSummary team={team} />
            <RoleChoice
              team={team}
              label="建议岗位"
              selected={id}
              update={setID}
              availableOnly
              exclude={from}
            />
            <Field label="工作说明" required>
              <textarea
                required
                maxLength={300}
                rows={3}
                value={message}
                onChange={(e) => setMessage(e.target.value)}
              />
            </Field>
            {target && (
              <div className="banner stack">
                <strong>
                  {fromName} → {target.name}
                </strong>
                {target.skills && <small>技能要求 · {target.skills}</small>}
                <p className="article">{message}</p>
                {member
                  ? '本人同意且仍有空位后转岗，原分工同时释放。'
                  : '对方同意且仍有名额即加入，本次不留位。'}
              </div>
            )}
            <Failure error={action.error} />
            <button
              className="button primary"
              disabled={action.busy || !target?.remaining || !message.trim()}
            >
              发送提议
            </button>
          </form>
        </Modal>
      )}
    </div>
  )
}

export function RespondRole({ team, offer, reload, source }: Props & { offer: RoleOffer }) {
  const action = useAction()
  const command = useCommand()
  const status = useOfferStatus(offer, source) || offer.status
  const [agreedToken, setAgreedToken] = useState<string>()
  const member = !!offer.membership_id
  const terms = offer.terms
  const agreed = !!terms?.review_token && agreedToken === terms.review_token
  const mustCheck = !member && (terms?.fee_confirmation || !!terms?.conflicts?.length)
  function respond(decision: 'accept' | 'decline') {
    void action.run(async () => {
      try {
        await command('/role-offers/' + offer.id + '/' + decision, {
          to_id: offer.to_id,
          terms_version: offer.terms_version,
          review_token: terms?.review_token,
          confirm_fee: agreed,
          confirm_terms: true,
          confirm_conflict: agreed,
        })
      } finally {
        reload()
      }
    })
  }
  return (
    <div className="banner stack">
      <strong>
        {member ? '转岗' : '调剂'} · {offer.from_name} → {offer.to_name}
      </strong>
      {status !== 'PENDING' ? (
        <p>{results[status]}</p>
      ) : (
        <>
          <p className="article">{offer.message}</p>
          <p>技能要求 · {offer.skills || '无额外要求'}</p>
          {terms && !member && (
            <>
              <InvitationTerms offer terms={terms} team={team} />
              <AdmissionConflicts terms={terms} />
            </>
          )}
          <p>
            {dateLabel(offer.expires_at, true)} 截止 ·{' '}
            {member ? '拒绝或过期时保留原分工' : '拒绝后保留原申请与留言，撤回调剂意愿'}
          </p>
          {mustCheck && (
            <label className="check-label">
              <input
                type="checkbox"
                checked={agreed}
                onChange={(e) => setAgreedToken(e.target.checked ? terms?.review_token : undefined)}
              />
              我已核对费用和时间冲突，仍愿意加入
            </label>
          )}
          <Failure error={action.error} />
          <div className="inline wrap">
            <button
              type="button"
              className="button primary"
              disabled={
                action.busy ||
                !!source.error ||
                (!member && (!terms?.review_token || team.status === 'PAUSED')) ||
                (mustCheck && !agreed)
              }
              onClick={() => respond('accept')}
            >
              {member ? '接受转岗' : '接受调剂并加入'}
            </button>
            <button
              type="button"
              className="button"
              disabled={action.busy}
              onClick={() => respond('decline')}
            >
              {member ? '拒绝转岗' : '拒绝调剂'}
            </button>
          </div>
        </>
      )}
    </div>
  )
}
