import { useState } from 'react'
import { student } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Modal } from '../../shared/ui/Modal'
import { makePoster, shareContent, type ShareData } from './sharePoster'

type ShareMode = 'link' | 'text' | 'poster'
const actions: [ShareMode, string, string][] = [
  ['link', '复制链接', '复制中…'],
  ['text', '复制文案', '复制中…'],
  ['poster', '生成海报', '生成中…'],
]

export function SharePanel({ id, close }: { id: string; close: () => void }) {
  const path = '/recruitments/' + id + '/share'
  const state = useResource<ShareData>(path)
  const [current, setCurrent] = useState<ShareData>()
  const [poster, setPoster] = useState('')
  const [hint, setHint] = useState('')
  const [manual, setManual] = useState('')
  const [stale, setStale] = useState(false)
  const action = useAction()
  const [mode, setMode] = useState<ShareMode>()
  const data = current || state.data
  const content = data && shareContent(data)
  function choose(mode: ShareMode) {
    if (action.busy) return
    setMode(mode)
    setHint('')
    setManual('')
    setPoster('')
    void action.run(async () => {
      let latest: ShareData
      try {
        latest = await student.getJson<ShareData>(path)
      } catch (error) {
        setStale(true)
        setCurrent(undefined)
        throw error
      }
      setStale(false)
      setCurrent(latest)
      if (mode === 'poster') {
        setPoster(await makePoster(latest))
        setHint('海报已生成')
        return
      }
      const material = shareContent(latest)
      const text = mode === 'link' ? material.url : material.text
      try {
        await navigator.clipboard.writeText(text)
        setHint(mode === 'link' ? '链接已复制' : '文案已复制')
      } catch {
        setManual(text)
      }
    })
  }
  return (
    <Modal title="分享招募" onClose={close}>
      <div className="stack">
        {state.loading && <Skeleton count={1} />}
        <Failure error={state.error} retry={state.reload} />
        <Failure
          error={action.error}
          retry={() => {
            setStale(false)
            action.clear()
            state.reload()
          }}
        />
        {content && !state.error && !stale && (
          <>
            <Field label="分享链接">
              <input value={content.url} readOnly onFocus={(e) => e.currentTarget.select()} />
            </Field>
            <Field label="群聊文案">
              <textarea
                value={content.text}
                rows={data?.public ? 7 : 3}
                readOnly
                onFocus={(e) => e.currentTarget.select()}
              />
            </Field>
            {!data?.public && <small>受限招募只分享通用邀请。收到链接的同学须满足可见条件。</small>}
            <div className="inline wrap">
              {actions.map(([id, label, progress]) => {
                const busy = action.busy && mode === id
                return (
                  <button
                    key={id}
                    type="button"
                    className={id === 'poster' ? 'button primary' : 'button'}
                    disabled={action.busy}
                    aria-busy={busy}
                    onClick={() => choose(id)}
                  >
                    {busy ? progress : label}
                  </button>
                )
              })}
            </div>
            <small role="status" className={hint ? undefined : 'sr-only'}>
              {action.busy ? (mode === 'poster' ? '正在生成海报…' : '正在复制…') : hint}
            </small>
            {manual && (
              <Field label="浏览器无法直接复制，请全选后手动复制">
                <textarea
                  autoFocus
                  rows={4}
                  readOnly
                  value={manual}
                  onFocus={(e) => e.currentTarget.select()}
                />
              </Field>
            )}
            {poster && (
              <>
                <img
                  src={poster}
                  alt="麓伴组队邀请海报"
                  style={{ width: '100%', maxWidth: 380, margin: '0 auto', borderRadius: 12 }}
                />
                <a className="button primary" href={poster} download="麓伴组队邀请.png">
                  下载 PNG
                </a>
                <small>也可长按保存。图片记录生成时的状态，请以扫码后的页面为准。</small>
              </>
            )}
          </>
        )}
      </div>
    </Modal>
  )
}
