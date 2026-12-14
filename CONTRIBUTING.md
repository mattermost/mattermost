# Code Contribution Guidelines

Thank you for your interest in contributing! Please see the [Mattermost Contribution Guide](https://docs.mattermost.com/developers/contribute/) which describes the process for making code contributions across Mattermost projects and [join our "Contributors" community channel](https://community.mattermost.com/core/channels/tickets) to ask questions from community members and the Mattermost core team.

In addition, we recommend reviewing the [Contributor Expectations and Guidelines](https://docs.mattermost.com/developers/contribute/expectations) in the Mattermost documentation, which provide comprehensive best practices and expectations for contributors.

When you submit a pull request, it goes through a [code review process outlined here](https://docs.mattermost.com/developers/contribute/more-info/getting-started/code-review/).

## What we accept in GitHub issues and pull requests

### Bug reports

We accept bug reports for problems that someone actually observed on a running Mattermost instance. A good report includes the server version, steps to reproduce, expected and observed behavior, and logs or screenshots.

Suspected bugs found only by reading the source code, for example by an automated tool or coding agent, are generally closed. They don't show that any user was affected, and changing code without a real problem to fix carries risk with unclear benefit. If a tool helped you find a problem, that's fine, as long as you have confirmed it on a running instance and can show its effect on users.

Please describe the problem from a user's point of view rather than proposing code changes in the issue.

### Pull requests for GitHub issues

Before opening a pull request that fixes a GitHub issue, wait until a maintainer has commented on the issue that a fix is welcome. Pull requests for issues that haven't been accepted may be closed without review.

### Translations

Translations are produced by an automated pipeline, described in [i18n/README.md](i18n/README.md), so we generally don't accept pull requests that edit translations directly. If you speak a language natively, the most useful help is reviewing that language's [glossary](i18n/glossary/), the product terms every translation in that language must use. A change to a glossary term is welcome when it explains why the current term is wrong, for example by showing a string in the product where it reads incorrectly. Changes that only replace one correct word with another you prefer will be closed. See [Contributing translations](i18n/README.md#contributing-translations) for details.
