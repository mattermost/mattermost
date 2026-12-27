---
title: "Control who can use a property field"
sidebar_position: 22
---

From Mattermost v12.2, each field in a version 3 property group has a `permissions` object. It decides who can change the field, who can read and change its options, and who can read and change its values. Mattermost checks it for every caller: people using the web app or the REST API, plugins using the plugin API, and Mattermost itself.

The `permissions` object replaces the settings that earlier versions used: the `protected`, `source_plugin_id`, `access_mode` and `owners` attributes, and the `permission_field`, `permission_values` and `permission_options` levels. If your plugin also runs on Mattermost v12.1 or earlier, see [Earlier versions](#earlier-versions).

This page builds on [Store custom data with the property system](/developers/integrate/plugins/components/server/property-system), which explains groups, fields, options and values.

## Which fields have permissions

Permissions apply to fields in version 3 property groups. So far, the only version 3 group is the built-in `access_control` group, which holds user attributes, Global Attribute templates and channel attributes. It became a version 3 group in Mattermost v12.2.

Fields in a custom group your plugin registers with `RegisterPropertyGroup` are version 1 fields. They can't have a `permissions` object, and Mattermost doesn't check who reads or writes them.

## Actions

Mattermost checks five actions separately:

| Action | What it allows |
|---|---|
| `field.write` | Changing or deleting the field, including its `permissions` object. |
| `option.read` | Seeing the field's options. |
| `option.write` | Creating, changing or deleting options. |
| `value.read` | Reading values. |
| `value.write` | Creating, changing or deleting values. |

There's no `field.read`. Anyone who can reach a field can read its name, type and `attrs`. A caller without `option.read` still gets the field, but with an empty option list.

Each action is granted on its own. No action includes another, so `value.write` doesn't include `value.read`.

## The permissions object

```json
{
  "restrictions": {
    "field":  { "write": "sysadmin" },
    "option": { "read": "everyone", "write": "sysadmin" },
    "value":  { "read": "sysadmin", "write": "none" }
  },
  "grants": [
    {
      "type": "plugin",
      "id": "com.example.hr-sync",
      "allow": ["field.write", "option.read", "option.write", "value.read", "value.write"]
    }
  ]
}
```

A caller can perform an action when either of these is true:

- The caller is a person, and they meet the level that `restrictions` sets for the action.
- An entry in `grants` names the caller and lists the action.

Grants only add access. There's no way to write a rule such as "everyone except this user".

A missing setting always means nobody. A level left out of `restrictions` is stored as `none`. A field with no `restrictions` at all admits only the identities in `grants`.

### Restrictions

`restrictions` sets the level a person needs for each action. From most to least restrictive:

| Level | Who it admits |
|---|---|
| `none` | No one. Only `grants` can allow the action. |
| `sysadmin` | System admins. |
| `admin` | System admins, and admins of the object the action is measured against (see below). |
| `creator` | Everyone `admin` admits, and the object's creator. Only valid on fields whose object type is `post` or `channel`. |
| `member` | Everyone `creator` admits, and members of the object the action is measured against. |
| `everyone` | Any logged-in user. |

`admin`, `creator` and `member` depend on which object the action is measured against:

- `field.write`, `option.read` and `option.write` are measured against where the field is defined, set by its `target_type` and `target_id`.
- `value.read` and `value.write` are measured against the object the value belongs to. For example, on a channel field, `member` means a member of the channel the value is on.

| Measured against | `admin` means | `creator` means | `member` means |
|---|---|---|---|
| A field defined for the whole system | System admin | The field's creator | Any logged-in user |
| A field defined for a team | Team admin | The field's creator | Team member |
| A field defined for a channel | Channel admin | The field's creator | Channel member |
| A value on a channel | Admin of that channel | The channel's creator | Member of that channel |
| A value on a post | Admin of the post's channel | The post's author | Member of the post's channel |
| A value on a user | Same as the field | Not allowed on user fields | Same as the field |

A field's creator counts as `creator` only while they can still access the team or channel the field is defined for.

User attributes are defined for the whole system, and their values belong to users. So for a user attribute, `member` means any logged-in user, and `admin` means a system admin.

No level means "the user the value belongs to". For example, `value.read: sysadmin` on a user attribute also hides each user's own value from them. For writes, the REST API adds its own check. So with `value.write: member` on a user attribute, each user can set their own value, but changing another user's value also needs the `edit_other_users` permission. For a bot, managing the bot is enough, unless the bot is a system admin. See [REST API checks](#rest-api-checks).

Local-mode sessions, such as [mmctl](/administration-guide/manage/mmctl-command-line-tool) run with `--local`, meet every level, with two exceptions. They can't write values on a field that's synced from an identity provider, owned by a plugin or service, or protected. And masking still applies to them.

### Grants

Each entry in `grants` names one identity and the actions it can perform:

| Key | Meaning |
|---|---|
| `type` | `plugin`, `service`, `role` or `user`. |
| `id` | For a plugin, its manifest ID. For a service, the service's name, such as `ldap`, `saml` or `openid` for attribute sync. For a role, a system role name, such as `system_user` or a custom system role. For a user, the user's ID. |
| `allow` | Required, with at least one of the five actions. |
| `scopes` | Optional. Limits the grant to calls made with one of these scopes. See [Scopes](#scopes). |

How Mattermost matches a grant to a caller:

- **Plugins and services are checked against grants only.** `restrictions` never applies to them, not even `everyone`. A plugin without a grant can't read a field's values or options.
- **People match `user` grants with their user ID, and `role` grants for system roles they hold.** Team and channel roles don't match. A person never matches a `plugin` or `service` grant.
- **The ID `*` matches every plugin, or every service.** It's only allowed in `plugin` and `service` grants. It also covers plugins installed later. To give an action to every person, use `everyone` in `restrictions` instead.
- **A grant doesn't exempt a caller from masking.** To do that, list the identity in `masking.except`.

A field can have up to 64 grants. An `id` can be up to 255 characters. A field linked to a template can't grant `option.read`, because its options belong to the template.

#### Scopes

Scopes let a plugin split up its own access. For example, a plugin that syncs from several systems can use one scope for each system.

To make a call with a scope, set `ActingAsScope` in `model.PropertyRequestOptions`. A grant with `scopes` matches only calls made with one of those scopes. A grant without `scopes` matches every call.

Only these plugin API methods take a scope: `UpsertPropertyValueWithOptions`, `UpsertPropertyValuesWithOptions`, `DeletePropertyValueWithOptions`, `DeletePropertyValuesForTargetWithOptions` and `DeletePropertyValuesForFieldWithOptions`. They all write or delete values. So a grant with `scopes` is only useful for `value.write`.

A grant can have up to 32 scopes. Each scope can be up to 64 characters and may contain only letters, digits, `.`, `_`, `:` and `-`.

### Masking

Masking is for fields where the values themselves are sensitive, such as a clearance level. On a masked field, each caller sees only the values that match what they hold themselves, called their **holdings**. For example, a user cleared to Secret doesn't learn that a Top Secret level exists.

Masking only narrows reads that the field already allows. It never gives anyone access.

```json
"masking": {
  "mask_by_field_id": "",
  "except": [{ "type": "plugin", "id": "com.example.hr-sync" }]
}
```

A field is masked when `masking` is present, even as `{}`. What a caller sees depends on the field's type:

| Field type | What the caller sees |
|---|---|
| `select`, `multiselect` | Only options the caller holds. |
| `rank` | Only options ranked at or below the highest rank the caller holds. |
| `graph` | Only options at or below an option the caller holds. |
| Other types | The value, only if it's exactly the same as the caller's own value. |

The same filter applies to the field's options.

Where holdings come from:

- On a **user attribute**, a caller's holdings are their own value on the same field.
- Fields linked to a **template** use the template's masking, and can't have masking of their own. On the template, `mask_by_field_id` names the user attribute that holds callers' values. That user attribute must be linked to the template. If `mask_by_field_id` is empty, a linked user attribute uses the caller's own value on it, and callers see nothing on a linked channel or post field.
- A channel or post field that isn't linked to a template can't be masked, because there are no caller values to compare with. Link it to a masked template instead.

Other rules:

- **A caller with no holdings sees nothing.** That includes every plugin, because plugins hold no values. To let a plugin read a masked field in full, list it in `except`.
- **`except` lists identities that see everything.** Entries take a `type` and `id` like grants, but `*` isn't allowed.
- **When in doubt, masking hides.** If Mattermost can't work out what a caller holds, for example because a lookup failed, it hides the value.
- **Masking also limits some writes:**
  - A caller can't overwrite a stored value unless they can see all of it.
  - Only identities in `except` can create, change or delete the options of a masked field.
  - Users can't change their own holdings. If they could, they could see more by editing their own value. So a user attribute that holds callers' values for masking can't have `value.write` set to `member` or `everyone`.

## How Mattermost checks access

Mattermost checks every read and write against the field's `permissions`, whether it comes from the REST API, the plugin API or Mattermost itself:

| Operation | Action checked |
|---|---|
| Read a field | None. The options are emptied without `option.read`, and filtered by masking. |
| Read options | `option.read`, then masking. |
| Create, change or delete options | `option.write`. On a masked field, the caller must also be in `except`. |
| Change a field | `field.write`, checked against the field as it's stored. A change that only touches the options checks `option.write` instead. |
| Delete a field | `field.write`. |
| Read or search values | `value.read`, then masking. Values the caller can't read are left out; the request doesn't fail. |
| Create, change or delete values | `value.write`, and masking's write rules. Through the REST API, the whole request fails if any value in it is refused. |

Because `field.write` is checked against the stored field, a caller can't give themselves `field.write` in the same change that uses it.

### Lock a field's definition

Setting `field.write` to `none` stops every person from changing or deleting the field. Identities with a `field.write` grant can still change and delete it. A plugin can use this to keep a field it manages away from everyone else.

Only the plugin API can set `field.write` to `none`. The REST API refuses it, so that system admins can always change fields created through the REST API.

### REST API checks

Before the REST API checks `permissions`, it checks whether the caller can access the object the value belongs to. `permissions` can't loosen this check:

| Values on | Reading needs | Writing needs |
|---|---|---|
| A user | Being able to see the user. Always allowed for your own values. | The `edit_other_users` permission, or managing the bot whose values they are. Always allowed for your own values. Only system admins can write a system admin's values. |
| A channel | Being able to read the channel. | The permission to manage the channel's properties. In a direct or group message, being able to read it. |
| A post | Being able to read the post's channel. | Being able to post in the channel. |

For example, `value.read: everyone` on a channel field doesn't let anyone read the values of a channel they can't read. The plugin API doesn't make this check, because a plugin isn't a user.

## Set permissions from a plugin

Plugin API methods take and return `*model.PropertyField`, which has a `Permissions` field. Mattermost identifies your plugin by its manifest ID. It checks your plugin only against grants with `"type": "plugin"`.

This example creates a user attribute that system admins can read, that no person can edit, and that only the plugin can write:

```go
group, err := p.API.GetPropertyGroup(model.AccessControlPropertyGroupName)
if err != nil {
	return err
}

all := []string{
	model.PropertyActionFieldWrite,
	model.PropertyActionOptionRead,
	model.PropertyActionOptionWrite,
	model.PropertyActionValueRead,
	model.PropertyActionValueWrite,
}

field, err := p.API.CreatePropertyField(&model.PropertyField{
	GroupID:    group.ID,
	Name:       "cost_center",
	Type:       model.PropertyFieldTypeText,
	ObjectType: model.PropertyFieldObjectTypeUser,
	TargetType: string(model.PropertyFieldTargetLevelSystem),
	Permissions: &model.Permissions{
		Restrictions: &model.Restrictions{
			Field:  model.WriteOnly{Write: model.PermissionLevelNone},
			Option: model.ReadWrite{Read: model.PermissionLevelSysadmin, Write: model.PermissionLevelNone},
			Value:  model.ReadWrite{Read: model.PermissionLevelSysadmin, Write: model.PermissionLevelNone},
		},
		Grants: []model.Grant{{
			Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: manifest.Id},
			Allow:    all,
		}},
	},
})
```

Things to know when you set permissions from a plugin:

- **Grant your plugin access.** When you set `Permissions`, Mattermost doesn't add a grant for your plugin. If you leave your plugin out, it can't read or change its own field afterwards.
- **Set `Permissions` explicitly.** A field created without it gets [default permissions](#fields-created-without-permissions), which include a grant that lets every installed plugin change the field.
- **Set all five levels in `restrictions`.** A level you leave out is stored as `none`. The REST API refuses a partial `restrictions` when you change a field. When you create one, it refuses it only if it leaves out `field.write`.
- **Plugin reads return the whole object.** Unlike the REST API, the plugin API doesn't hide parts of `permissions` from the caller. Options are still filtered by `option.read` and masking.
- **Change `Permissions`, not the earlier settings.** Plugin reads still return `protected`, `permission_field`, `permission_values`, `permission_options`, and `owners` and `access_mode` in `Attrs`, worked out from `Permissions`, so older plugin code keeps working. Changing one of them rewrites part of `Permissions`. An update that changes both them and `Permissions` is refused.

## Set permissions through the REST API

The [properties endpoints](/api/reference/properties) return and accept `permissions`. The deprecated custom profile attributes endpoints don't return it, refuse it when you create a field, and ignore it when you change one.

### Create a field

Only system admins can include `permissions` when they create a field. `field.write` can't be `none`, and the permissions must let you change the field you create. A level you leave out of `restrictions` is stored as `none`.

### Change a field's permissions

To change a field's permissions, you need `field.write` on the field. Send `permissions` in the field's patch. Mattermost handles `restrictions`, `grants` and `masking` separately:

| You send | Result |
|---|---|
| The key left out | The setting stays as it is. |
| `"grants": null` or `"masking": null` | The setting is removed. |
| Any other value | The setting is replaced as a whole, not merged. |

A few rules keep the field within reach:

- `restrictions` must set all five levels. A partial `restrictions` is refused.
- `restrictions` can't be removed, and `field.write` can't be set to `none`.
- You must still have `field.write` after the change.

If you send back the `permissions` object exactly as you read it, that isn't a change, and needs no extra permission. On a field linked to a masked template, that holds only if the patch leaves out `linked_field_id`. With it, the `masking: {}` you read counts as the field's own masking, which a linked field can't have, and the patch is refused. And if the object you read has `filtered: true`, it's missing parts, so leave `permissions` out of your patch.

To change only a field's options, send only `attrs.options` in the patch. That needs `option.write`, not `field.write`. Sending other keys, such as `name`, makes it a field change, even if their values are the same.

### Read a field's permissions

How much of the `permissions` object a caller sees depends on who they are:

- Callers with `field.write` on the field, and system admins, see all of it.
- Everyone else sees only the grants that name them, by user ID or by one of their system roles. On a masked field, they see masking as `{}`. That tells them the field is masked, but not how.

When the response leaves anything out, it sets `filtered` to `true`. Only Mattermost sets `filtered`. A request that sets it to `true` is refused.

A field linked to a masked template always shows masking as `{}`, because the template's masking applies. That doesn't count as leaving anything out.

## Fields created without permissions

A field created without a `permissions` object gets one worked out from the earlier settings. For a new user attribute that isn't linked to a template, that's:

```json
{
  "restrictions": {
    "field":  { "write": "sysadmin" },
    "option": { "read": "everyone", "write": "sysadmin" },
    "value":  { "read": "everyone", "write": "member" }
  },
  "grants": [
    {
      "type": "plugin",
      "id": "*",
      "allow": ["field.write", "option.read", "option.write", "value.read", "value.write"]
    }
  ]
}
```

When the attribute isn't [editable by users](/administration-guide/manage/admin/user-attributes#admin-managed-vs-user-editable-attributes), `value.write` is `sysadmin` instead. The grant to `*` gives every plugin the access plugins had before v12.2. Change or remove it if other plugins shouldn't touch the field.

A user attribute linked to a template can get less. Its `option.read` can't be higher than the template's, and its grants leave out `option.read`, because its options belong to the template.

## Earlier versions

In Mattermost v12.1 and earlier, fields have no `permissions` object. The settings below control access instead. When a server upgrades to v12.2, Mattermost converts each field's settings into its `permissions`, as the last column shows.

| Setting | What it does in v12.1 and earlier | Converted to |
|---|---|---|
| `permission_field` | Level needed to change or delete the field, through the REST API only. | `field.write` at the same level. |
| `permission_options` | Level needed to change the field's options, through the REST API only. | `option.write` at the same level. |
| `permission_values` | Level needed to set values, through the REST API only. | `value.write` at the same level. |
| `attrs.protected` with `attrs.source_plugin_id` | Only the plugin that created the field can change the field, its options or its values. No one else can, system admins included. | `field.write`, `option.write` and `value.write` set to `none`, and a grant for every action to the plugin. |
| `attrs.access_mode: shared_only` (protected fields only) | Each caller sees only the values they hold. A `rank` value above the caller's rank is shown as the caller's own rank. | `masking`, with the plugin and any attribute sync in `except`. |
| `attrs.access_mode: source_only` (protected fields only) | Only the plugin that created the field sees its options and values. | `value.read` and `option.read` set to `none`. |
| `attrs.owners` (from v11.10) | Only the listed plugins and services can write values. An owner with scopes can only write with one of them. No person can write values, system admins included. | `value.write` set to `none`, and a grant for each listed plugin or service. Its scopes apply to value writes. |
| AD/LDAP, SAML or OpenID Connect sync | Only the sync can write the attribute's values. | `value.write` set to `none`, and a `service` grant for the sync. |
| `attrs.managed: admin` | Only system admins can set the attribute's values. | `value.write` set to `sysadmin`. |

The levels for `permission_field`, `permission_options` and `permission_values` are `none`, `sysadmin`, `admin` and `member`. v12.1 added `creator`, and v12.2 added `everyone`. In v12.1 and earlier, the plugin API doesn't check these levels.

Every converted field also gets a grant to `"type": "plugin", "id": "*"`. It allows whatever any plugin could already do with the field, so plugins keep working after the upgrade.

One thing works differently after the conversion. On a masked `rank` field, a value ranked above everything the caller holds is now hidden. Earlier versions showed it as the caller's own highest rank.
