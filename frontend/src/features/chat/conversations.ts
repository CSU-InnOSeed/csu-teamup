import { student } from '../../shared/api'
import { type ChatConversation, type ChatUnread } from '../../shared/model'
import {
  cacheConversation,
  cacheConversations,
  db,
  emit,
  memory,
  synced,
  type CachedConversation,
} from './cache'
import { stopOutbox } from './outbox'

export async function fetchConversations(): Promise<ChatConversation[]> {
  const rows = await student.getJson<ChatConversation[]>('/me/conversations?limit=50')
  await cacheConversations(rows)
  const restricted = rows.filter((row) => !row.can_send).map((row) => row.id)
  if (restricted.length) {
    const queued = await db.outbox.where('conversationId').anyOf(restricted).uniqueKeys()
    for (const id of queued) await stopOutbox(String(id))
  }
  // When the whole list fits on one page, drop conversations the server no
  // longer returns (for example after the other account is deleted).
  if (rows.length < 50) {
    const known = new Set(rows.map((row) => row.id))
    const stale = (await db.conversations.toCollection().primaryKeys()).filter((id) => !known.has(id))
    if (stale.length) {
      await db.conversations.bulkDelete(stale)
      await db.messages.where('conversation_id').anyOf(stale).delete()
      stale.forEach((id) => {
        memory.delete(id)
        synced.delete(id)
      })
    }
  }
  return rows
}

export async function fetchConversation(id: string): Promise<ChatConversation> {
  const conversation = await student.getJson<ChatConversation>('/conversations/' + id)
  await cacheConversation(conversation)
  if (!conversation.can_send) await stopOutbox(id)
  emit({ type: 'conversation.updated', conversation })
  return conversation
}

export async function fetchUnread(): Promise<ChatUnread> {
  return student.getJson<ChatUnread>('/me/conversations/unread-count')
}

export async function startConversation(recruitmentId: string): Promise<ChatConversation> {
  const conversation = await student.getJson<ChatConversation>(
    '/recruitments/' + recruitmentId + '/conversations',
    { method: 'POST' },
  )
  await cacheConversation(conversation)
  emit({ type: 'conversation.updated', conversation })
  return conversation
}

export async function markConversationRead(conversationId: string, messageId?: string) {
  await student.getJson('/conversations/' + conversationId + '/read', {
    method: 'POST',
    body: messageId ? { message_id: messageId } : {},
  })
  const row = await db.conversations.get(conversationId)
  if (!row) return
  const updated: CachedConversation = {
    ...row,
    unread_count: 0,
    my_last_read_message_id: messageId || row.my_last_read_message_id,
  }
  await db.conversations.put(updated)
  emit({ type: 'conversation.updated', conversation: updated })
}
