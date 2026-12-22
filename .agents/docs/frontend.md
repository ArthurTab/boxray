# Frontend

The page of `boxray ui`: Vue 3, TypeScript, Vite, Pinia, Vue Router and Vue I18n, with pnpm.

## Layout

| Path in `frontend/` | Content |
|---|---|
| `embed.go` | Go package that embeds `dist/` |
| `src/client/` | What comes from boxray. `generated/` is made from the JSON schema, never edit it |
| `src/stores/` | Pinia stores: the scan on screen |
| `src/router/` | Routes. A panel is a route over the diagram, so that "back" closes it |
| `src/views/` | One component for each route |
| `src/components/` | `base/` (no meaning of their own), `misc/`, `home/`, `diagram/` |
| `src/composables/` | `use…`: logic that needs Vue |
| `src/helpers/` | Pure functions, one subject for each file. `helpers/diagram/` decides what is drawn and where |
| `src/constants/` | Logos, colours |
| `src/i18n/lang/` | Texts, one file for each language |
| `src/styles/` | `theme.css` holds all colours, `global.css` the rest |

A scan goes one way: `client` reads it, `helpers/parseScan` checks it, the store keeps it, `helpers/diagram/buildDiagram` chooses what is drawn, `placeDiagram` finds the places (with ELK), components display.

## Commands

```bash
cd frontend
pnpm install
pnpm dev                 # then drop a file on the page
pnpm lint:fix && pnpm typecheck && pnpm test:unit
pnpm build               # commit dist/ with the change
pnpm test:e2e            # needs `go build -o boxray ./cmd/boxray` in the root first
pnpm generate:types      # after a change of schema/
```

To develop with what boxray serves, start `boxray ui --no-open result.json` and give the address that it prints: `BOXRAY_URL=http://127.0.0.1:…/…/ pnpm dev`.

## Common changes

- **A logo:** one line in `constants/logos.ts`.
- **A node or link kind:** it already shows with its raw name. Add its words to each file of `i18n/lang/`.
- **A language:** one file in `i18n/lang/` and its name in `i18n/index.ts`.

## Style

- ESLint decides: tabs, single quotes, no semicolons, trailing commas, `<template>` before `<script setup lang="ts">` before `<style scoped>`.
- No text in a component: use `$t()`.
- No colour in a component: use a variable of `theme.css`. Prefer logical properties, such as `margin-inline-start`.
- Components display. What can be a pure function goes to `helpers/`, with its test.
- Prefer the browser to a library: `<dialog>`, `Intl`, CSS nesting. There is no CSS framework.
