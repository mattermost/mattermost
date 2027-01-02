# General rubric

Used for the area `general`: files that no area in `areas.yaml` matches.

## High

- `security-boundary`: changes authentication, authorization, permission or
  session checks, token handling, cryptography, or input sanitization.
- `data-loss`: can delete, overwrite or corrupt stored data, or changes how data
  is stored or encoded without a migration path.
- `breaking-contract`: breaks a contract that something outside the change
  relies on: a REST or websocket payload, a plugin API, a config setting, a CLI
  flag, or messages between cluster nodes of different versions.

## Medium

- `behavior-change`: changes what existing production code does for users,
  admins, API clients or plugins.
- `concurrency`: adds or changes locks, goroutines, shared mutable state,
  caching or retries.
- `hot-path-cost`: adds a database query, network call or expensive work to code
  that runs per request, per post or per websocket event.
- `error-handling`: changes how errors are handled, so a failure may be
  swallowed, retried differently or shown to users differently.
- `new-dependency`: adds a third-party dependency or upgrades one by a major
  version.

## Low

- `no-behavior-change`: a refactor, rename or move that keeps behavior.
- `unreachable-addition`: new code that no existing code path calls yet.
- `non-production`: comments, log wording, developer tooling or test helpers.
