# Test client

A plain HTML/CSS/JS client that exercises every endpoint of the KABOOM API by
hand. It is **provisional**: no build step, no framework, no dependencies. The
real frontend lives separately in `frontend/`; only one of the two is used at a
time.

## Run it

The API must be running on `http://localhost:8080` — from the repository root:

```sh
docker compose up -d
# or: go run ./cmd/api
```

Then serve this folder from `http://localhost:5173` (the API's default allowed
origin):

```sh
python3 -m http.server 5173
```

Open <http://localhost:5173>. Do not open `index.html` as a `file://` URL — the
browser treats it as an opaque origin and the API's CORS headers will reject it.

If the API is not at `localhost:8080`, change the base URL at the top of the
client and it is remembered under `kaboom.api` in `localStorage`.

## What it covers

Every endpoint in `docs/api.md` is reachable:

- Auth: register, login, logout, `GET /auth/me`.
- Boards: list, create, rename, delete.
- Stages: create, rename/WIP, delete, reorder.
- Tasks: create, edit (title/description/priority/assignee), set labels, move,
  reorder, delete, and per-task movement history.
- Labels: create, rename, delete, assign to tasks.
- Users and priorities: dropdowns from `GET /users` and `GET /priorities`.
- Metrics and history: `GET /boards/{id}/metrics`, `/movements`, `/activity`.
- Health: the dot in the top bar.

All user-facing text is Spanish; code and comments are English.
