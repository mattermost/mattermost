---
title: "Enforce access control in your plugin"
sidebar_position: 30
---

From Mattermost v11.11, a plugin can protect its own resources, such as reports, agents or dashboards, with [attribute-based access control](/administration-guide/manage/admin/attribute-based-access-control) policies. Each policy holds rules that compare a user's attributes with the conditions the rule sets, and your plugin asks Mattermost whether a user may perform an action on a resource.

Mattermost also enforces its own permission policies, which restrict actions in channels such as uploading and downloading files. A plugin that performs one of those actions for users should check them too. See [Respect permission policies](#respect-permission-policies).

Policy evaluation needs a Mattermost Entry or Enterprise Advanced license, with [attribute-based access control enabled](/administration-guide/configure/system-attributes#enable-attribute-based-access-control). For the method reference, see the [server plugin SDK reference](/developers/integrate/reference/server#API.EvaluateAccessControl).

## How plugin policies work

A plugin policy protects one resource:

- **ID**: the resource's own ID, which must be a 26-character Mattermost ID, such as one created with `model.NewId()`. Resources without such an ID can't have a policy. Policy IDs are shared with every other policy on the server, so use the resource's own ID rather than one you make up.
- **Type**: `<pluginID>:<resourceType>`, for example `com.example.reports:report`. The plugin ID must be the calling plugin's ID. The resource type is your choice: up to 64 letters, digits, dots, dashes and underscores.
- **Name**: a name for the policy, required.
- **Rules**: one or more rules. Each rule has an `Expression` and the `Actions` it allows, and can have a `Name`.

Action names are also your choice, such as `view`, `edit` or `run_report`. Each one must use lowercase letters, digits and single underscores between words (`^[a-z0-9]+(_[a-z0-9]+)*$`), and be at most 64 characters long.

Rule expressions are written in CEL (Common Expression Language), the same language the System Console uses for access rules. For example, `user.attributes.Department == "Engineering"`. See the [policy expression reference](/administration-guide/manage/admin/abac-policy-expressions) for the attributes, operators and functions you can use. A plugin rule can use the user's attributes (`user.attributes.<name>`) and the built-in user fields such as `user.email`. Plugin resources have no attributes of their own and evaluation has no session, so a rule that uses `resource.attributes` or `user.session` doesn't match.

When Mattermost evaluates an action on a resource:

- The rules that list the action are combined with OR: the user is allowed if they match any of them.
- If the policy has no rule for the action, the user is denied.
- If a rule can't be evaluated, for example because the user doesn't have an attribute the rule uses, it doesn't match.
- If there's no policy for the resource, the decision is "no policy", and your plugin applies its own default.

Plugin policies are simpler than the policies admins create in the System Console. They can't import other policies or have roles or a team scope. Mattermost sets their version to `v0.5`.

## Save a policy

Use `SaveAccessControlPolicy` to create or update the policy for a resource:

```go
const reportResourceType = "com.example.reports:report"

func (p *Plugin) saveReportPolicy(actingUserID, reportID, reportName string) error {
	_, appErr := p.API.SaveAccessControlPolicy(actingUserID, &model.AccessControlPolicy{
		ID:   reportID,
		Name: reportName,
		Type: reportResourceType,
		Rules: []model.AccessControlPolicyRule{
			{
				Name:       "Engineering can view",
				Actions:    []string{"view"},
				Expression: `user.attributes.Department == "Engineering"`,
			},
			{
				Name:       "Engineering leads can edit",
				Actions:    []string{"edit", "delete"},
				Expression: `user.attributes.Department == "Engineering" && user.attributes.Role == "Lead"`,
			},
		},
	})
	if appErr != nil {
		return appErr
	}
	return nil
}
```

Things to know about saving:

- `actingUserID` must be an existing user. The change is validated and recorded in the audit log as that user.
- **Mattermost doesn't check that the acting user may change the policy.** Your plugin decides who can, for example by checking `p.API.HasPermissionTo(actingUserID, model.PermissionManageSystem)`, or by its own rules about who manages the resource.
- If the acting user isn't a system admin, they must match every rule of the policy they save. This stops users from locking themselves out.
- The policy's type can't be changed after the policy is created.
- Mattermost checks each expression when you save, and refuses a policy with an invalid one.

`GetAccessControlPolicy(id)` reads a policy back, and `DeleteAccessControlPolicy(actingUserID, resourceType, id)` deletes it. Both return a not-found error for a policy that doesn't exist or belongs to another plugin. Delete a resource's policy when you delete the resource.

### When attribute-based access control is unavailable

From Mattermost v12.3, `GetAccessControlPolicy` and `DeleteAccessControlPolicy` keep working when attribute-based access control is unavailable, for example after a license lapses or when an admin turns it off. This lets your plugin show an admin the restrictions on a resource, and remove them, even though they can't be enforced:

- `GetAccessControlPolicy` returns the policy as stored, without normalization. Attribute references in rule expressions come back in their stored, ID-encoded form (for example `user.id_<groupID>.id_<fieldID>`) rather than as `user.attributes.<name>`, so a policy editor needs to expect that form while attribute-based access control is unavailable. Use this policy to display the restriction only, and don't pass it back to `SaveAccessControlPolicy`. Read it again once attribute-based access control is available.
- `DeleteAccessControlPolicy` deletes the policy directly.
- `SaveAccessControlPolicy` still needs attribute-based access control, and returns an error without it.

Earlier versions return a not-implemented error from `GetAccessControlPolicy` and `DeleteAccessControlPolicy` in this situation. Your plugin can use that error to tell that the server predates this behavior.

## Check access

Call `EvaluateAccessControl(userID, resourceType, resourceID, action)` before you let a user act on a resource. It returns a `*model.AccessDecision`:

- **Allowed**: `Decision` is `true`.
- **Denied**: `Decision` is `false`.
- **No policy**: no policy protects the resource. `Decision` is `true`, `Context["reason"]` is `"no_policy"`, and `IsNoPolicy()` returns `true`. Don't treat this as a grant: apply your plugin's own default instead.

**Fail closed.** If `EvaluateAccessControl` returns an error, Mattermost couldn't make a decision, and your plugin must deny the action. That includes a resource that has a policy while attribute-based access control is disabled or unlicensed. Also treat a `nil` decision as a denial: on a server without this method, or when the call to the server fails, the plugin API returns `nil` for both the decision and the error.

```go
func (p *Plugin) canAccessReport(userID, reportID, action string) bool {
	decision, appErr := p.API.EvaluateAccessControl(userID, reportResourceType, reportID, action)
	if appErr != nil || decision == nil {
		p.API.LogWarn("Access check failed, denying", "report_id", reportID, "action", action)
		return false
	}
	if decision.IsNoPolicy() {
		// No policy protects this report: use the plugin's own rules.
		return p.defaultReportAccess(userID, reportID, action)
	}
	return decision.Decision
}
```

When attribute-based access control is unavailable, Mattermost still checks whether the resource has a policy. A resource without one gets the "no policy" decision, so your plugin keeps working on servers that don't use attribute-based access control.

### Check many resources at once

To filter a list of resources for one user, such as the reports on a page, call `EvaluateAccessControlBatch(userID, resourceType, action, resourceIDs)` instead of calling `EvaluateAccessControl` for each one. It needs Mattermost v12.3. Mattermost loads the user's attributes once for the whole batch, and returns a `map[string]*model.AccessDecision` keyed by resource ID.

Each decision in the map means the same as a decision from `EvaluateAccessControl`, including `IsNoPolicy()`. A few rules apply to the batch as a whole:

- You can pass up to 500 distinct resource IDs. Duplicates are ignored. More than 500 returns an error, so split a longer list into several calls.
- **A resource ID that is missing from the map must be denied.** Mattermost leaves out a resource when its policy couldn't be evaluated, or when it couldn't tell whether the resource has a policy.
- **If the call returns an error, deny every resource.** The error means the whole batch failed, for example because of an invalid argument or because the store couldn't be read. Also deny everything if the call returns a `nil` map without an error, which is what the plugin API returns on a server without this method.
- When a resource can't be evaluated, Mattermost checks whether it has a policy, as `EvaluateAccessControl` does. A resource without a policy gets the "no policy" decision, and one with a policy is left out of the map.
- Mattermost loads the user's attributes once, but evaluates each resource on its own. If a policy or the user's attributes change while the call is running, different resources in the same batch can reflect different states. The first call for a policy that isn't cached yet is slower than later ones, because Mattermost compiles the policy first.

```go
func (p *Plugin) filterReports(userID string, reportIDs []string, action string) []string {
	decisions, appErr := p.API.EvaluateAccessControlBatch(userID, reportResourceType, action, reportIDs)
	if appErr != nil {
		p.API.LogWarn("Batch access check failed, denying all", "action", action)
		return nil
	}

	var allowed []string
	for _, reportID := range reportIDs {
		decision, ok := decisions[reportID]
		if !ok || decision == nil {
			// Not evaluated: deny.
			continue
		}
		if decision.IsNoPolicy() {
			if p.defaultReportAccess(userID, reportID, action) {
				allowed = append(allowed, reportID)
			}
			continue
		}
		if decision.Decision {
			allowed = append(allowed, reportID)
		}
	}
	return allowed
}
```

## Build a policy editor

If your plugin lets admins write rules, these methods help its UI check an expression, test it against users and list the attributes a rule can use. Each takes an `actingUserID` and runs as that user. As with saving, Mattermost doesn't check that this user may make the call, so check permissions in your plugin first.

| Method | Use |
|---|---|
| `CheckAccessControlExpression(actingUserID, resourceType, expression)` | Checks an expression. Returns a list of errors, each with `Line`, `Column` and `Message`; an empty list means the expression is valid. |
| `CheckAccessControlExpressionForSearch(actingUserID, resourceType, expression)` | Checks an expression like `CheckAccessControlExpression`, and also reports anything that would stop Mattermost from using it to search for users, such as a session attribute or a function with no search equivalent. Needs Mattermost v12.3. Use it instead of `CheckAccessControlExpression` when your plugin also uses a policy to find the users who match it, for example to decide who receives a notification. An empty list means the expression is valid for both checking access and searching. |
| `QueryUsersForAccessControlExpression(actingUserID, resourceType, expression, term, cursorID, limit)` | Lists the users who match an expression, optionally filtered by a search term, so an admin can test a rule. Returns `Users` and `Total`. `limit` defaults to 50 and is capped at 100; pass the last user's ID as `cursorID` for the next page. |
| `GetAccessControlFieldsAutocomplete(actingUserID, after, limit)` | Lists the attributes a rule can use: the built-in user fields first, then user attributes. Pass an empty `after` to start at the beginning. `limit` defaults to 50 and is capped at 100. |
| `GetAccessControlVisualAST(actingUserID, resourceType, expression)` | Converts an expression to a list of conditions, each with an attribute, an operator and a value, so your UI can show it as a table. Returns an error for an expression that can't be shown that way, such as one that joins conditions on different attributes with OR. |

Like the rest of the plugin API, these methods run in your plugin's server. For your web app to use them, add routes to your plugin's `ServeHTTP` that call them, and call those routes from the web app.

## Respect permission policies

Admins can restrict what users can do in channels with [permission policies](/administration-guide/manage/admin/abac-system-wide-policies#permission-policies), such as who can upload and download files. If your plugin performs one of these actions for users, check the policies before it does.

For files, use `HasPermissionToFileActionForRequest(sessionID, fileID, action, requestID)` inside `ServeHTTP` (or `HasPermissionToFileAction(sessionID, fileID, action)` outside an HTTP request) when your plugin serves file contents or attaches files for users. `HasPermissionToFileAction` needs Mattermost v12.0, or v11.7.12, v11.10.3, v11.11.1 or a later patch release of those versions; `HasPermissionToFileActionForRequest` needs Mattermost v12.3.

- `sessionID` is the session of the user making the request. In `ServeHTTP`, it's `c.SessionId` from the `*plugin.Context`.
- `requestID` is `c.RequestId` from the `*plugin.Context` in `ServeHTTP`.
- `action` is a permission policy action:
  - `upload_file_attachment` and `download_file_attachment` (supported since v12.0, v11.7.12, v11.10.3, and v11.11.1).
  - `create_burn_on_read_post` (supported since v12.1).
  - `channel_read_access`, `channel_write_access`, and `channel_management_access` (supported with core channel-access enforcement since v12.3).

  Earlier servers return `false` for actions or RPC methods they do not recognize, so plugins targeting older Mattermost versions should check `GetServerVersion` before calling `HasPermissionToFileActionForRequest` or passing actions added in newer releases.

It evaluates the policies that apply to the file's channel for that session's user, and returns `true` if the action is allowed. It returns `false` for any unrecognized action, an invalid, expired, or revoked session, a missing or soft-deleted file, a file that isn't in a channel, or an evaluation error, and `true` when attribute-based access control (or the action's enforcement) is turned off. From Mattermost v12.3, it also returns `false` for deactivated users and files whose channel is not a standard message channel. Because `HasPermissionToChannel` checks RBAC permissions only, plugins serving files on Mattermost v12.3 and later should also check `channel_read_access` (via `HasPermissionToChannelActionForRequest` / `HasPermissionToFileActionForRequest`, or their non-request variants outside `ServeHTTP`) in addition to the user's ordinary channel permissions.

```go
func (p *Plugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
	fileID := r.URL.Query().Get("file_id")

	if !p.API.HasPermissionToFileActionForRequest(c.SessionId, fileID, model.AccessControlPolicyActionDownloadFileAttachment, c.RequestId) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	// ... check channel RBAC permissions (and channel_read_access on v12.3+), then serve the file ...
}
```

For channel-scoped actions when you have a target channel ID — such as before uploading or attaching a file into a channel where no `fileID` exists yet — use `HasPermissionToChannelActionForRequest(sessionID, channelID, action, requestID)` inside `ServeHTTP`, or `HasPermissionToChannelAction(sessionID, channelID, action)` outside an HTTP request. Both need Mattermost v12.3.

- `sessionID` is the session of the user making the request. In `ServeHTTP`, it's `c.SessionId` from the `*plugin.Context`.
- `channelID` is the 26-character ID of the target channel.
- `action` is a permission policy action: `upload_file_attachment`, `download_file_attachment`, `create_burn_on_read_post`, `channel_read_access`, `channel_write_access`, or `channel_management_access`.
- `requestID` is `c.RequestId` from the `*plugin.Context` in `ServeHTTP`.

It evaluates the attribute-based permission policies and built-in enforcement rules that apply to the channel for that session's user, and returns `true` if the action is allowed:

- **Request-scoped session attributes:** `HasPermissionToFileActionForRequest` and `HasPermissionToChannelActionForRequest` include the active request's server-derived session attributes (`ip_address`, `user_agent_*`) and proxy `tls_device_id` alongside cached client-provided session attributes, as long as `requestID`, the calling plugin ID, and `sessionID` all match an in-flight `ServeHTTP` request. Those attributes are cleared as soon as `ServeHTTP` returns, and concurrent requests on the same session stay isolated. Calling either method outside an active HTTP request or with a mismatched ID — or calling `HasPermissionToFileAction` / `HasPermissionToChannelAction` without a request ID — omits request-scoped attributes so rules that require them deny.
- **Built-in exemptions:** Direct and group message channels are exempt for `channel_read_access`, `channel_write_access`, and `channel_management_access` (always allowed), while file and burn-on-read actions are still evaluated on direct and group channels. System admins (`manage_system`) are exempt for `channel_management_access`.
- **Channel resolution and archive status:** Only standard message channels (open, private, direct, and group) resolve; unknown channels and opaque backing channel IDs (such as space or legacy board channels) return `false`. Archived message channels (`DeleteAt != 0`) are still evaluated, so check archive status separately when appropriate.
- **Fail-closed behavior and server versions:** It returns `false` for any unrecognized action, an invalid, expired, idle-timed-out, or revoked session, a deactivated user, an invalid or unknown channel, an evaluation error, or an RPC failure (including calling it on a server older than v12.3). Plugins that support Mattermost versions older than v12.3 should check `GetServerVersion` before calling it. It returns `true` when attribute-based access control (or the action's enforcement) is turned off, as long as the session, user, channel, and action are valid.
- **RBAC and channel-access parity:** `HasPermissionToChannel` checks RBAC permissions only and does not enforce `channel_read_access`, `channel_write_access`, or `channel_management_access`. To match core API enforcement for uploads, check the RBAC permission, `channel_write_access`, and `upload_file_attachment`:

```go
func (p *Plugin) handleUpload(c *plugin.Context, w http.ResponseWriter, r *http.Request, channelID string) {
	userID := r.Header.Get("Mattermost-User-Id")
	if userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !p.API.HasPermissionToChannel(userID, channelID, model.PermissionUploadFile) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !p.API.HasPermissionToChannelActionForRequest(c.SessionId, channelID, model.AccessControlPolicyActionChannelWriteAccess, c.RequestId) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !p.API.HasPermissionToChannelActionForRequest(c.SessionId, channelID, model.AccessControlPolicyActionUploadFileAttachment, c.RequestId) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	// ... check archive status as needed, then upload file to channel ...
}
```
