# 招募私聊

招募详情页可以发起一对一的站内私聊：学生 A 浏览到发起人 B 的招募后，先点「私聊」发起会话，再决定是否申请或加入。私聊不替代站内通知，也不要求双方已经成为队员。

本仓库只有 Go 后端。前端可以按下文的缓存方案实现：PostgreSQL 是唯一可信数据源，浏览器用 IndexedDB（Dexie.js）保存离线可读的会话和消息，用内存缓存当前打开的聊天以减少渲染时的异步读取。本文末尾给出一份可复制的前端参考实现。

## 1. 数据模型

| 表 | 作用 |
| --- | --- |
| `chat_conversations` | 一条招募下、两个账号之间唯一的一对一会话。保存招募 ID、创建时的标题快照和最后一条消息摘要。会话列表、详情和重新打开会话时，`recruitment_title` 优先返回当前用户可见的最新标题，招募已删除或不可见时返回原快照 |
| `chat_participants` | 会话双方及各自的已读游标 `last_read_message_id` |
| `chat_messages` | 不可变文本消息，雪花 ID 按时间递增；`client_id` 用于重试去重 |

关键约束：

- 同一 `recruitment_id + 两个账号` 只会有一条会话；账号 ID 归一化为 `user_a_id < user_b_id`，重复发起返回已有会话。
- 未读数不存计数器，而是由「对方发送且 ID 大于我的已读游标」的消息实时计算，避免并发下加减错乱。
- 消息正文 1–2000 字符；`client_id` 最长 64 字符，同一发送者在同一会话内重复提交相同 `client_id` 只落一条。
- 账号最终注销时删除其参与的全部会话、消息和已读游标。

## 2. 权限与边界

- 发起会话要求当前账号可用，并且能读取该招募：招募未被下架，且满足 `PUBLIC` / `SCHOOL` / `CITY` 的可见范围。限制为 `SCHOOL` 或 `CITY` 的招募仍要求有效的同校/同市校园认证。
- 招募发起人不能给自己发起会话（`422 cannot_message_self`）。
- 发起人账号被禁用或注销时，不能新发起会话，统一返回 `404 not_accessible`，不暴露账号状态。
- 会话参与人可以查看原有历史。每次发起或发送都会核对对方的私聊设置、账号状态和双方的黑名单。开启陌生人私聊时，原招募关闭、结束或下架后可以继续沟通。关闭时，只有当前同队成员，以及该招募现任队长与有效待审申请人可以联系。
- 非参与者读取会话、消息或发送消息一律 `404 not_accessible`。
- 频率限制（按用户，Redis 滑动窗口）：发起会话 20 次/分钟，发送消息 60 条/分钟，申请 WebSocket ticket 30 次/分钟；网关另有按 IP 的限制。
- 账号被冻结或注销后，已保存的消息按账号注销流程清除；已经复制到外部的内容无法收回。

### 私聊设置与举报

- 用 `GET /me/chat-settings` 和 `PUT /me/chat-settings` 读取或修改 `allow_strangers`。默认开启。队长可通过 `POST /applications/:id/conversation` 发起沟通。转让后新队长与申请人单独建立会话。
- 用 `PUT /conversations/:id/mute` 提交 `muted`。静音后仍可读取历史和会话内未读数，全局未读角标会排除该会话。未读邮件须先订阅，持续未读 30 分钟后才会发送，同一会话每个北京时间自然日最多一封。
- 用 `GET /me/blocked-users` 读取自己的黑名单。用 `PUT` 或 `DELETE /me/blocked-users/:id` 拉黑或解除。任一方拉黑后，所有招募上的私聊、定向邀请、催办和候补邀约都受限，成员关系和系统通知保留。`403 chat_unavailable` 表示停止重发该条消息，解除后仅新消息可以发送。
- 会话返回 `can_send`、`blocked_by_me` 和 `can_view_profile`。没有资料阅读权限时只返回通用称呼。客户端通过 `POST /reports` 提交 `CHAT` 举报，`object_id` 为会话，`message_ids` 只含当前会话对方发出的 1 至 10 条消息。证据副本加密保存，结案 30 天后清理。只有具备处理权限的管理员可读取，查阅会写入审计。

## 3. REST 接口

所有接口使用学生的 Bearer token，路径前缀 `/api/v1`。

### 发起或复用会话

```http
POST /api/v1/recruitments/{recruitment_id}/conversations
Authorization: Bearer <access_token>
```

无请求体。首次创建返回 `201`，已存在返回 `200`，响应为会话对象：

```json
{
  "id": "734829100000000001",
  "recruitment_id": "734829000000000001",
  "recruitment_title": "周末球场约球",
  "initiated_by": "734829000000000002",
  "last_message_id": "734829200000000001",
  "last_message_preview": "还缺一位，欢迎来。",
  "last_message_at": "2026-12-11T13:30:00Z",
  "created_at": "2026-12-11T13:20:00Z",
  "updated_at": "2026-12-11T13:30:00Z",
  "peer": {
    "id": "734829000000000001",
    "nickname": "发起人",
    "avatar_id": "734829000000000009",
    "bio": "",
    "interests": [],
    "skills": [],
    "school_id": "1",
    "campus_id": "2",
    "school": "测试学校",
    "verified": true
  },
  "my_last_read_message_id": "734829200000000001",
  "peer_last_read_message_id": "734829200000000001",
  "unread_count": 0
}
```

### 会话列表与未读数

```http
GET /api/v1/me/conversations?limit=20&offset=0
GET /api/v1/me/conversations/unread-count
```

列表按最后活动时间倒序，返回会话对象数组。未读数返回：

```json
{"messages": 2, "conversations": 1}
```

### 读取会话和消息

```http
GET /api/v1/conversations/{id}
GET /api/v1/conversations/{id}/messages
GET /api/v1/conversations/{id}/messages?before_id={message_id}&limit=30
GET /api/v1/conversations/{id}/messages?after_id={message_id}&limit=100
```

`before_id` 向更早翻页，`after_id` 用于增量同步；两者不能同时传，且必须是同一会话中的消息 ID。消息始终按 ID 升序返回：

```json
{
  "items": [
    {
      "id": "734829200000000001",
      "conversation_id": "734829100000000001",
      "sender_id": "734829000000000002",
      "client_id": "1b0e...",
      "kind": "TEXT",
      "body": "你好，周末还缺人吗？",
      "created_at": "2026-12-11T13:25:00Z"
    }
  ],
  "has_more": false
}
```

默认返回最新 30 条，`limit` 最大 100。`has_more` 表示当前方向是否还有下一页。

### 发送消息

```http
POST /api/v1/conversations/{id}/messages
Content-Type: application/json

{"body": "你好，周末还缺人吗？", "client_id": "b1c2d3e4-..."}
```

`client_id` 可省略；建议每次发送生成一个 UUID 并持久化到 IndexedDB 发件箱，网络超时或断线重试时原样重发。成功返回 `201` 和消息对象；同一发送者、同一会话重复提交相同 `client_id` 时返回原来的消息，不会重复落库或重复推送。

发送成功会同时把发送者的已读游标推进到该消息，也就是说正在聊天时发送一条消息会顺带清掉此前对方消息的未读。

### 标记已读

```http
POST /api/v1/conversations/{id}/read
Content-Type: application/json

{"message_id": "734829200000000002"}
```

请求体可以为空，表示读到当前最新消息；`204` 表示成功。游标只前进不后退，超出会话的消息 ID 返回 `404`。

## 4. WebSocket 推送

WebSocket 只是降低延迟的推送通道，消息仍然先写 PostgreSQL。断线、切页、换实例后，客户端必须用 REST 的 `after_id` 补齐，不能把 WS 当作可靠投递。

浏览器无法给 WebSocket 握手设置 `Authorization` 头，因此先用普通请求换取一次性 ticket：

```http
POST /api/v1/chat/ws-ticket
Authorization: Bearer <access_token>

201 {"ticket": "K7Q...", "expires_in": 60}
```

再连接：

```text
wss://<host>/api/v1/chat/ws?ticket=<ticket>
```

ticket 60 秒有效，使用时由 Redis `GETDEL` 原子消费一次（生产 Redis 需 6.2+）；无效或过期的 ticket 握手返回 `401`。连接建立后服务端先发送：

```json
{"type": "connected"}
```

之后可能收到以下事件：

```json
{
  "type": "message.created",
  "conversation_id": "734829100000000001",
  "message": {
    "id": "734829200000000003",
    "conversation_id": "734829100000000001",
    "sender_id": "734829000000000001",
    "body": "还缺一位，欢迎来。",
    "kind": "TEXT",
    "created_at": "2026-12-11T13:30:00Z"
  }
}
```

```json
{"type": "conversation.created", "conversation_id": "...", "recruitment_id": "...", "peer_id": "..."}
{"type": "conversation.read", "conversation_id": "...", "user_id": "...", "last_read_message_id": "..."}
```

- `message.created` 会发给会话双方，包括发送者的其他标签页；客户端按消息 ID 或 `client_id` 去重。
- `conversation.created` 发给被发起的一方。
- `conversation.read` 发给对方，用于已读回执。
- 业务消息一律走 REST；服务端每 25 秒发送协议层 ping，浏览器会自动回 pong，60 秒没有 pong 会关闭连接。
- 多实例部署时，WS 连接只保存在当前进程；写库的实例不一定是收件人连接的实例。客户端应以 REST 同步为准，建议连接建立后立即 `after_id` 同步，并每 30–60 秒做一次兜底同步。

## 5. 浏览器缓存方案（Dexie.js + 内存）

### 5.1 分层

| 层 | 内容 | 生命周期 |
| --- | --- | --- |
| PostgreSQL | 唯一可信数据源 | 持久 |
| IndexedDB（Dexie） | 会话列表、最近消息、发件箱、每个会话最后同步 ID | 跨刷新、离线可读；退出登录时清除 |
| 内存 `Map` | 当前打开会话的消息数组和会话摘要 | 页面会话期；切换会话或刷新即失效 |
| WebSocket | 推送增量 | 连接期；断开后由 REST 补齐 |

不要缓存 access token、ticket 或任何联系方式。IndexedDB 按 origin 隔离，但仍应假设 XSS 可以读取，因此只存聊天正文和公开资料。

### 5.2 合并规则

1. 用消息 ID（十进制字符串）作为主键。雪花 ID 超过 JS 安全整数范围，比较和排序用 `BigInt`，不要转成 `Number`。
2. 服务端消息优先：收到同 ID 消息时覆盖本地副本。
3. 本地乐观消息带 `pending: true` 和 `client_id`；收到服务端消息后按 `client_id` 找到乐观消息并替换。
4. 会话的最后一条消息和未读数以服务端列表/WS 事件为准；本地只做即时更新。
5. 删除/注销以服务端为准；本地缓存只增不减时，退出登录清空即可。

### 5.3 参考实现

以下代码是 ES module，依赖 `dexie`。`api` 和 `wsBase` 由接入方提供；`api` 负责附带 Bearer token 并把非 2xx 转成异常。

```js
import Dexie from "dexie";

const db = new Dexie("teamup-chat");
db.version(1).stores({
  conversations: "id, lastMessageAt",
  messages: "id, conversation_id, [conversation_id+id], [conversation_id+client_id]",
  outbox: "++seq, conversationId, clientId",
  sync: "conversationId",
});

const MEMORY_LIMIT = 20;
const memory = new Map(); // conversationId -> { messages, hasMore, at }

function touchMemory(id, value) {
  memory.delete(id);
  memory.set(id, value);
  while (memory.size > MEMORY_LIMIT) memory.delete(memory.keys().next().value);
}

function compareID(a, b) {
  // 本地乐观消息的临时 ID 形如 local-<uuid>，排在服务端消息之后
  const localA = a.startsWith("local-");
  const localB = b.startsWith("local-");
  if (localA || localB) {
    if (localA && localB) return a.localeCompare(b);
    return localA ? 1 : -1;
  }
  const left = BigInt(a);
  const right = BigInt(b);
  return left < right ? -1 : left > right ? 1 : 0;
}

function mergeMessages(conversationId, incoming) {
  const byID = new Map();
  const byClient = new Map();
  for (const message of incoming) {
    byID.set(message.id, message);
    if (message.client_id) byClient.set(message.client_id, message.id);
  }
  return { byID, byClient };
}

async function cacheMessages(conversationId, incoming) {
  const { byID, byClient } = mergeMessages(conversationId, incoming);
  const existing = await db.messages.where("conversation_id").equals(conversationId).toArray();
  const merged = new Map(existing.map((message) => [message.id, message]));
  for (const message of byID.values()) merged.set(message.id, message);
  // 用服务端确认的消息替换本地乐观消息
  const stale = [];
  for (const message of merged.values()) {
    if (message.pending && message.client_id && byClient.has(message.client_id)) {
      stale.push(message.id);
      merged.delete(message.id);
    }
  }
  const ordered = [...merged.values()].sort((a, b) => compareID(a.id, b.id));
  await db.transaction("rw", db.messages, async () => {
    if (stale.length) await db.messages.bulkDelete(stale);
    await db.messages.bulkPut(ordered);
  });
  return ordered;
}

export class ChatCache {
  constructor({ onMessages }) {
    this.onMessages = onMessages;
  }

  async conversations() {
    const rows = await db.conversations.orderBy("lastMessageAt").reverse().toArray();
    if (rows.length) return rows;
    return this.refreshConversations();
  }

  async refreshConversations() {
    const rows = (await api("/me/conversations?limit=20")).map((row) => ({
      ...row,
      // 新建但还没有消息的会话没有 last_message_at，用创建时间参与本地排序
      lastMessageAt: row.last_message_at ?? row.created_at,
    }));
    await db.conversations.bulkPut(rows);
    return rows;
  }

  async open(conversationId) {
    const cached = memory.get(conversationId);
    if (cached) {
      this.onMessages?.(conversationId, cached.messages, cached.hasMore);
      this.sync(conversationId).catch(() => {});
      return cached;
    }
    const messages = await db.messages.where("conversation_id").equals(conversationId).toArray();
    messages.sort((a, b) => compareID(a.id, b.id));
    const value = { messages, hasMore: false, at: Date.now() };
    touchMemory(conversationId, value);
    this.onMessages?.(conversationId, messages, false);
    this.sync(conversationId).catch(() => {});
    return value;
  }

  async sync(conversationId) {
    const current = memory.get(conversationId);
    const confirmed = (current?.messages ?? []).filter((message) => !message.pending);
    const after = confirmed.at(-1)?.id;
    const path = `/conversations/${conversationId}/messages?limit=100${after ? `&after_id=${after}` : ""}`;
    const page = await api(path);
    const merged = await cacheMessages(conversationId, page.items);
    // 同步期间可能刚加入了本地乐观消息，不能被服务端结果覆盖掉
    const pending = (current?.messages ?? [])
      .filter((message) => message.pending)
      .filter((message) => !merged.some((item) => item.client_id === message.client_id));
    const messages = [...merged, ...pending];
    const next = { messages, hasMore: page.has_more, at: Date.now() };
    touchMemory(conversationId, next);
    await db.sync.put({ conversationId, lastMessageID: merged.at(-1)?.id ?? "" });
    this.onMessages?.(conversationId, messages, page.has_more);
    return page;
  }

  async older(conversationId) {
    const current = memory.get(conversationId);
    const first = current?.messages.find((message) => !message.pending)?.id;
    if (!first) return;
    const page = await api(`/conversations/${conversationId}/messages?limit=30&before_id=${first}`);
    const merged = await cacheMessages(conversationId, page.items);
    const next = { messages: merged, hasMore: page.has_more, at: Date.now() };
    touchMemory(conversationId, next);
    this.onMessages?.(conversationId, merged, page.has_more);
  }

  async send(conversationId, body) {
    const clientId = crypto.randomUUID();
    const optimistic = {
      id: `local-${clientId}`,
      conversation_id: conversationId,
      sender_id: "me",
      client_id: clientId,
      kind: "TEXT",
      body,
      created_at: new Date().toISOString(),
      pending: true,
    };
    const current = await this.open(conversationId);
    const next = { ...current, messages: [...current.messages, optimistic] };
    touchMemory(conversationId, next);
    await db.messages.put(optimistic);
    await db.outbox.add({ conversationId, clientId, body });
    this.onMessages?.(conversationId, next.messages, current.hasMore);
    await this.flush(conversationId);
  }

  async flush(conversationId) {
    const pending = await db.outbox.where("conversationId").equals(conversationId).toArray();
    for (const item of pending) {
      try {
        const message = await api(`/conversations/${conversationId}/messages`, {
          method: "POST",
          body: JSON.stringify({ body: item.body, client_id: item.clientId }),
        });
        await db.transaction("rw", db.messages, db.outbox, async () => {
          await db.messages.delete(`local-${item.clientId}`);
          await db.messages.put(message);
          await db.outbox.delete(item.seq);
        });
        await this.sync(conversationId);
      } catch (error) {
        // 网络失败保留发件箱；4xx 说明请求本身无效，丢弃并提示用户
        if (error.status && error.status < 500) {
          await db.outbox.delete(item.seq);
        }
        break;
      }
    }
  }

  async markRead(conversationId, messageId) {
    await api(`/conversations/${conversationId}/read`, {
      method: "POST",
      body: JSON.stringify({ message_id: messageId }),
    });
    const current = memory.get(conversationId);
    if (current) touchMemory(conversationId, { ...current, unread: 0 });
  }

  async clear() {
    memory.clear();
    await db.transaction("rw", db.conversations, db.messages, db.outbox, db.sync, async () => {
      await Promise.all([
        db.conversations.clear(),
        db.messages.clear(),
        db.outbox.clear(),
        db.sync.clear(),
      ]);
    });
  }
}
```

### 5.4 WebSocket 接入

```js
// wsBase 传站点 origin（例如 https://teamup.example.com），不要包含 /api/v1
export class ChatSocket {
  constructor({ onEvent, api, wsBase }) {
    this.onEvent = onEvent;
    this.api = api;
    this.wsBase = wsBase.replace(/^http/, "ws");
    this.retry = 0;
    this.closed = false;
  }

  async connect() {
    if (this.closed) return;
    try {
      const { ticket } = await this.api("/chat/ws-ticket", { method: "POST" });
      const ws = new WebSocket(`${this.wsBase}/api/v1/chat/ws?ticket=${encodeURIComponent(ticket)}`);
      ws.onmessage = (event) => this.onEvent(JSON.parse(event.data));
      ws.onopen = () => { this.retry = 0; };
      ws.onclose = () => this.reconnect();
      ws.onerror = () => ws.close();
      this.ws = ws;
    } catch {
      this.reconnect();
    }
  }

  reconnect() {
    if (this.closed) return;
    const delay = Math.min(30000, 1000 * 2 ** this.retry++);
    setTimeout(() => this.connect(), delay);
  }

  close() {
    this.closed = true;
    this.ws?.close();
  }
}
```

事件处理建议：

- `message.created`：写入 Dexie，更新当前内存数组和会话摘要；如果当前会话可见，调用 `markRead`。
- `conversation.created`：刷新会话列表，或者在列表里插入占位项后拉取详情。
- `conversation.read`：更新对方的已读游标。
- 每次连接成功、页面重新可见、网络从离线恢复时，对当前会话执行 `sync`，并刷新 `/me/conversations/unread-count`。
- 没有 WebSocket 或 WebSocket 不可用时，退化为每 5 秒对当前会话 `after_id` 增量拉取、每 30 秒刷新未读数；请求失败使用指数退避。
- 增量同步返回 `has_more: true` 时，用本页最后一条消息 ID 继续请求，直到补齐。
- 消息正文必须以纯文本渲染（`textContent` 或等价方式），不能直接拼接到 `innerHTML`。
- 退出登录时调用 `cache.clear()`，并关闭 WebSocket。

## 6. 已知边界

- 不提供消息编辑、撤回、删除、图片或文件消息；正文只支持文本。
- 不提供群聊、正在输入状态、在线状态、消息搜索和系统级推送。
- WebSocket 推送是尽力而为；消息持久化和跨端一致性以 PostgreSQL 和 REST 同步为准。
