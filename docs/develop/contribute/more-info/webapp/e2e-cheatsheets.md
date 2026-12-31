---
title: "End-to-End (E2E) cheatsheets"
sidebar_position: 7
---

The E2E tests use [Playwright](https://playwright.dev/). For the shared helpers, fixtures and conventions used when writing tests, see the [E2E tests README](https://github.com/mattermost/mattermost/blob/master/e2e-tests/README.md) and [`e2e-tests/AGENTS.md`](https://github.com/mattermost/mattermost/blob/master/e2e-tests/AGENTS.md).

### Selecting elements

Prefer queries that reflect how users and assistive technology see the page, in this order of priority:

1. Accessible to everyone: `getByRole`, `getByLabel`, `getByPlaceholder`, `getByText`.
2. Semantic: `getByAltText` and `getByTitle`.
3. Test IDs (`getByTestId`) when none of the above can identify the element.

CSS and ID selectors (`locator('#elementId')`) are implementation details; use them only to limit the scope of a query, chained with one of the recommended queries.

```typescript
// limit the scope but chain with a recommended query
await page.locator('#elementId').getByRole('button', {name: 'Save'}).click();
```

Playwright's [codegen](https://playwright.dev/docs/codegen) and the [locator guide](https://playwright.dev/docs/locators) help in picking the right query.
