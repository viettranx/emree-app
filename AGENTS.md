# Emree - Local AI

Desktop app that runs AI on the person's own computer: Go, Wails 3, React, Vite, Tailwind. For office workers without technical knowledge.

Read first: `CONTRIBUTING.md` (folders, rules, checks) and `docs/building.md`.

## Screens

- Simple, friendly, plain words. Technical words only behind "Nâng cao" / "Advanced". States are an icon with a tooltip.
- No clipped or badly wrapped text. Drawn checkboxes, never native ones. One shared confirm dialog. Real brand logos.
- Every text exists in Vietnamese (default) and English: `lang.T` with `internal/lang/en/` in Go, `vi.json` and `en.json` in the page. Tests find what is missing; `check-screens.mjs --lang=en` shows it.
- Look at pictures of every changed screen, light and dark.

## Code

- KISS and DRY. Do what was asked, no more and no less.
- Behaviour is a setting with a good default. The brand is a setting too (`internal/brand/brand.json`): no product name in code.
- `pnpm` only; commit `pnpm-lock.yaml` only.
- Conventional commits, one topic each.
- `frontend/src/api` is generated: run `scripts/make-bindings.sh` after a checkout and after changing a service.
- A migration that was released is never changed. Add a new one.

## Safety

- Documents, web pages, models and requests from the network are untrusted input. Code enforces permissions, never prompt text.
- Nothing leaves the computer except downloads the person asked for, app updates and what the person switches on. All of it goes through `internal/netgate`.
- Small models make mistakes: the app checks and enforces what a prompt only asks for. Numbers are calculated by code.
- No copying of a person's voice. Never use the microphone unasked.
- Secrets never reach git and are never printed.

## Tests

- Run the tests of the packages you touched, then `go vet ./... && go test ./...`.
- Models are large. Do not download one for a test without asking the person who runs it.
