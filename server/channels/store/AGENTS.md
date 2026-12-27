# AGENTS.md

## Contexts in the store

Store methods take `rctx request.CTX`, not `context.Context`. The request
context carries the logger and request metadata along with the standard
context, so callers pass one value and the store can log against the request.
`rctx.Context()` is unwrapped only inside the store's internals.

The context does two things in the store: it picks master or replica
(`RequestContextWithMaster` / `DBXFromContext`), and it carries the caller's
deadline and cancellation to the database. The second only works where a query
uses a `*Context` method with `rctx.Context()`. Many older queries go through
the wrapper's `Get`/`Select`, which use `context.Background()`. New queries
should use the `*Context` variants.
