import { type ReactNode, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Section } from './Layout'

export function Modal({
  title,
  onClose,
  children,
  className,
  onBackdropClick,
  closeDisabled = false,
}: {
  title: string
  onClose: () => void
  children: ReactNode
  className?: string
  onBackdropClick?: () => void
  closeDisabled?: boolean
}) {
  const [closing, setClosing] = useState(false)
  const close = useRef(onClose)
  const dialog = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => {
    const element = dialog.current!
    const trigger = document.activeElement
    element.showModal()
    return () => {
      // Close before React removes the dialog so native focus restoration can run.
      element.close()
      if (document.activeElement === document.body && trigger instanceof HTMLElement && trigger.isConnected) {
        trigger.focus({ preventScroll: true })
      }
    }
  }, [])
  useEffect(() => {
    close.current = onClose
  })
  useEffect(() => {
    if (!closing) return
    const timer = window.setTimeout(() => close.current(), 160)
    return () => window.clearTimeout(timer)
  }, [closing])
  const requestClose = () => {
    if (closing || closeDisabled) return
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      onClose()
      return
    }
    setClosing(true)
  }
  return (
    <dialog
      className={className}
      data-closing={closing || undefined}
      ref={dialog}
      aria-label={title}
      onClick={(event) => {
        if (!onBackdropClick || event.target !== event.currentTarget) return
        const { left, top, right, bottom } = event.currentTarget.getBoundingClientRect()
        if (event.clientX < left || event.clientX >= right || event.clientY < top || event.clientY >= bottom) {
          requestClose()
        }
      }}
      onCancel={(event) => {
        event.preventDefault()
        requestClose()
      }}
    >
      <Section>
        <div className="spread">
          <h2>{title}</h2>
          <button type="button" className="link-button" disabled={closeDisabled} onClick={requestClose}>
            关闭
          </button>
        </div>
        {children}
      </Section>
    </dialog>
  )
}
