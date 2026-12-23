import { useEffect, useState } from 'react'
import { student } from '../../shared/api'
import { useAction } from '../../shared/hooks'
import { type Me, type Profile } from '../../shared/model'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { ImageUpload } from '../../shared/ui/ImageUpload'
import { Header, Section } from '../../shared/ui/Layout'

export function ProfilePage({ me, reload }: { me?: Me; reload: () => void }) {
  return (
    <>
      <Header title="个人资料" back="/me" />
      <main className="page">
        {me ? (
          <ProfileForm key={me.account.id} profile={me.account} reload={reload} />
        ) : (
          <Skeleton count={1} />
        )}
      </main>
    </>
  )
}
function ProfileForm({ profile, reload }: { profile: Profile; reload: () => void }) {
  const [editing, setEditing] = useState(false)
  const request = useAction()
  const next = profile.nickname_next_at
  const [now, setNow] = useState(Date.now)
  const locked = !!next && Date.parse(next) > now
  useEffect(() => {
    const delay = next ? Date.parse(next) - Date.now() : 0
    if (!locked) return
    const timer = setTimeout(() => setNow(Date.now()), Math.max(delay, 0) + 1)
    return () => clearTimeout(timer)
  }, [next, locked, now])
  const [avatar, setAvatar] = useState(
    profile.avatar_id && profile.avatar_id !== '0' ? [profile.avatar_id] : [],
  )
  const [done, setDone] = useState(false)
  const [uploads, setUploads] = useState(0)
  const action = useAction()
  return (
    <Section>
      <div className="form-grid">
        <Field label="用户名">
          <input readOnly value={profile.username || '未设置'} />
        </Field>
        {profile.pending_username ? (
          <p role="status">已申请改为「{profile.pending_username}」，审核通过前请继续使用原用户名登录。</p>
        ) : profile.username && (
          <>
            {profile.username_rejected && <p role="status">上次用户名修改申请未通过，可重新申请。</p>}
            <button type="button" className="link-button accent" onClick={() => setEditing(!editing)}>
              {editing ? '取消' : '申请修改用户名'}
            </button>
            {editing && (
              <form className="form-grid" onSubmit={(event) => {
                event.preventDefault()
                const username = String(new FormData(event.currentTarget).get('username')).trim()
                void request.run(async () => {
                  await student.getJson('/me/username-requests', { method: 'POST', body: { username } })
                  setEditing(false)
                  reload()
                })
              }}>
                <Field label="新用户名" required>
                  <input name="username" required pattern="[A-Za-z][A-Za-z0-9_]{2,19}" maxLength={20}
                    placeholder="字母开头，3–20 位字母、数字或下划线" />
                </Field>
                <small>管理员审核通过后，请使用新用户名或邮箱登录。</small>
                <Failure error={request.error} />
                <button className="button primary" disabled={request.busy}>提交审核</button>
              </form>
            )}
          </>
        )}
      </div>
      <form
        className="form-grid"
        onSubmit={(event) => {
          event.preventDefault()
          const data = new FormData(event.currentTarget)
          const items = (key: string) =>
            String(data.get(key) || '')
              .split(/[、，,]/u)
              .map((item) => item.trim())
              .filter(Boolean)
          void action.run(async () => {
            setDone(false)
            const interests = items('interests')
            const skills = items('skills')
            for (const [label, tags] of [['兴趣', interests], ['技能', skills]] as const) {
              if (tags.length > 5) throw new Error(label + '最多填写 5 项，当前有 ' + tags.length + ' 项。')
              const long = tags.find((tag) => Array.from(tag).length > 15)
              if (long) throw new Error(label + '「' + long.slice(0, 15) + '…」超过 15 字，请缩短后再保存。')
            }
            await student.getJson('/me', {
              method: 'PATCH',
              body: {
                nickname: locked ? undefined : data.get('nickname'),
                bio: data.get('bio'),
                interests,
                skills,
                avatar_id: avatar[0] || '0',
              },
            })
            reload()
            setDone(true)
          })
        }}
      >
        <ImageUpload
          purpose="AVATAR"
          ids={avatar}
          onChange={setAvatar}
          onPendingChange={(delta) => setUploads((count) => count + delta)}
          label="头像（原图不超过 20 MB）"
          max={1}
        />
        <Field required label="昵称">
          <input key={profile.nickname} disabled={locked} name="nickname" minLength={2} maxLength={20} required defaultValue={profile.nickname} />
        </Field>
        <small>{locked ? '本周已修改，下周一零点（北京时间）可再次修改。' : '昵称无需审核，每周可修改一次，按北京时间周一零点重置。'}</small>
        <Field label="个人介绍">
          <textarea name="bio" rows={4} maxLength={200} defaultValue={profile.bio} />
        </Field>
        <Field label="兴趣（用顿号分隔）">
          <input name="interests" defaultValue={profile.interests?.join('、')} />
        </Field>
        <Field label="技能（用顿号分隔）">
          <input name="skills" defaultValue={profile.skills?.join('、')} />
        </Field>
        <Failure error={action.error} />
        {done && (
          <p className="banner" role="status">
            个人资料已保存
          </p>
        )}
        <button className="button primary" disabled={action.busy || uploads > 0}>
          保存资料
        </button>
      </form>
    </Section>
  )
}
