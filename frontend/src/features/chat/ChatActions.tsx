import { useState } from 'react'
import { Link } from 'react-router'
import { query, student } from '../../shared/api'
import { useAction } from '../../shared/hooks'
import { dateLabel, type ChatConversation } from '../../shared/model'
import { Failure } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { ImageUpload } from '../../shared/ui/ImageUpload'
import { Modal } from '../../shared/ui/Modal'
import { reportReasons } from '../../shared/model'
import { type CachedMessage } from './cache'
import { stopPeer } from './outbox'

const warning =
  '拉黑对全部招募生效，双方不能再私聊或直接邀约。同队关系仍会保留，对方可能仍可见队伍的联系入口。'

export function ChatActions({
  conversation: c,
  messages,
  initial,
  close,
  reload,
}: {
  conversation: ChatConversation
  messages: CachedMessage[]
  initial: string
  close: () => void
  reload: () => Promise<void>
}) {
  const [page, setPage] = useState<'menu' | 'block' | 'report'>(initial ? 'report' : 'menu')
  const [selected, setSelected] = useState<string[]>(initial ? [initial] : [])
  const [ids, setIds] = useState<string[]>([])
  const [uploads, setUploads] = useState(0)
  const [also, setAlso] = useState(false)
  const [blocked, setBlocked] = useState(c.blocked_by_me)
  const [reportID, setReportID] = useState('')
  const block = useAction()
  const report = useAction()
  const mute = useAction()
  const busy = block.busy || report.busy || mute.busy
  const received = messages.filter((m) => m.sender_id === c.peer.id && !m.pending && !m.failed)
  async function doBlock() {
    await block.run(async () => {
      await student.getJson('/me/blocked-users/' + c.peer.id, { method: 'PUT' })
      setBlocked(true)
      await stopPeer(c.peer.id).catch(() => {})
      void reload()
    })
  }
  const success = reportID && (!also || blocked)
  return (
    <Modal
      className={page === 'report' ? 'chat-report-dialog' : undefined}
      closeDisabled={busy}
      title={page === 'menu' ? '会话设置' : page === 'block' ? '确认拉黑' : '举报私聊消息'}
      onClose={() => {
        if (!busy) close()
      }}
    >
      {page === 'menu' && (
        <div className="stack">
          {c.can_view_profile ? (
            <Link className="button" to={query('/users/' + c.peer.id, { context: c.recruitment_id })}>
              查看对方资料
            </Link>
          ) : (
            <p className="muted">对方资料暂不可用</p>
          )}
          <button
            className="button"
            disabled={busy}
            onClick={() =>
              void mute.run(async () => {
                await student.getJson('/conversations/' + c.id + '/mute', {
                  method: 'PUT',
                  body: { muted: !c.muted },
                })
                await reload()
                close()
              })
            }
          >
            {c.muted ? '关闭免打扰' : '开启免打扰'}
          </button>
          <small>免打扰时仍可接收消息，不计入底部角标，也不发送未读邮件。</small>
          <Failure error={mute.error} />
          <button className="button" disabled={!received.length || busy} onClick={() => setPage('report')}>
            选择消息举报
          </button>
          {!received.length && <small>只能选择已收到的消息，可先加载更早消息。</small>}
          {blocked ? (
            <p>已拉黑，可在账号与隐私中解除。</p>
          ) : (
            <button className="button danger" disabled={busy} onClick={() => setPage('block')}>
              拉黑对方
            </button>
          )}
        </div>
      )}
      {page === 'block' && (
        <div className="stack">
          <p>{warning}</p>
          <Failure error={block.error} />
          {blocked ? (
            <p role="status">已拉黑对方</p>
          ) : (
            <button className="button danger" disabled={busy} onClick={() => void doBlock()}>
              确认拉黑
            </button>
          )}
        </div>
      )}
      {page === 'report' && (
        <form
          className="form-grid"
          onSubmit={(e) => {
            e.preventDefault()
            const details = Object.fromEntries(new FormData(e.currentTarget))
            if (!selected.length || busy) return
            if (!reportID)
              void report.run(async () => {
                const row = await student.getJson<{ id: string }>('/reports', {
                  method: 'POST',
                  body: {
                    ...details,
                    object_type: 'CHAT',
                    object_id: c.id,
                    message_ids: selected,
                    asset_ids: ids,
                  },
                })
                setReportID(row.id)
              })
            if (also && !blocked && !block.error) void doBlock()
          }}
        >
          {!reportID && (
            <>
              <strong>已选 {selected.length} / 10 条</strong>
              <div className="chat-excerpts">
                {received.map((m) => (
                  <label key={m.id} className="chat-excerpt">
                    <input
                      type="checkbox"
                      checked={selected.includes(m.id)}
                      disabled={busy || (!selected.includes(m.id) && selected.length >= 10)}
                      onChange={(e) =>
                        setSelected(
                          e.currentTarget.checked ? [...selected, m.id] : selected.filter((i) => i !== m.id),
                        )
                      }
                    />
                    <span>
                      <small>{dateLabel(m.created_at)}</small>
                      <br />
                      {m.body}
                    </span>
                  </label>
                ))}
              </div>
              <small>只有你选中的消息和附件会提交给审核员，结案 30 天后清理。</small>
              <Field label="举报理由" required>
                <select required name="reason" defaultValue="HARASSMENT">
                  {Object.entries(reportReasons).map(([key, label]) => (
                    <option key={key} value={key}>
                      {label}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="说明（10 至 500 字）" required>
                <textarea required rows={3} name="description" minLength={10} maxLength={500} />
              </Field>
              <ImageUpload
                purpose="REPORT"
                label="证据图片（选填，最多 3 张）"
                ids={ids}
                onChange={setIds}
                onPendingChange={(d) => setUploads((n) => n + d)}
              />
              {!blocked && !block.error && (
                <label className="inline">
                  <input
                    type="checkbox"
                    checked={also}
                    disabled={busy}
                    onChange={(e) => setAlso(e.currentTarget.checked)}
                  />
                  同时拉黑对方
                </label>
              )}
              {also && !blocked && <small>{warning}</small>}
              <Failure error={report.error} />
              <div className="chat-report-submit">
                <button className="button primary" disabled={busy || !selected.length || uploads > 0}>
                  {report.error ? '重试举报' : '提交举报'}
                </button>
              </div>
            </>
          )}
          {reportID && (
            <Link className="link-button accent" to={'/me/reports/' + reportID}>
              举报已提交，查看工单
            </Link>
          )}
          {also && blocked && <p role="status">已拉黑对方</p>}
          {also && !blocked && block.error && (
            <>
              <Failure error={block.error} />
              <button type="button" className="button danger" disabled={busy} onClick={() => void doBlock()}>
                重试拉黑
              </button>
            </>
          )}
          {success && (
            <button type="button" className="button" onClick={close}>
              完成
            </button>
          )}
        </form>
      )}
    </Modal>
  )
}
