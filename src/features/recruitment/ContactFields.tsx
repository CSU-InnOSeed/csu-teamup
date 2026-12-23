import { useRef, useState } from 'react'
import { contactNames, type Contact } from '../../shared/model'
import { Field } from '../../shared/ui/Field'
import { ImageUpload } from '../../shared/ui/ImageUpload'
import { Options } from '../publish/Options'

export function ContactFields({
  openPickerOnQr,
  contacts,
  onChange,
  onPendingChange,
}: {
  contacts: Contact[]
  openPickerOnQr?: boolean
  onChange: (value: Contact[]) => void
  onPendingChange?: (delta: number) => void
}) {
  const [uploading, setUploading] = useState(0)
  const pendingPicker = useRef<number | null>(null)
  function update(index: number, contact: Contact) {
    onChange(contacts.map((current, position) => (position === index ? contact : current)))
  }
  return (
    <div className="stack">
      <div className="inline wrap" role="group" aria-label="联系方式">
        <button
          type="button"
          className={'button' + (contacts.length ? ' primary' : '')}
          aria-pressed={!!contacts.length}
          disabled={uploading > 0}
          onClick={() => {
            if (!contacts.length) onChange([{ type: 'WECHAT' }])
          }}
        >
          填写外部联系方式
        </button>
        <button
          type="button"
          className={'button' + (!contacts.length ? ' primary' : '')}
          aria-pressed={!contacts.length}
          disabled={uploading > 0}
          onClick={() => {
            if (!contacts.length) return
            if (
              contacts.some((c) => c.asset_id || c.value?.trim() || c.note?.trim()) &&
              !window.confirm(
                '切换后将清空本次填写的账号和二维码。保存后原入口失效，已下载的副本无法收回。确认切换？',
              )
            )
              return
            onChange([])
          }}
        >
          仅站内联系
        </button>
      </div>
      <small>
        {contacts.length
          ? '请填 1–3 项微信、QQ 或群联系入口。也可以选择仅站内联系。'
          : '成员可从队伍页联系你，请留意站内消息。'}
      </small>
      {contacts.map((contact, index) => (
        <div className="contact-row form-grid" key={index}>
          <div className="spread">
            <h3>联系入口 {index + 1}</h3>
            {contacts.length > 1 && (
              <button
                type="button"
                className="link-button"
                disabled={uploading > 0}
                onClick={() => onChange(contacts.filter((_, position) => position !== index))}
              >
                移除
              </button>
            )}
          </div>
          <Options
            label="联系类型"
            disabled={uploading > 0}
            value={contact.type}
            options={contactNames}
            update={(type) => {
              pendingPicker.current = openPickerOnQr && type.endsWith('_QR') ? index : null
              update(index, { type })
            }}
          />
          {contact.type.endsWith('_QR') ? (
            <ImageUpload
              inputRef={(input) => {
                if (input && pendingPicker.current === index) {
                  pendingPicker.current = null
                  input.click()
                }
              }}
              purpose="CONTACT"
              label="联系二维码"
              ids={contact.asset_id ? [contact.asset_id] : []}
              max={1}
              disabled={uploading > 0}
              onPendingChange={(delta) => {
                setUploading((count) => count + delta)
                onPendingChange?.(delta)
              }}
              onChange={(ids) => update(index, { ...contact, asset_id: ids[0] })}
            />
          ) : (
            <Field label={contactNames[contact.type]}>
              <input
                maxLength={100}
                disabled={uploading > 0}
                value={contact.value || ''}
                onChange={(event) => update(index, { ...contact, value: event.target.value })}
              />
            </Field>
          )}
          <Field label="备注（选填）">
            <input
              maxLength={100}
              disabled={uploading > 0}
              value={contact.note || ''}
              onChange={(event) => update(index, { ...contact, note: event.target.value })}
            />
          </Field>
        </div>
      ))}
      {contacts.length > 0 && contacts.length < 3 && (
        <button
          type="button"
          className="button"
          disabled={uploading > 0}
          onClick={() => onChange([...contacts, { type: 'WECHAT' }])}
        >
          添加联系入口
        </button>
      )}
    </div>
  )
}
