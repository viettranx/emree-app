# Contributing to Emree

Thank you for helping. Bug reports, translations, workflows, report templates, tests on hardware we do not have, and code are all welcome.

- **A problem?** Read [how to report a problem](docs/reporting-problems.md).
- **An idea?** Open a [feature request](https://github.com/nextlevelbuilder/emree-app/issues/new?template=feature.yml) and describe the work you want to get done.
- **A larger change?** Please open an issue first, so that nobody works for nothing. Small fixes can come as a pull request right away.
- **A security problem?** Never in a public issue: see [SECURITY.md](SECURITY.md).

## Set up

You need Go in the version of `go.mod`, Node 22 and pnpm. On Ubuntu also `libgtk-4-dev` and `libwebkitgtk-6.0-dev`. [docs/building.md](docs/building.md) has the details.

```sh
scripts/make-bindings.sh                                  # after a checkout and after changing a Go service
cd frontend && pnpm install --frozen-lockfile && pnpm run build && cd ..
go run ./cmd/localai
```

Set `LOCALAI_DATA_DIR` to an empty folder to try things without touching your own chats and settings, and `LOCALAI_ENGINE` to the path of a `llama-server`.

## Where things are

| Folder | What is in it |
|---|---|
| `cmd/localai` | The start of the app |
| `internal/api` | The services that the page calls |
| `internal/engines`, `scheduler`, `llm` | Starting engines, one heavy job at a time, talking to a model |
| `internal/speech`, `native` | Speech to text: the process around it, and the small engine in Rust |
| `internal/agent` | The tools of an assistant and their permissions |
| `internal/flow`, `workflows` | The workflow engine, its steps and the ready-made workflows |
| `internal/report` | Reports: matching columns, calculating, drawing |
| `internal/storage` | SQLite and its migrations |
| `internal/netgate` | The only door to the internet |
| `catalogue` | The models that the app offers, with sizes, checksums and licences |
| `frontend/src` | The page, in React |
| `frontend/tools` | Opens the page with invented data, checks layouts and takes pictures |

## Rules that matter here

1. **Private by default.** Nothing may leave the computer except downloads the person asked for, the look for updates, and what they switch on. Every request goes through `internal/netgate`; a test fails otherwise.
2. **Documents, web pages and models are untrusted.** Permissions are enforced by code. A sentence in a prompt is not protection.
3. **Written for people without technical knowledge.** Use plain words. Technical terms belong behind "Advanced".
4. **Every text in Vietnamese and English.** In Go: `lang.T` with `internal/lang/en/*.json`. In the page: `vi.json` and `en.json`. Tests find missing ones. If you do not speak one of the languages, say so in the pull request and we will help.
5. **A migration is never changed after a release.** Add a new file in `internal/storage/migrations`.
6. **Keep it simple.** Small changes, no new dependency without a reason. A new one needs a row in `docs/licences.md`.

## Before you open a pull request

```sh
gofmt -l cmd internal catalogue && go vet ./... && go test ./...
cd frontend && pnpm run typecheck && pnpm test && pnpm run build
node tools/check-screens.mjs --only=chat                  # the screens you changed; also with --lang=en
```

`check-screens.mjs` needs a browser once: `pnpm exec playwright-core install chromium-headless-shell`. Tests that need sample files or models are skipped when those are missing.

- One topic per pull request, with a title like `fix: keep the chat open after a restart` or `feat: add a report for shipping`.
- Say what changes for the person who uses the app, and how you tried it: system, graphics card, model.
- Add pictures for changes on the screen, in light and dark.
- Never commit models, recordings, real documents, keys or `.env` files.

Work made with AI tools is fine. You answer for it: read it, run it and be able to explain it.

By contributing you agree that your work is published under the licence of this project.
