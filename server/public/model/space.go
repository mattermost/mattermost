// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

const (
	// ChannelTypeFieldName names the system-level channel attribute that tells what a channel is
	// used for. A space is an ordinary open or private channel whose value of this attribute is
	// ChannelTypeOptionSpace.
	ChannelTypeFieldName = "type"

	// ChannelTypeFieldDisplayName is the name that clients show for the channel type attribute.
	ChannelTypeFieldDisplayName = "Type"

	// ChannelTypeOptionSpace is the option of the channel type attribute that marks a space.
	ChannelTypeOptionSpace = "space"

	// ChannelTypeOptionBoard is the option of the channel type attribute that marks the channel of
	// a board. The Boards plugin writes it.
	ChannelTypeOptionBoard = "board"

	// BoardsPluginID is the ID of the Boards plugin, which shares the channel type attribute with
	// Spaces and is granted write access to it.
	BoardsPluginID = "com.mattermost.boardsv2"

	// PropertyOwnerWildcardID is the identity of a grant that applies to every installed plugin.
	PropertyOwnerWildcardID = "*"
)

// SpaceSummary is what a client needs to render a space in a team's sidebar.
type SpaceSummary struct {
	Id          string      `json:"id"`
	TeamId      string      `json:"team_id"`
	Name        string      `json:"name"`
	DisplayName string      `json:"display_name"`
	Type        ChannelType `json:"type"`
	Purpose     string      `json:"purpose"`
	// IsMember is false for a space the user only knows through a channel of theirs that belongs to
	// it, such as a private space the user is not in. The client then shows the space as a label
	// that cannot be opened.
	IsMember bool `json:"is_member"`
}

// SpaceChildResult is the outcome of adding a channel to a space or removing it, for one channel
// of a request that covers several.
type SpaceChildResult struct {
	ChannelId string `json:"channel_id"`
	// Error is the ID of the error that kept the channel from being changed, or empty when it was
	// changed.
	Error string `json:"error,omitempty"`
}

// ChannelTypeFieldRestrictions locks the channel type attribute against users: nobody, system
// administrators included, can change the field, its options or its values through the API.
// Everyone can read. This is the exact shape the Boards plugin requires of the field.
func ChannelTypeFieldRestrictions() *Restrictions {
	return &Restrictions{
		Field:  WriteOnly{Write: PermissionLevelNone},
		Value:  ReadWrite{Read: PermissionLevelEveryone, Write: PermissionLevelNone},
		Option: ReadWrite{Read: PermissionLevelEveryone, Write: PermissionLevelNone},
	}
}

// ChannelTypeFieldGrants are the grants the Boards plugin expects on the channel type attribute:
// Boards can change the field and write its values, and every plugin can read and add options so
// that other plugins can add types of their own.
func ChannelTypeFieldGrants() []Grant {
	return []Grant{
		{
			Identity: Identity{Type: PropertyOwnerTypePlugin, ID: BoardsPluginID},
			Allow: []string{
				PropertyActionFieldWrite,
				PropertyActionOptionRead,
				PropertyActionOptionWrite,
				PropertyActionValueWrite,
			},
		},
		{
			Identity: Identity{Type: PropertyOwnerTypePlugin, ID: PropertyOwnerWildcardID},
			Allow: []string{
				PropertyActionOptionRead,
				PropertyActionOptionWrite,
			},
		},
	}
}

// NewChannelTypeFieldOption builds an option of the channel type attribute.
func NewChannelTypeFieldOption(name string) map[string]any {
	return map[string]any{"id": NewId(), "name": name, "color": "default"}
}

// NewChannelTypeField builds the locked channel type attribute in the given property group, with
// the board and space options.
func NewChannelTypeField(groupID string) *PropertyField {
	return &PropertyField{
		GroupID:    groupID,
		Name:       ChannelTypeFieldName,
		Type:       PropertyFieldTypeSelect,
		ObjectType: PropertyFieldObjectTypeChannel,
		TargetType: string(PropertyFieldTargetLevelSystem),
		Attrs: StringInterface{
			PropertyFieldAttrDisplayName: ChannelTypeFieldDisplayName,
			PropertyFieldAttributeOptions: []any{
				NewChannelTypeFieldOption(ChannelTypeOptionBoard),
				NewChannelTypeFieldOption(ChannelTypeOptionSpace),
			},
			// Servers that predate typed permissions read this attribute for access_control fields.
			PropertyAttrsProtected: true,
		},
		Permissions: &Permissions{
			Restrictions: ChannelTypeFieldRestrictions(),
			Grants:       ChannelTypeFieldGrants(),
		},
	}
}
