import { useState } from 'react'
import { Link } from 'react-router'
import { useCommand } from '../../shared/hooks'
import { type Recruitment } from '../../shared/model'
import { Modal } from '../../shared/ui/Modal'
import { ReasonModal } from '../../shared/ui/ReasonModal'

export function Manage({
  team,
  close,
  changed,
}: {
  team: Recruitment
  close: () => void
  changed: () => void
}) {
  const command = useCommand()
  const [choice, setChoice] = useState<[string, string]>()
  const actions: [string, string][] = [
    ...(team.recruit_status === 'OPEN' ? [['pause', '暂停招募'] as [string, string]] : []),
    ...(team.capabilities.can_resume ? [['resume', '恢复招募'] as [string, string]] : []),
    ...(team.recruit_status !== 'CLOSED'
      ? [['close', team.seeking ? '关闭求组队' : '关闭招募'] as [string, string]]
      : []),
    ['end', '结束活动'],
    ['cancel', '取消活动'],
  ]
  const path = '/recruitments/' + team.id
  if (choice)
    return (
      <ReasonModal
        title={choice[1]}
        caption={'确认' + choice[1]}
        required={choice[0] === 'cancel'}
        close={() => setChoice(undefined)}
        submit={async (reason) => {
          await command(path + '/' + choice[0], { version: team.version, reason })
          close()
          changed()
        }}
      />
    )
  return (
    <Modal title={team.seeking ? '管理求组队' : '管理招募'} onClose={close}>
      <div className="form-grid">
        {team.capabilities.can_edit && (
          <Link className="button" to={path + '/edit'}>
            编辑招募
          </Link>
        )}
        {!team.seeking && (
          <>
            <Link className="button" to={path + '/applications'}>
              处理加入申请
            </Link>
            <Link className="button" to={path + '/members'}>
              管理成员
            </Link>
          </>
        )}
        {actions.map(([action, label]) => (
          <button
            className={'button ' + (['cancel', 'end', 'close'].includes(action) ? 'danger' : '')}
            key={action}
            onClick={() => setChoice([action, label])}
          >
            {label}
          </button>
        ))}
      </div>
    </Modal>
  )
}
