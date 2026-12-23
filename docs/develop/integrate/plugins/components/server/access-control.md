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

### Check many resources or actions at once

To filter a list of resources for one user, such as the reports on a page, or to find out which of several actions they may take on one resource, such as the buttons to show on a report, call `EvaluateAccessControlEvaluations` instead of calling `EvaluateAccessControl` for each check. It needs Mattermost v12.3. The request and response follow the [OpenID AuthZEN Access Evaluations API](https://openid.net/specs/authorization-api-1_0.html#name-access-evaluations-api):

- `Subject` is the user: `Type` is `model.AccessSubjectTypeUser` and `ID` is the user's ID.
- `Evaluations` has one item per check, each with a `Resource` and an `Action`. Every resource has one of your plugin's resource types.
- The request's top-level `Resource` and `Action` are defaults: an item without a `Resource` or an `Action` uses the request's.

The response's `Evaluations` has one `model.AccessDecision` per item, in the same order as the request. Each decision means the same as a decision from `EvaluateAccessControl`, including `IsNoPolicy()`.

- **Every item gets a decision.** When Mattermost can't evaluate an item, because the resource's policy couldn't be evaluated or because it couldn't tell whether the resource has a policy, the decision is a denial for which `IsError()` returns true, and its `Context["error"]` holds the error message. When it can't evaluate an item but the resource has no policy, the decision is "no policy".
- You can send up to 500 items, duplicates included, so split a longer list into several calls. An empty `Evaluations`, more than 500 items or any other invalid request returns an error.
- **If the call returns an error, deny every item.** Apart from invalid requests, it returns one only when Mattermost couldn't evaluate any item, for example because attribute-based access control is unavailable or the user's attributes couldn't be loaded, and also couldn't read whether the resources have a policy. If the engine fails on individual items, even on every item, and that read fails, those items get the error decision instead. Also deny everything if the call returns a `nil` response without an error, which is what the plugin API returns on a server without this method or when the call to the server fails.
- Mattermost loads the user's attributes once, but evaluates each item on its own. If a policy or the user's attributes change while the call is running, different items in the same call can reflect different states. The first call for a policy that isn't cached yet is slower than later ones, because Mattermost compiles the policy first.

To filter resources, give each item its own `Resource` and set the action once at the top level:

```go
func (p *Plugin) filterReports(userID string, reportIDs []string, action string) []string {
	evaluations := make([]model.AccessEvaluationItem, 0, len(reportIDs))
	for _, reportID := range reportIDs {
		evaluations = append(evaluations, model.AccessEvaluationItem{Resource: &model.AccessResource{Type: reportResourceType, ID: reportID}})
	}
	resp, appErr := p.API.EvaluateAccessControlEvaluations(&model.AccessEvaluationsRequest{
		Subject:     model.AccessSubject{Type: model.AccessSubjectTypeUser, ID: userID},
		Action:      &model.AccessAction{Name: action},
		Evaluations: evaluations,
	})
	if appErr != nil || resp == nil || len(resp.Evaluations) != len(reportIDs) {
		p.API.LogWarn("Reports access check failed, denying all", "action", action)
		return nil
	}

	var allowed []string
	for i, reportID := range reportIDs {
		decision := resp.Evaluations[i]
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

To check actions, set the resource once at the top level and give each item its own `Action`:

```go
func (p *Plugin) allowedReportActions(userID, reportID string, actions []string) map[string]bool {
	allowed := make(map[string]bool, len(actions))

	evaluations := make([]model.AccessEvaluationItem, 0, len(actions))
	for _, action := range actions {
		evaluations = append(evaluations, model.AccessEvaluationItem{Action: &model.AccessAction{Name: action}})
	}
	resp, appErr := p.API.EvaluateAccessControlEvaluations(&model.AccessEvaluationsRequest{
		Subject:     model.AccessSubject{Type: model.AccessSubjectTypeUser, ID: userID},
		Resource:    &model.AccessResource{Type: reportResourceType, ID: reportID},
		Evaluations: evaluations,
	})
	if appErr != nil || resp == nil || len(resp.Evaluations) != len(actions) {
		p.API.LogWarn("Actions access check failed, denying all", "report_id", reportID)
		return allowed
	}

	for i, action := range actions {
		decision := resp.Evaluations[i]
		if decision.IsNoPolicy() {
			allowed[action] = p.defaultReportAccess(userID, reportID, action)
			continue
		}
		allowed[action] = decision.Decision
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

For files, use `HasPermissionToFileAction(sessionID, fileID, action)` when your plugin serves file contents or attaches files for users. It needs Mattermost v12.0, or v11.7.12, v11.10.3, v11.11.1 or a later patch release of those versions.

- `sessionID` is the session of the user making the request. In `ServeHTTP`, it's `c.SessionId` from the `*plugin.Context`.
- `action` is a permission policy action:
  - `upload_file_attachment` and `download_file_attachment` (supported since v12.0, v11.7.12, v11.10.3, and v11.11.1).
  - `create_burn_on_read_post` (supported since v12.1).
  - `channel_read_access`, `channel_write_access`, and `channel_management_access` (supported with core channel-access enforcement since v12.3).

  Earlier servers return `false` for actions they do not recognize, so plugins targeting older Mattermost versions should check `GetServerVersion` before passing actions added in newer releases.

It evaluates the policies that apply to the file's channel for that session's user, and returns `true` if the action is allowed. It returns `false` for any unrecognized action, an invalid, expired, or revoked session, a missing or soft-deleted file, a file that isn't in a channel, or an evaluation error, and `true` when attribute-based access control (or the action's enforcement) is turned off. From Mattermost v12.3, it also returns `false` for deactivated users and files whose channel is not a standard message channel. Because `HasPermissionToChannel` checks RBAC permissions only, plugins serving files on Mattermost v12.3 and later should also check `channel_read_access` (via `HasPermissionToChannelAction` or `HasPermissionToFileAction`) in addition to the user's ordinary channel permissions.

```go
func (p *Plugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
	fileID := r.URL.Query().Get("file_id")

	if !p.API.HasPermissionToFileAction(c.SessionId, fileID, model.AccessControlPolicyActionDownloadFileAttachment) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	// ... check channel RBAC permissions (and channel_read_access on v12.3+), then serve the file ...
}
```

For channel-scoped actions when you have a target channel ID — such as before uploading or attaching a file into a channel where no `fileID` exists yet — use `HasPermissionToChannelAction(sessionID, channelID, action)`. It needs Mattermost v12.3.

- `sessionID` is the session of the user making the request. In `ServeHTTP`, it's `c.SessionId` from the `*plugin.Context`.
- `channelID` is the 26-character ID of the target channel.
- `action` is a permission policy action: `upload_file_attachment`, `download_file_attachment`, `create_burn_on_read_post`, `channel_read_access`, `channel_write_access`, or `channel_management_access`.

It evaluates the attribute-based permission policies and built-in enforcement rules that apply to the channel for that session's user, and returns `true` if the action is allowed:

- **Request-scoped session attributes:** Because the evaluation is not tied to an HTTP user request, request-scoped session attributes (IP address, user agent fields, and the proxy's `tls_device_id`) are absent and rules that require them deny, while cached client-provided session attributes are included.
- **Direct and group message channels:** From Mattermost v12.4, admins can restrict direct and group messages with their own [permission policy actions](/administration-guide/manage/admin/abac-dm-gm-permission-actions). On a direct or group message channel, `channel_read_access` is evaluated as the **Read Direct and Group Messages** policy (`dm_gm_read_access`), and `channel_write_access` and `channel_management_access` as the **Write Direct and Group Messages** policy (`dm_gm_write_access`). Rules about the conversation's other members are evaluated against that conversation. Pass the `channel_*` actions; the `dm_gm_*` actions themselves aren't accepted and return `false`. File and burn-on-read actions are evaluated on direct and group channels as on any other channel.
- **System admins:** Users with `manage_system` are exempt for `channel_management_access`, except on direct and group message channels, where the Write Direct and Group Messages policy binds them too.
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
	if !p.API.HasPermissionToChannelAction(c.SessionId, channelID, model.AccessControlPolicyActionChannelWriteAccess) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !p.API.HasPermissionToChannelAction(c.SessionId, channelID, model.AccessControlPolicyActionUploadFileAttachment) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	// ... check archive status as needed, then upload file to channel ...
}
```
