import { useState } from 'react'
import { Link } from 'react-router'
import { student } from '../../shared/api'
import { useAction } from '../../shared/hooks'
import { Failure } from '../../shared/ui/Feedback'
import { Modal } from '../../shared/ui/Modal'
import { ChallengeFields, PasswordField } from './AuthFields'
import { blankProof, validPassword, validProof } from './validation'

type Props = {
  changing?: boolean
  initialEmail?: string
  close: () => void
  done: (email: string) => void
}

export function PasswordDialog({ changing, initialEmail = '', close, done }: Props) {
  const [proof, setProof] = useState({ ...blankProof, contact: initialEmail })
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [repeat, setRepeat] = useState('')
  const valid = validPassword(next) && repeat === next && (changing ? !!current : validProof('email', proof))
  const action = useAction()
  return (
    <Modal title={changing ? '修改密码' : '找回密码'} onClose={() => !action.busy && close()}>
      <form className="form-grid" onSubmit={(event) => {
        event.preventDefault()
        if (!valid || action.busy) return
        void action.run(async () => {
          await student.getJson(changing ? '/auth/password-change' : '/auth/password-reset', {
            method: 'POST',
            anonymous: !changing,
            body: changing ? { current_password: current, new_password: next } :
              { email: proof.contact, challenge_id: proof.challenge_id, code: proof.code, new_password: next },
          })
          done(proof.contact)
        })
      }}>
        {changing ? (
          <PasswordField label="当前密码" value={current} onChange={setCurrent} autoComplete="current-password" />
        ) : (
          <ChallengeFields channel="email" label="已绑定的邮箱" purpose="reset" proof={proof} onChange={setProof} sendInline />
        )}
        <PasswordField label="新密码（8–72 字节）" value={next} onChange={setNext} autoComplete="new-password" />
        {next && !validPassword(next) && <small className="field-error">请输入 8 至 72 字节，中文通常占 3 字节。</small>}
        <PasswordField label="再次输入新密码" value={repeat} onChange={setRepeat} autoComplete="new-password" />
        {repeat && repeat !== next && <small className="field-error">两次输入的密码不一致</small>}
        <small>修改成功后，所有设备都需要重新登录。</small>
        <Failure error={action.error} />
        <button className="button primary" disabled={!valid || action.busy}>
          {action.busy ? '正在更新…' : changing ? '确认修改' : '重设密码'}
        </button>
        {!changing && <Link className="link-button accent" to="/me/help">无法使用原邮箱？查看账号帮助</Link>}
      </form>
    </Modal>
  )
}
