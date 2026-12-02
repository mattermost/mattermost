# Software requirements file

`software-requirements.yaml` holds the minimum versions published on
[Software and hardware requirements](https://docs.mattermost.com/deployment-guide/software-hardware-requirements.html):
desktop and mobile operating systems, browsers, server operating systems, PostgreSQL and
Elasticsearch/OpenSearch. The tables between the `requirements:start` and `requirements:end`
markers on `software-hardware-requirements.mdx` are generated from it. Edit the file, not the
tables: an edit inside the markers fails the **Software requirements** check.

This file name starts with `_` so the docs site doesn't publish it.

## Drop a version

1. Open a PR that changes `software-requirements.yaml` only, ahead of the release that drops
   the version. Say in the description why, and from which release.
2. The release manager approves it (they own the file in `CODEOWNERS`). Merge it before the
   release's docs PR opens (RC-1). A change merged later is picked up when that PR is next
   updated, until someone commits to the PR by hand; after that, regenerate the page in the PR
   yourself.
3. The release docs PR for the next release regenerates the page from the merged file and lists
   each changed row in its description. Nothing else is needed.

To preview the page in your PR, you can regenerate it yourself (optional; the release docs PR
does it anyway):

```sh
cd .github/scripts && python3 -m release_docs generate requirements
```

Rules for particular rows:

- **PostgreSQL** changes only at an Extended Support Release (ESR), with nine months' notice:
  add the ESR's row with the new minimum to `postgresql.esr_table` at least nine months ahead.
  `postgresql.minimum` must match `MinimumPostgresMajorVersion` in
  `server/public/model/config.go`; change both in the same release.
- **OpenSearch**: when you change `search.opensearch_minimum`, set
  `search.opensearch_minimum_as_of` to `pending`. The release docs PR fills in its release and
  date, which the page shows as "As of Mattermost Server vX.Y (Month YYYY)".

## The check

The **Software requirements** check runs on PRs that change the file, the page or
`server/public/model/config.go`, in every release docs PR, and weekly on master. It fails when:

- the server's PostgreSQL minimum differs from `postgresql.minimum`, or that differs from the
  ESR table;
- a table between the markers was edited by hand, or a marker is missing or broken;
- in the release docs PR, any table doesn't match the file.

A file change that the page doesn't show yet is reported as pending, not a failure: the next
release docs PR picks it up.
