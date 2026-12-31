---
title: "End-to-End (E2E) tests"
sidebar_position: 6
---

End-to-end tests for the Mattermost web app use [Playwright](https://playwright.dev/). Feel free to join us on the Mattermost Community server if you'd like to ask questions and collaborate with us!

If you're looking for information related to E2E tests and Redux, please check out [Redux Unit and E2E Testing](/developers/contribute/more-info/webapp/redux/testing).

### What requires an E2E test?

* Test cases that are defined in [help-wanted E2E issues](https://github.com/mattermost/mattermost/issues?q=label%3A%22Area%2FE2E+Tests%22+label%3A%22Help+Wanted%22+is%3Aopen+is%3Aissue+).
* New features and stories.
* Bug fixes, where the test covers the issue being fixed.
* Test cases from [Zephyr](https://support.smartbear.com/zephyr-scale-cloud/docs/).

### File Structure for E2E Testing

E2E tests are located at the root of the repository in [the `e2e-tests` folder](https://github.com/mattermost/mattermost/tree/master/e2e-tests). They are Playwright tests, and the Playwright project itself is the `e2e-tests` folder:

```
|-- e2e-tests
  |-- lib             (shared fixtures, helpers and server/Testcontainers setup)
  |-- specs           (the test files, `*.spec.ts`, grouped by functional area)
    |-- unlicensed    (specs that need a server with no license; they run in their own CI lane)
  |-- upgrade-specs   (the server upgrade-path checks)
  |-- asset           (files the tests upload)
  |-- playwright.config.ts
  |-- package.json
```

### Writing and running End-to-End Tests

See the [E2E tests README](https://github.com/mattermost/mattermost/blob/master/e2e-tests/README.md) for how to set up a server, write tests, and run them locally. The conventions agents and humans are expected to follow are documented in [`e2e-tests/AGENTS.md`](https://github.com/mattermost/mattermost/blob/master/e2e-tests/AGENTS.md).

Each test should have a corresponding test case in Zephyr; include its `Test Key` (for example `MM-T642`) in the test title. For tests written from Help Wanted tickets with the `Area/E2E Tests` label, the `Test Key` is available in the GitHub issue itself. In case it is not available, feel free to prompt the QA team.

Don't forget to check your coding styles! See the [Web app workflow](/developers/contribute/more-info/webapp/developer-workflow) page for helpful commands to run.

### Unlicensed specs

The licensed suite always runs against a licensed server. A spec that must see a server with no license goes in `e2e-tests/specs/functional/unlicensed/` and runs under the `unlicensed` Playwright project, which boots the enterprise image without a license. In CI it runs as its own lane (`e2e-test/playwright/enterprise/unlicensed`): on every merge to `master` and release branches and on every release cut, and on a pull request when it changes the files in that folder. To run it locally, from `e2e-tests`:

```sh
PW_SERVER_LICENSE=none PW_USE_TESTCONTAINERS=true npx playwright test --project=unlicensed
```

### Submitting your pull request (PR)

Review the [Test Guidelines](/developers/contribute/more-info/getting-started/test-guideline) for details on how to submit your PR.
