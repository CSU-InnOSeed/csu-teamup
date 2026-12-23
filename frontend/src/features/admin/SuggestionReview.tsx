import { useState } from 'react'
import { admin } from '../../shared/api'
import { useAction } from '../../shared/hooks'
import { Failure } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Modal } from '../../shared/ui/Modal'
import type { ListRow } from './listConfig'

export function SuggestionReview({
  row,
  close,
  done,
}: {
  row: ListRow
  close: () => void
  done: () => void
}) {
  const [mode, setMode] = useState('')
  const action = useAction()
  const add = mode === 'mapping'
  return (
    <Modal title="处理学校补录" onClose={close}>
      <form
        className="form-grid"
        onSubmit={(event) => {
          event.preventDefault()
          const data = new FormData(event.currentTarget)
          const value = (key: string) => String(data.get(key) || '').trim()
          void action.run(async () => {
            const mapping = { school: value('school'), campus: value('campus'), city: value('city') }
            const resolution = value('resolution')
            if (add && Object.values(mapping).some((v) => !v))
              throw new Error('请填写完整的学校、校区和城市名称')
            if (!add && !resolution) throw new Error('请填写给申请人的回复')
            await admin.getJson('/school-suggestions/' + row.id + '/resolve', {
              method: 'POST',
              body: add ? { mapping } : { resolution },
            })
            done()
          })
        }}
      >
        <p>
          申请内容：{row.school} · {row.campus || '未填校区'} · {row.city}
        </p>
        <Field label="处理方式" required>
          <select
            required
            value={mode}
            disabled={action.busy}
            onChange={(e) => {
              action.clear()
              setMode(e.target.value)
            }}
          >
            <option value="">请选择处理方式</option>
            <option value="mapping">核实并补录</option>
            <option value="reply">仅回复，不修改学校信息</option>
          </select>
        </Field>
        {add && (
          <>
            <small>请核对官方名称。同名记录会直接复用，缺少的学校、城市或校区将新增并启用。</small>
            <Field label="学校全名" required>
              <input name="school" required maxLength={100} defaultValue={String(row.school || '')} />
            </Field>
            <Field label="校区全名" required>
              <input name="campus" required maxLength={100} defaultValue={String(row.campus || '')} />
            </Field>
            <Field label="校区所在城市" required>
              <input name="city" required maxLength={100} defaultValue={String(row.city || '')} />
            </Field>
            <label className="inline">
              <input type="checkbox" required />
              已核对学校、校区及城市归属
            </label>
          </>
        )}
        {mode === 'reply' && (
          <Field label="给申请人的回复" required>
            <textarea
              name="resolution"
              required
              rows={4}
              maxLength={300}
              placeholder="说明处理结论，例如已有学校的准确名称，或需要补充的信息"
            />
          </Field>
        )}
        <Failure error={action.error} />
        <button className="button primary" disabled={!mode || action.busy}>
          {!mode ? '确认处理' : add ? '确认补录并通知申请人' : '回复并结束申请'}
        </button>
      </form>
    </Modal>
  )
}
