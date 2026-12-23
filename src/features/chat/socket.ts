import { apiOrigin, student } from '../../shared/api'
import { db, emit, type CachedConversation, type ChatEvent } from './cache'
import { applyMessageToConversation, mergeMessages } from './messages'

let socket: WebSocket | null = null
let desired = false
let retryTimer: number | undefined
let reconnectAttempt = 0
let generation = 0

export function startChatSocket() {
  if (desired) return
  desired = true
  void connectChatSocket()
}

export function stopChatSocket() {
  generation++
  desired = false
  if (retryTimer !== undefined) {
    window.clearTimeout(retryTimer)
    retryTimer = undefined
  }
  reconnectAttempt = 0
  const current = socket
  socket = null
  current?.close()
}

function scheduleReconnect() {
  if (!desired || retryTimer !== undefined) return
  const delay = Math.min(30000, 1000 * 2 ** reconnectAttempt++)
  retryTimer = window.setTimeout(() => {
    retryTimer = undefined
    void connectChatSocket()
  }, delay)
}

async function connectChatSocket() {
  if (!desired || socket) return
  const current = generation
  try {
    const { ticket } = await student.getJson<{ ticket: string; expires_in: number }>('/chat/ws-ticket', {
      method: 'POST',
    })
    if (!desired || socket || current !== generation) return
    const base = (apiOrigin || location.origin).replace(/^http/, 'ws')
    const ws = new WebSocket(base + '/api/v1/chat/ws?ticket=' + encodeURIComponent(ticket))
    socket = ws
    ws.onopen = () => {
      if (ws !== socket) return
      reconnectAttempt = 0
      emit({ type: 'socket.connected' })
    }
    ws.onmessage = (event) => {
      if (ws !== socket || typeof event.data !== 'string') return
      try {
        const data = JSON.parse(event.data) as ChatEvent
        void handleServerEvent(data)
      } catch {
        /* Ignore malformed frames; the REST sync will repair the cache. */
      }
    }
    ws.onclose = () => {
      if (ws !== socket) return
      socket = null
      emit({ type: 'socket.disconnected' })
      scheduleReconnect()
    }
    ws.onerror = () => ws.close()
  } catch {
    if (current === generation) scheduleReconnect()
  }
}

async function handleServerEvent(event: ChatEvent) {
  try {
    if (event.type === 'message.created') {
      await mergeMessages(event.conversation_id, [event.message])
      await applyMessageToConversation(event.message)
      emit(event)
    } else if (event.type === 'conversation.read') {
      const row = await db.conversations.get(event.conversation_id)
      if (row) {
        const updated: CachedConversation = { ...row, peer_last_read_message_id: event.last_read_message_id }
        await db.conversations.put(updated)
        emit({ type: 'conversation.updated', conversation: updated })
      }
      emit(event)
    } else if (event.type === 'conversation.created') {
      emit(event)
    }
  } catch {
    /* The REST poll or the next reconnect repairs the cache. */
  }
}
