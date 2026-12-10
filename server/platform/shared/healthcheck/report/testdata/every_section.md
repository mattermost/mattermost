# Health report

- **Generated:** 2026-11-18 09:50 UTC
- **Last checked:** 2026-11-18 09:30 UTC
- **Site URL:** https://chat.example.com
- **Server version:** 12.3.0
- **License:** Enterprise
- **Licensed to:** Example Corp

## Summary

2 critical, 2 warnings, 1 info, 1 couldn't run

## Critical

### \[Notifications\] PushNotificationServer does not use https:// `PUSH_BAD_SCHEME`

PushNotificationServer http://push.example.com uses http://, so push notifications are sent in cleartext.

**How to fix it:** Prefix `PushNotificationServer` with `https://` and verify reachability from the app node.

[Open this setting in the System Console](https://chat.example.com/admin_console/environment/push_notification_server)

[Read the documentation](https://docs.mattermost.com/configure/environment-configuration-settings.html#push-notification-server)

### \[Updates\] Mattermost version is past end-of-life `VERSION_EOL`

Running Mattermost 11.0.4. Support for this release line ended on 2026-01-15.

**How to fix it:** Plan a staged upgrade to a supported release, listed at https://docs.mattermost.com/product-overview/mattermost-server-releases.html.

## Warning

### \[Authentication\] AD/LDAP synchronization has not run recently `LDAP_SYNC_OLD`

### \[Platform\] File storage disk space is low on app-1.example.com `FILESTORE_DISK_LOW`

The volume containing FileSettings.Directory has 9.0 GiB (9.00%) available of 100.0 GiB.

**How to fix it:** Expand the volume.

[Open this setting in the System Console](https://chat.example.com/admin_console/environment/file_storage)

## Info

### \[experimental\] A rule in an \`experimental\` area this build does not know `CUSTOM`

Shown under its raw area name. Pasting `@channel` stays inert, and https://example.com/a_b stays linked. `@all` is code, and a lone \` stays a backtick.

## Couldn't run

- **Host load is high on app-2.example.com** `NODE_HOST_LOAD_HIGH` (Info): The server tried to collect the diagnostics this check needs, and failed. The error in the details says why, such as a missing permission or an unreadable path. Check the server logs from that time. If the error doesn't point to a cause on this server, report it with the logs.
  - `error`: error while getting CPU statistics: open /proc/loadavg: permission denied

## Muted

- **Site URL is not HTTPS** `SITE_URL_HTTP` (Warning): SiteURL http://chat.example.com does not use https://.
  - **How to fix it:** Serve Mattermost over HTTPS and update `SiteURL`, as described at https://docs.mattermost.com/configure/web-server.html.
- **GOMAXPROCS exceeds the container CPU limit** `GOMAXPROCS` (Warning, Couldn't run): `GOMAXPROCS` is 16 and the container CPU limit is 4.

## Resolved

- Site URL is empty `SITE_URL_EMPTY`
