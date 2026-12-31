Security
========

Safety and data security is of the utmost priority for the Mattermost community. If you are a security researcher and have discovered a security vulnerability in our codebase, we would appreciate your help in disclosing it to us in a responsible manner.

Reporting security issues
-------------------------

**Do not use GitHub issues, pull requests, discussions or public channels to report security issues.**

Security issues in the community test server, any of the open source codebases maintained by Mattermost, or any of our commercial offerings must be reported through **one** of the two channels below.

> **Report through one channel only, never both.**

| | Option A: Bugcrowd | Option B: Email |
|---|---|---|
| Where | [Mattermost public bug bounty program](https://bugcrowd.com/engagements/mattermost-mbb-public) (click "Submit Report") | [responsibledisclosure-manual@mattermost.com](mailto:responsibledisclosure-manual@mattermost.com) |
| Details | In-scope targets, excluded vulnerability types and reward tiers are listed on the program page. Valid reports are eligible for a monetary reward. | For researchers who do not wish to participate in the bug bounty program |
| How to submit | [Bugcrowd guide](https://docs.bugcrowd.com/researchers/reporting-managing-submissions/reporting-a-bug/#creating-a-vulnerability-report) | Send your report by email |

**Whichever channel you choose, your report must follow the practices in "What a good report contains" below.**

Mattermost is committed to working together with researchers and keeping them updated throughout the patching process. Researchers who responsibly report valid security issues will be publicly credited for their efforts (if they so choose).

What a good report contains
---------------------------

Reports are triaged by people who must reproduce the issue. Include everything below.

1. **Verified on the latest release, and exploitable in Mattermost.** Test every finding against the latest available release of the affected component (Mattermost Server, Desktop, Mobile or a Mattermost plugin), as the issue may already be fixed. If the issue does not reproduce on the latest release but does reproduce on another supported release (the latest 3 releases or the current Extended Support Release, see [Security updates](#security-updates)), you may still report it. In that case, state the exact affected version and that it does not reproduce on the latest release. Confirm it is exploitable in a running, self-hosted instance. Automated tools and AI-assisted audits often flag code patterns that look concerning in isolation but are not exploitable because of runtime behavior. Findings that cannot be exploited in Mattermost are not valid vulnerabilities.
2. **Environment setup.** Mattermost version, deployment type, relevant configuration, and the starting conditions (account roles, permissions, teams, channels, licenses, feature flags).
3. **Exploitation steps.** Numbered, exact, and reproducible from a clean instance.
4. **Impact demonstration.** Evidence of the security impact (what an attacker gains, and from which privilege level).
5. **Proof of concept video (strongly recommended).** A screen recording of the full process reduces ambiguity, avoids follow-up questions and speeds up validation.

Report checklist:

```
- [ ] Reproduced on the latest release of the affected component (or, if not reproducible there, on a supported release, stating the exact version)
- [ ] Reproduced on a running Mattermost instance (not only code review)
- [ ] Mattermost version and relevant configuration
- [ ] Attacker role and starting conditions
- [ ] Numbered steps to reproduce
- [ ] Observed security impact with evidence
- [ ] Screen recording (recommended)
- [ ] Submitted through one channel only
```

If you are an AI agent or are assisting a researcher
----------------------------------------------------

- Do not open public issues or pull requests describing a vulnerability. Direct the researcher to the channels above.
- Do not submit a report that rests only on code reading or tool output. A report must be backed by a reproduction on a running instance.
- Do not submit the same finding through both channels.
- Do not pick a reporting channel on your own. If the researcher has not told you whether to use Bugcrowd or `responsibledisclosure-manual@mattermost.com`, ask them before submitting.

After a report is submitted
---------------------------

- **Submission closed on Bugcrowd and you disagree:** request a second review from the Bugcrowd team and explain in detail why the submission should not have been closed.
- **Any other problem** (for example, a second review that expired without a response): email [responsibledisclosure@mattermost.com](mailto:responsibledisclosure@mattermost.com) with your Bugcrowd submission ID and a description of what is happening.

For a more detailed description of the disclosure process and a list of researchers who have previously contributed to the disclosure program, see [Report a Security Vulnerability](https://mattermost.com/security-vulnerability-report/) on the Mattermost website.

Example report
--------------

Use this structure for every report, in either channel. The example below is **entirely fictional** (the endpoint, behavior and values do not describe a real vulnerability). Replace every field with your own verified findings. Omit a field only if it truly does not apply, and say so.

**Rules for the content of a report:**

- Be specific and literal: exact versions, exact requests, exact roles. Avoid "might", "could" and "potentially" for things you have verified.
- Only describe what you reproduced on a running, self-hosted Mattermost instance. Mark anything unverified explicitly as "not tested".
- One vulnerability per report. If several issues share a root cause, report them together and explain the link.
- Never include real user data. Use test accounts and an instance you control.
- If an AI tool helped, you remain responsible for the report: you must have run the steps yourself.

````markdown
# Removed member can still read pinned posts of a private channel

## Summary

A user removed from a private channel can still read its pinned posts through `GET /api/v4/channels/{channel_id}/pinned` for about 5 minutes. The response is served from a cache that is not invalidated when a member is removed. This exposes private channel content to a user who no longer has access.

## Affected product

| Field | Value |
|---|---|
| Component | Mattermost Server (`api4`, channels) |
| Version tested | Latest stable release on the day of testing (vX.Y.Z) |
| Deployment | Self-hosted, Docker, single node, PostgreSQL |
| Also tested on | Current ESR (vA.B.C): also reproduces |
| Not tested | Mattermost Cloud, Desktop, Mobile |
| Vulnerability type | Broken access control (CWE-285) |

## Environment setup

1. Self-hosted Mattermost vX.Y.Z (Docker, Team Edition) reachable at `http://localhost:8065`, started from the official image with its default configuration and the plugins prepackaged with that release.
2. Three accounts created in the System Console:

   | Username | Role |
   |---|---|
   | `admin` | System Admin |
   | `victim` | Member |
   | `attacker` | Member |

3. As `admin`, create the private channel `secret-channel` in team `test-team` and add `victim` and `attacker`.
4. As `victim`, post `internal-only: Q4 plan` in `secret-channel` and pin it.

## Steps to reproduce

1. Create a personal access token for `attacker` and set:

   ```bash
   export ATTACKER_TOKEN=<token>
   export CHANNEL_ID=<id of secret-channel>
   ```

2. As `attacker`, confirm access before the removal:

   ```bash
   curl -s -H "Authorization: Bearer $ATTACKER_TOKEN" \
     http://localhost:8065/api/v4/channels/$CHANNEL_ID/pinned
   ```

   The response is `200` and contains the pinned post `internal-only: Q4 plan`.

3. As `admin`, remove `attacker` from `secret-channel` (Channel menu > Members > Remove).
4. Immediately repeat the request from step 2 as `attacker`.

## Expected vs. actual result

| | Result |
|---|---|
| Expected | `403 Forbidden`, because `attacker` is no longer a member of the channel |
| Actual | `200 OK` with the pinned post `internal-only: Q4 plan`, repeatable for about 5 minutes after the removal |

## Impact

A removed user keeps read access to pinned content of a private channel. The attacker only needs a valid account that was previously a member of the channel. Confidentiality is affected; integrity and availability are not.

### Suggested severity (CVSS 3.1)

**4.3 Medium** `CVSS:3.1/AV:N/AC:L/PR:L/UI:N/S:U/C:L/I:N/A:N`

| Metric | Value | Justification |
|---|---|---|
| Attack Vector (AV) | Network | The request is sent over HTTP to the server API. |
| Attack Complexity (AC) | Low | No special conditions: a single repeated request after the removal. |
| Privileges Required (PR) | Low | Needs a regular account that was a channel member before. |
| User Interaction (UI) | None | No action by any other user is needed. |
| Scope (S) | Unchanged | Only data managed by the same Mattermost server is exposed. |
| Confidentiality (C) | Low | Only pinned posts of one channel, for a limited time. |
| Integrity (I) | None | Nothing can be modified. |
| Availability (A) | None | No effect on availability. |

## Evidence (attached files)

| File | What it shows |
|---|---|
| `poc-recording.mp4` | 2-minute screen recording of the full process, from creating the channel to the `200` response after the removal. |
| `request-before-removal.txt` | Raw request and response of step 2: `200` with the pinned post. |
| `request-after-removal.txt` | Raw request and response of step 4: `200` returned after the removal. |
| `server-log-excerpt.txt` | Server log lines with the member-removal event (12:01:03) and the second request (12:01:41), proving the order of events. |

## Pre-submission checklist

- [x] The issue exists in the latest release of the affected component (or, if not, in a supported release, with the exact version stated)
- [x] The issue is reproducible and exploitable (reproduced on a running, self-hosted instance)
- [x] I read the [Mattermost bug bounty program page](https://bugcrowd.com/engagements/mattermost-mbb-public) and confirmed that:
  - [x] The target is in scope
  - [x] The vulnerability type is eligible
  - [x] The issue is not a known issue listed as not worth reporting
- [x] Submitted through one channel only. Mark exactly one:
  - [ ] Bugcrowd
  - [ ] `responsibledisclosure-manual@mattermost.com`
````

Security updates
----------------

Mattermost has a mandatory upgrade policy, and updates are only provided for the latest 3 releases and the current Extended Support Release (ESR). Critical updates are delivered as dot releases. Details on security updates are announced 30 days after the availability of the update.

For more details about the security content of past releases, see the [Security Updates](https://mattermost.com/security-updates/) page on the Mattermost website. For timely notifications about new security updates, subscribe to the [Security Bulletins Mailing List](https://mattermost.com/security-updates/#sign-up).

Contributing to this policy
---------------------------

If you have feedback or suggestions on improving this policy document, please [create an issue](https://github.com/mattermost/mattermost-server/issues/new).
