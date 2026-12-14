# Agent guide

XPense is a self-hosted personal finance PWA: Go 1.26 API (`cmd/`, `internal/`) + React/TypeScript frontend (`web/`), one SQLite file.

## Skills

- **Deploy, update, back up or troubleshoot the app:** read and follow [`skills/deploy-xpense/SKILL.md`](skills/deploy-xpense/SKILL.md).

## Working on the code

- Checks before finishing: `make check` (golangci-lint, oxlint, Go tests, `tsc`, Vitest).
- Code has no comments; keep it that way.
- Money is integer cents; balance rules are enforced in `internal/db` transactions.
- UI text is Russian; the assistant system prompt and tool descriptions (`internal/ai`) are English.
- Never commit `.env`, `data/`, `*.db` or `scripts/personal/`.
