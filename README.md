# Chat Terminal

[![CI](https://github.com/VitorCesarinoMarchese/chat-terminal/actions/workflows/ci.yml/badge.svg)](https://github.com/VitorCesarinoMarchese/chat-terminal/actions/workflows/ci.yml)

Real-time chat in the terminal: a TypeScript backend (Express, WebSocket, Prisma, PostgreSQL) and a Go TUI client.

![Alice and Bob register, become friends and chat live; Alice leaves and returns to the full history](demo/demo.gif)

## What it does

- Register, log in and log out, with short-lived access tokens and single-use refresh tokens
- Send, accept and reject friend requests
- Chat live with a friend; there is one direct chat per pair of friends
- Reopen a chat and see its history
- Reconnect after a network failure and load what was missed, without gaps or duplicates

The API also supports group chats, but the TUI has no screen for them.

## Run it

You need Docker, Go 1.24+ and a C compiler (for the SQLite driver).

```bash
docker compose up --build --wait   # API and WebSocket on http://localhost:8080
cd tui && go run ./cmd             # run again in a second terminal for the other user
```

To run the backend without its container, with Node.js 24:

```bash
docker compose up -d --wait postgres
cd backend
cp .env.example .env
npm ci
npx prisma migrate deploy
npm run dev
```

The client reads these optional variables:

| Variable | Default |
| --- | --- |
| `TUI_API_BASE_URL` | `http://localhost:8080` |
| `TUI_WS_BASE_URL` | same host as the API |
| `TUI_DB_PATH` | `internal/state/test.db`, which stores the session |

## Tests

```bash
docker compose up -d --wait postgres
cd backend && npm ci && npx prisma generate && npm test

cd tui && go test -race ./...

# Two real clients, the real backend and a network cut in the middle of a chat
docker compose up --build --wait
cd tui && TUI_E2E_API_URL=http://localhost:8080 go test -count=1 ./tests/e2e
```

Start each group from the repository root. Backend tests use a separate `chat_terminal_test` database and create it with the real migrations. CI runs all three groups.

## Design decisions

**Identity comes only from the token.** No request carries a username for the sender. A WebSocket is tied to one user when it joins a chat, so a client cannot post as somebody else.

**Refresh tokens are single-use.** The database stores only a SHA-256 hash. Refreshing replaces that hash in one conditional `UPDATE`, so if two requests present the same token at once, only one succeeds.

**The database enforces uniqueness.** Friendships and direct chats have a unique key built from both user ids in order. Checking first and inserting later would let two simultaneous requests create duplicates.

**Messages are saved before they are broadcast.** The client shows a message only when the server sends it back, so nothing on screen is missing from history.

**History uses a cursor.** `WHERE chatId = ? AND id < ?` uses the `(chatId, id)` index and stays correct while new messages arrive. With an offset, a new message would shift every page.

**The client joins first and loads history second.** A message sent between the two steps arrives twice and is removed by id. In the opposite order it would be lost.

## API

Every route except register, login and refresh needs `Authorization: Bearer <access token>`. Replies are `{ "success": true, "message", "data" }` or `{ "success": false, "error" }`.

| Route | Body or query |
| --- | --- |
| `POST /api/auth/register` | `username`, `password` |
| `POST /api/auth/login` | `username`, `password` |
| `POST /api/auth/refresh` | `refreshToken` |
| `POST /api/auth/logout` | |
| `POST /api/friend/send` | `username` |
| `POST /api/friend/accept`, `/reject` | `requestId` |
| `GET /api/friend/requests` | |
| `GET /api/friend/list` | |
| `POST /api/chat/direct` | `username` |
| `POST /api/chat/create` | `name`, `members` |
| `GET /api/chat/all` | |
| `GET /api/chat/:chatId/messages` | `before`, `limit` (1-100, default 50) |
| `GET /health` | |

The WebSocket uses the same port. The client sends:

```json
{ "type": "join", "payload": { "token": "<access token>", "chatId": 1 } }
{ "type": "chat", "payload": { "text": "Hello" } }
```

The server sends `joined`, `message`, `user_joined`, `user_left` and `error` (with a `code`). It closes the socket with code `4401` when the token is invalid or expires.

## Limitations

- One backend instance only. Connected clients are kept in memory; more instances would need something like Redis pub/sub between them.
- One session per user. Logging in on a second device ends the first one when its access token expires, within 15 minutes.
- Login and registration have no rate limit.
- Logout revokes the refresh token, but an access token already issued works until it expires.
- The TUI shows the latest 50 messages when a chat opens. Older ones are available through the API.
- A message sent at the exact moment the connection drops can be lost without a warning.
- The client stores its tokens unencrypted in a local file that only your user can read.

## Recording the demo

Needs [VHS](https://github.com/charmbracelet/vhs), tmux and a running backend with an empty database, because it registers `alice` and `bob`:

```bash
(cd tui && go build -o /tmp/chat-terminal ./cmd)
cd demo && PATH="/tmp:$PATH" vhs demo.tape
```

## License

MIT. See [LICENSE](LICENSE).
