# Frontend

The page of `boxray ui`: Vue 3, TypeScript, Vite, Pinia, Vue Router, Vue I18n, Tailwind CSS and [shadcn-vue](https://shadcn-vue.com), with pnpm.

## Layout

| Path in `frontend/` | Content |
|---|---|
| `embed.go` | Go package that embeds `dist/` |
| `src/client/` | What comes from boxray. `generated/` is made from the JSON schema, never edit it |
| `src/stores/` | Pinia stores: the scan on screen, and the machines that boxray keeps |
| `src/router/` | Routes: the machines at `/`, a scan at `/machines/:machine/:scan`. A panel is a route over one of them, so that "back" closes it |
| `src/views/` | One component for each route |
| `src/components/ui/` | Components of shadcn-vue, added with its command |
| `src/components/` | Ours: `misc/`, `home/`, `diagram/` |
| `src/composables/` | `use…`: logic that needs Vue |
| `src/helpers/` | Pure functions, one subject for each file. `helpers/diagram/` decides what is drawn and where |
| `src/constants/` | Logos, colours, the route of an opened file |
| `src/i18n/lang/` | Texts, one file for each language |
| `src/styles/main.css` | Tailwind and the theme: all colours, light and dark |

A scan goes one way: `client` reads it, `helpers/parseScan` checks it, the store keeps it, `helpers/diagram/buildDiagram` chooses what is drawn, `placeDiagram` finds the places (with ELK), components display.

The page also works without boxray behind it, opened from a disk: it then only opens files. `machines.available` tells.

The list of machines is read again every second while a scan runs, and when the window gets the focus. The requests are in `client/machines.ts`, and what they may do is in [security](security.md#the-viewer).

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

- **A component:** `pnpm dlx shadcn-vue@latest add <name>`, before writing one. Read the diff: it also changes `package.json`, where versions must stay exact. Delete those that nothing uses.
- **A logo:** one line in `constants/logos.ts`.
- **A node or link kind:** it already shows with its raw name. Add its words to each file of `i18n/lang/`.
- **A language:** one file in `i18n/lang/` and its name in `i18n/index.ts`.

## Style

- ESLint decides: tabs, single quotes, no semicolons, trailing commas, `<template>` before `<script setup lang="ts">`. `components/ui/` keeps the style of shadcn-vue, and is not linted.
- No text in a component: use `$t()`.
- Style with Tailwind classes, not with `<style>`. Colours come from the theme (`bg-card`, `text-muted-foreground`), never from the palette or a raw value. Prefer logical classes, such as `ms-2` and `text-start`.
- State that changes the look is a `data-` attribute (`data-lit`), as in shadcn-vue.
- `components/ui/` may be edited. Two files are: the label of the close button and the backdrop of `sheet/`.
- Components display. What can be a pure function goes to `helpers/`, with its test.
- Some components of shadcn-vue, such as `select` and `scroll-area`, add a `<style>` element, which the content policy blocks. The end-to-end tests show it: choose another one rather than weaken the policy.
