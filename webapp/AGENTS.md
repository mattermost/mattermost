# AGENTS.md

Guidance for coding agents working inside `webapp/`.

## Coding Standards

Follow `webapp/STYLE_GUIDE.md` for canonical style, accessibility, and testing standards.

## UI components (Compass)

- **Catalog / APIs**: inspect `@mattermost/compass-ui` (package exports / component types) before inventing UI or props.
- **New UI**: prefer `@mattermost/compass-ui` when a published (on npm) component exists. Import via subpaths:
  `import {Button} from '@mattermost/compass-ui/components/button';`
  Do not use the root barrel. Do not recreate Compass primitives.
- **Button**: use Compass UI for text-based button UI. Do not use `@mattermost/shared` `Button` (removed); `buttonClassNames` from `@mattermost/shared/components/button` remains for menu triggers and similar class-only cases. Sizes: `x-small` / `small` / `medium` / `large`. Use `destructive` (boolean) and `appearance="inverted"` for those styles. For link-styled CTAs, use `asChild` with a single `<a>` or router `Link` child instead of nesting a button.
- **Do not mass-migrate** existing UI components to Compass. Only switch when building new UI or when the task is an intentional migration of the code you are already changing.
- **`@mattermost/compass-proto`**: prototyping package not published to npm (shells, call composites, hardcoded menu recipes, proto `WithTooltip`). Not for Mattermost webapp product code — do not add the dependency or import from it unless explicitly adopting that package. Prefer existing webapp / shared / MUI stacks for those surfaces.
- **Exceptions (keep current stacks)**: icons → `@mattermost/compass-icons`; emoji → `Emoji` (`@mattermost/shared`); modals → existing shared / `GenericModal`; menus → existing MUI menus. Do not switch Modal/Menu to compass-ui yet.
- **Icon slots**: when passing icons into compass-ui (`leadingIcon`, `trailingIcon`, `icon`), wrap the compass-icons glyph in Compass `Icon` and omit `size`:
  `import {Icon} from '@mattermost/compass-ui/components/icon';`
- **Tooltips**: use `WithTooltip` from `@mattermost/shared` instead of wiring up Floating UI, compass-proto `WithTooltip`, or other tooltip primitives directly.
  `import {WithTooltip} from '@mattermost/shared/components/tooltip';`
- **Tokens**: Compass foundation CSS variables are global via `@mattermost/compass-ui/styles`. Prefer `var(--…)` over hard-coded radius/spacing/elevation/font/motion values. Theme colors stay on app semantic vars (`--center-channel-*`, etc.). For pills, use `var(--radius-pill)` — webapp `--radius-full` is `50%` and wins over Compass.
- **Standards**: `webapp/STYLE_GUIDE.md`.
- Always import via the full package name (`@mattermost/compass-ui/...`, `@mattermost/shared/...`), never via relative paths into the package (e.g. `platform/shared/` or `node_modules/@mattermost/compass-ui/`).

## React and i18n conventions

- Do not add `isMounted` refs only to avoid setState after unmount; React ignores those updates. To drop stale async results, use a request sequence check or an `AbortController`.
- To adjust state when a prop changes, compare it with a stored previous value and set state during render instead of syncing it in a `useEffect`.
- A small English wording fix to a `defaultMessage` keeps its message ID when the meaning is unchanged. Use a new ID only when the meaning changes.
- Change only `channels/src/i18n/en.json`. Never edit another locale's catalog outside a translation run on a `translations/*` branch, even to remove keys `en.json` dropped or to fix a translation your English change broke: CI fails the PR, and the next run does both.
- In mobile view, `components/menu` copies its children, header and footer into a modal when it opens, and later renders of the owner do not update them. Render content that must update while the menu is open (such as a search input) as its own connected component.

## Plugin-facing surface on `window.WebappUtils`

**Do not add new top-level `window.*` globals for plugins.** Publish new plugin-facing APIs as sub-namespaces of `window.WebappUtils` instead.

Two existing top-level globals are frozen legacy — do not extend them and do not use them as a model for new work:

- `window.Components` — internal-plugin-only, marked at `webapp/channels/src/plugins/export.ts` as subject to breaking changes outside major releases.
- `window.ProductApi` — a prototype for internal plugins pending module-federation migration, per the comment at the same file.

The host library globals in `channels/src/plugins/export.ts` (`window.React`, `ReactDOM`, `ReactJSXRuntime`, `ReactJSXDevRuntime`, `ReactIntl`, `Redux`, and so on) are top-level on purpose so plugins can use them as webpack externals. Keep new React runtime entry points alongside them. The `window.WebappUtils` rule applies to new plugin-facing APIs, not to these library exports.

**Published sub-namespaces**

Each has a contract type in `@mattermost/shared/types/global/` and a build-time drift check in `webapp/channels/src/plugins/published_*.ts`. Third-party plugins pin against these via `min_server_version` — treat every entry like a public API.

- `window.WebappUtils.modals` — contract `PublishedModalUtils`; allowlist in `published_modals.ts`.
- `window.WebappUtils.editor` — contract `PublishedEditorUtils`; allowlist in `published_editor.ts`.
- `window.WebappUtils.components` — contract `PublishedComponents`; allowlist in `published_components.ts`.
- `window.WebappUtils.isolatedFrames` — contract `PublishedIsolatedFrameUtils`; allowlist in `published_isolated_frames.ts`. Backed by the message firewall in `channels/src/utils/isolated_frame_firewall.ts`, which `root.tsx` installs before any other module runs; keep it first.

**Adding an entry**

Follow all four steps in the same PR:

1. Add the type to `platform/shared/src/types/global/<file>.ts`. Do not import from `webapp/channels`; if you need a webapp-internal type, move its type portion to `@mattermost/types` or `platform/shared/src/types/global/` first.
2. Add the implementation to the corresponding `channels/src/plugins/published_<file>.ts` allowlist.
3. Add a unit test to `published_<file>.test.tsx`.
4. Wire it onto `window.WebappUtils.<sub-namespace>` in `channels/src/plugins/export.ts`.

**Contract drift**

Each allowlist file contains a `ContractHonored` type + `AssertPublished*Contract` type alias (and, for forwardRef components, `AssertsTrue<Handle extends PublishedHandle ? true : never>` handle assertions). **Do not remove these `type Assert*` aliases.** They look unused but are the only thing that makes `tsc` fail when a real component's props or handle drift from the published contract.

**Removing or changing an entry**

Mark it `@deprecated` in the shared type for at least two minor releases before deletion, and call it out in the PR description. Do not silently change a field's type or rename an entry — either breaks plugins pinned to an older `min_server_version`.

## Lessons from master failures

Sources: `e2e-tests/playwright/docs/lessons.md`. Cite the ids in your PR.

- **P-001** Code that submits debounced input must not act on stale state: report the debounced update inside `flushSync` in the debounce callback. Unit-test the debounce firing and the submit with no render between them.
- **P-002** Don't write a prop back into an uncontrolled input when the prop can lag the DOM; it drops typed characters (Korean IME). Keep it uncontrolled, or sync only on a real external change.
- **P-003** No global element selectors in SCSS, nested ones included (e.g. `label { span { pointer-events: none } }` in `_mobile.scss`); scope styles to a component class.
