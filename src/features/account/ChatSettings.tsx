import { useState } from 'react'
import { student } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { Failure } from '../../shared/ui/Feedback'
import { Section } from '../../shared/ui/Layout'

export function ChatSettings() {
  const [open, setOpen] = useState(false)
  const path = '/me/chat-settings'
  const settings = useResource<{ allow_strangers: boolean }>(path)
  const users = useResource<{ id: string; nickname: string }[]>(open ? '/me/blocked-users' : null)
  const action = useAction()
  return (
    <Section title="私聊与黑名单" className="stack">
      <Failure error={settings.error} retry={settings.reload} />
      <label className="inline">
        <input
          type="checkbox"
          checked={settings.data?.allow_strangers ?? false}
          disabled={!settings.data || action.busy}
          onChange={(e) => {
            const allow_strangers = e.currentTarget.checked
            void action.run(async () => {
              await student.getJson(path, { method: 'PUT', body: { allow_strangers } })
              settings.reload()
            })
          }}
        />
        允许陌生人私聊
      </label>
      <small>关闭后，仅同队成员和有效待审申请双方能在对应招募中联系你。拉黑始终生效。</small>
      <button className="link-button accent" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? '收起黑名单' : '管理黑名单'}
      </button>
      {open && (
        <>
          <Failure error={users.error} retry={users.reload} />
          {users.data?.length === 0 && <small>还没有拉黑的用户</small>}
          {users.data?.map((user) => (
            <div key={user.id} className="spread">
              <span>{user.nickname}</span>
              <button
                className="button"
                disabled={action.busy}
                onClick={() =>
                  void action.run(async () => {
                    await student.getJson('/me/blocked-users/' + user.id, { method: 'DELETE' })
                    users.reload()
                  })
                }
              >
                解除拉黑
              </button>
            </div>
          ))}
        </>
      )}
      <Failure error={action.error} />
    </Section>
  )
}
