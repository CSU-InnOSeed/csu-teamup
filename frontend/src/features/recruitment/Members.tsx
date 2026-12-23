import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { query } from '../../shared/api'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import { type Member, type Recruitment } from '../../shared/model'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Header, Section } from '../../shared/ui/Layout'
import { Avatar } from '../../shared/ui/Media'
import { Modal } from '../../shared/ui/Modal'
import { ReasonModal } from '../../shared/ui/ReasonModal'
import { CaptainOffer, RespondRole } from './RoleOffers'
import { RoleSummary } from './RoleChoices'

export type Transfer = {
  server_time?: string
  id: string
  from_user: string
  to_user: string
  status: string
  version: number
  expires_at: string
  recruitment_id: string
}
export function Members() {
  const { id } = useParams()
  const path = '/recruitments/' + id
  const team = useResource<Recruitment>(path)
  const members = useResource<Member[]>(path + '/members')
  const [remove, setRemove] = useState<Member>()
  const [transfer, setTransfer] = useState<Member>()
  const [record, setRecord] = useState<Transfer>()
  const action = useAction()
  const command = useCommand()
  return (
    <>
      <Header title="队伍成员" back={path} />
      <main className="page stack">
        <Failure
          error={team.error || members.error}
          retry={() => {
            team.reload()
            members.reload()
          }}
        />
        <Failure error={action.error} />
        {members.loading && <Skeleton count={1} />}
        {team.data && <RoleSummary team={team.data} />}
        {record && (
          <Link className="banner" to={'/transfers/' + record.id}>
            转让邀请已发送，查看进度 ›
          </Link>
        )}
        {members.data?.map((item) => (
          <Section key={item.user_id}>
            <div className="spread">
              <Link className="inline" to={query('/users/' + item.user_id, { context: id })}>
                <Avatar person={item.profile} context={id} />
                {item.profile.nickname}
              </Link>
              <span className="badge">{item.role === 'OWNER' ? '发起人' : '成员'}</span>
            </div>
            {team.data?.role_availability && (
              <>
                <p>
                  当前分工 ·{' '}
                  {team.data.role_availability.find((r) => r.id === item.role_id)?.name || '暂不分岗'}
                </p>
                {team.data.capabilities.can_edit && item.role !== 'OWNER' && (
                  <CaptainOffer
                    source={members}
                    member={item}
                    team={team.data}
                    reload={() => {
                      team.reload()
                      members.reload()
                    }}
                  />
                )}
                {!team.data.capabilities.can_manage && item.role_offer && (
                  <RespondRole
                    source={members}
                    offer={item.role_offer}
                    key={item.role_offer.id}
                    team={team.data}
                    reload={() => {
                      team.reload()
                      members.reload()
                    }}
                  />
                )}
              </>
            )}
            {team.data?.capabilities.can_manage &&
              team.data.activity_status === 'ACTIVE' &&
              item.role !== 'OWNER' &&
              !item.left_at && (
                <div className="inline wrap">
                  <button className="link-button" onClick={() => setRemove(item)}>
                    移除成员
                  </button>
                  {team.data.capabilities.can_edit && item.profile.verified && (
                    <button className="link-button accent" onClick={() => setTransfer(item)}>
                      发起转让
                    </button>
                  )}
                </div>
              )}
          </Section>
        ))}
        {remove && (
          <ReasonModal
            title={'移除 ' + remove.profile.nickname}
            caption="确认移除"
            required
            close={() => setRemove(undefined)}
            submit={async (reason) => {
              await command(path + '/members/' + remove.user_id + '/remove', { reason })
              setRemove(undefined)
              members.reload()
              team.reload()
            }}
          />
        )}
        {transfer && (
          <Modal title="发起负责人转让" onClose={() => setTransfer(undefined)}>
            <p>将负责人转让给 {transfer.profile.nickname}，对方需在有效期内接收并设置联系入口。</p>
            <Failure error={action.error} />
            <button
              className="button primary"
              disabled={action.busy}
              onClick={() =>
                void action.run(async () => {
                  setRecord(
                    await command<Transfer>(path + '/transfers', {
                      user_id: transfer.user_id,
                      version: team.data?.version,
                    }),
                  )
                  setTransfer(undefined)
                })
              }
            >
              发送转让邀请
            </button>
          </Modal>
        )}
      </main>
    </>
  )
}
