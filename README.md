# go-ddd

Generates Go services in the ring layout: every kind of file has one home,
and the platform under it verifies callers, applies each operation once and
publishes events after commit. Fiber v2 and GORM on Postgres, migrations with
goose. It never overwrites a file.

```bash
go install github.com/eshe-huli/go-ddd-cli/cmd/go-ddd@latest
```

The binary is `go-ddd` (the `ddd` name belongs to nestjs-ddd-cli).

## Use

```bash
go-ddd init billing --module-path github.com/joonapay/billing   # --json-case snake for snake_case JSON
cd billing
go-ddd generate module payments
go-ddd generate aggregate Payment -m payments \
  -f "reference:string:unique amount:money status:enum(pending,captured) customerId:uuid:index note:text:optional" \
  --public-id
go-ddd generate command CapturePayment -m payments --aggregate Payment -f "capturedAmount:money"
go-ddd generate vocabulary Channel -m payments --aggregate Payment --values card,mobile_money
docker compose up -d postgres && cp .env.example .env && make run
```

Every generator takes `--dry-run`. Field types: `string` (255), `text`, `int`,
`float` (never money), `bool`, `time`, `date`, `uuid`, `money`, `enum(a,b)`;
modifiers `optional`, `unique`, `index`.

| Command | What it writes |
| --- | --- |
| `init` | go.mod, server, settings validated at boot, platform, shared kernel, goose migrations, Dockerfile, compose, `AGENTS.md` |
| `generate module` | `internal/<m>/module.go` (composition root), `contracts.go` (the door), registration in `cmd/server/modules.go` |
| `generate aggregate` | domain package (aggregate, vocabularies, events, errors, repository port), create/update/archive commands, get/list queries, HTTP routes, records, repository, reader, migration, wiring |
| `generate command` | the aggregate's method and event, the command and handler, `POST /<aggregates>/:id/<action>` |
| `generate vocabulary` | a named string type with its values, `Parse…` and `Valid` |
| `upgrade` | what the current layout needs and the service lacks; on a go-ddd-cli 0.x service, the start of its move onto the ring layout (see below) |
| `doctor` | what go-ddd finds in the service; information only, always exits 0 |

## Moving a go-ddd-cli 0.x service

A service keeps one platform. `go-ddd upgrade` on a go-ddd-cli 0.x service adds
go-ddd's platform, kernel and server, sends new modules to `internal/<module>`
beside the 0.x `modules/` folder, and prints the move:

- for each 0.x module, the aggregates to generate, with fields read from its
  entities and gorm models, and the choices a person makes (a float that is
  money, a plain-string status that is a vocabulary, a stored secret);
- for each `shared/` package, the platform package that replaces it;
- how the server and the other entry points move onto the platform.

Port the modules one by one: generate, move the logic beyond create, read,
update and archive into commands, queries and routes, delete the 0.x module.
Then delete `shared/` and the 0.x server. The move lands as one change, so the
service never ships with two platforms. `go-ddd doctor` and `go-ddd upgrade`
show what is left; `upgrade` closes the move when nothing is. A service that
go-ddd 1.0 upgraded beside its 0.x code resumes the same way.

## What a generated service does

- **Routes** are added through `httpx.Routes`, and each names its permission
  (`payments.payment.create`). `PERMISSIONS=deny` (the default) refuses every
  protected route until a checker is bound; `roles` uses the role table in
  `internal/platform/auth/grants.go`.
- **Callers** are verified by OIDC bearer tokens (`AUTH_MODE=oidc`), or as one
  local developer (`AUTH_MODE=local`, development on a loopback address only).
- **Writes** run in one unit of work, once per `Idempotency-Key`: a retry gets
  the first answer, the same key with another request gets 422.
- **Events** are published after commit; messages for other services go
  through the outbox in the same transaction.
- **Errors** leave through one writer: domain errors keep their code and
  message (404, 409, 422), anything unexpected is logged and answered 500
  without detail.
- **Identifiers**: UUIDv7 inside, UUIDv4 for public IDs, UUIDv5 operation keys.
  **Money** is integer minor units with its currency, decimal text at the edge.

The generated `AGENTS.md` lists where every file goes and the rules each one
follows.
