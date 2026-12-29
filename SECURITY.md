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

1. **Verified exploitability in Mattermost.** Confirm the issue is exploitable in a running Mattermost instance. Automated tools and AI-assisted audits often flag code patterns that look concerning in isolation but are not exploitable because of runtime behavior. Findings that cannot be exploited in Mattermost are not valid vulnerabilities.
2. **Environment setup.** Mattermost version, deployment type, relevant configuration, and the starting conditions (account roles, permissions, teams, channels, licenses, feature flags).
3. **Exploitation steps.** Numbered, exact, and reproducible from a clean instance.
4. **Impact demonstration.** Evidence of the security impact (what an attacker gains, and from which privilege level).
5. **Proof of concept video (strongly recommended).** A screen recording of the full process reduces ambiguity, avoids follow-up questions and speeds up validation.

Report checklist:

```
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

After a report is submitted
---------------------------

- **Submission closed on Bugcrowd and you disagree:** request a second review from the Bugcrowd team and explain in detail why the submission should not have been closed.
- **Any other problem** (for example, a second review that expired without a response): email [responsibledisclosure@mattermost.com](mailto:responsibledisclosure@mattermost.com) with your Bugcrowd submission ID and a description of what is happening.

For a more detailed description of the disclosure process and a list of researchers who have previously contributed to the disclosure program, see [Report a Security Vulnerability](https://mattermost.com/security-vulnerability-report/) on the Mattermost website.

Security updates
----------------

Mattermost has a mandatory upgrade policy, and updates are only provided for the latest 3 releases and the current Extended Support Release (ESR). Critical updates are delivered as dot releases. Details on security updates are announced 30 days after the availability of the update.

For more details about the security content of past releases, see the [Security Updates](https://mattermost.com/security-updates/) page on the Mattermost website. For timely notifications about new security updates, subscribe to the [Security Bulletins Mailing List](https://mattermost.com/security-updates/#sign-up).

Contributing to this policy
---------------------------

If you have feedback or suggestions on improving this policy document, please [create an issue](https://github.com/mattermost/mattermost-server/issues/new).
