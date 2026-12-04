// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChannelCopy(t *testing.T) {
	o := Channel{Id: NewId(), Name: NewId()}
	ro := o.DeepCopy()

	require.Equal(t, o.Id, ro.Id, "Ids do not match")
}

func TestChannelPatch(t *testing.T) {
	p := &ChannelPatch{Name: new(string), DisplayName: new(string), Header: new(string), Purpose: new(string), GroupConstrained: new(bool)}
	*p.Name = NewId()
	*p.DisplayName = NewId()
	*p.Header = NewId()
	*p.Purpose = NewId()
	*p.GroupConstrained = true

	o := Channel{Id: NewId(), Name: NewId()}
	o.Patch(p)

	require.Equal(t, *p.Name, o.Name)
	require.Equal(t, *p.DisplayName, o.DisplayName)
	require.Equal(t, *p.Header, o.Header)
	require.Equal(t, *p.Purpose, o.Purpose)
	require.Equal(t, *p.GroupConstrained, *o.GroupConstrained)
}

func TestChannelPatchAttributeBannerOptOut(t *testing.T) {
	channel := Channel{BannerInfo: &ChannelBannerInfo{Text: new(string)}}
	channel.Patch(&ChannelPatch{BannerInfo: &ChannelBannerInfo{AttributeBannerDisabled: new(bool)}})
	require.False(t, *channel.BannerInfo.AttributeBannerDisabled)
	require.NotNil(t, channel.BannerInfo.Text)

	disabled := true
	channel.Patch(&ChannelPatch{BannerInfo: &ChannelBannerInfo{AttributeBannerDisabled: &disabled}})
	require.True(t, *channel.BannerInfo.AttributeBannerDisabled)

	serialized, err := json.Marshal(channel.BannerInfo)
	require.NoError(t, err)
	require.Contains(t, string(serialized), `"attribute_banner_disabled":true`)

	var restored ChannelBannerInfo
	require.NoError(t, json.Unmarshal(serialized, &restored))
	require.True(t, *restored.AttributeBannerDisabled)
}

func TestChannelPatchDiscoverable(t *testing.T) {
	t.Run("applies discoverable when set", func(t *testing.T) {
		on := true
		p := &ChannelPatch{Discoverable: &on}
		o := Channel{Id: NewId(), Name: NewId(), Type: ChannelTypePrivate}
		o.Patch(p)
		require.True(t, o.Discoverable)
	})

	t.Run("clears discoverable when set to false", func(t *testing.T) {
		off := false
		p := &ChannelPatch{Discoverable: &off}
		o := Channel{Id: NewId(), Name: NewId(), Type: ChannelTypePrivate, Discoverable: true}
		o.Patch(p)
		require.False(t, o.Discoverable)
	})

	t.Run("nil discoverable leaves channel untouched", func(t *testing.T) {
		o := Channel{Id: NewId(), Name: NewId(), Type: ChannelTypePrivate, Discoverable: true}
		o.Patch(&ChannelPatch{})
		require.True(t, o.Discoverable)
	})
}

func TestChannelIsValidDiscoverable(t *testing.T) {
	base := Channel{
		Id:          NewId(),
		CreateAt:    GetMillis(),
		UpdateAt:    GetMillis(),
		DisplayName: "x",
		Name:        "valid-name",
		Header:      "h",
		Purpose:     "p",
	}

	t.Run("discoverable=false is valid on any type", func(t *testing.T) {
		c := base
		c.Type = ChannelTypeOpen
		require.Nil(t, c.IsValid())
	})

	t.Run("discoverable=true requires private channel", func(t *testing.T) {
		c := base
		c.Type = ChannelTypeOpen
		c.Discoverable = true
		require.NotNil(t, c.IsValid(), "discoverable=true on public channel must be rejected")

		c.Type = ChannelTypeDirect
		require.NotNil(t, c.IsValid())

		c.Type = ChannelTypeGroup
		require.NotNil(t, c.IsValid())

		c.Type = ChannelTypePrivate
		require.Nil(t, c.IsValid())
	})
}

func TestChannelSupportsGroupSync(t *testing.T) {
	require.True(t, (&Channel{Type: ChannelTypeOpen}).SupportsGroupSync())
	require.True(t, (&Channel{Type: ChannelTypePrivate}).SupportsGroupSync())
	require.False(t, (&Channel{Type: ChannelTypeDirect}).SupportsGroupSync())
	require.False(t, (&Channel{Type: ChannelTypeGroup}).SupportsGroupSync())
	require.False(t, (&Channel{Type: ChannelTypeOpenBoard}).SupportsGroupSync())
	require.False(t, (&Channel{Type: ChannelTypePrivateBoard}).SupportsGroupSync())
}

func TestChannelIsValidGroupConstrained(t *testing.T) {
	base := Channel{
		Id:          NewId(),
		CreateAt:    GetMillis(),
		UpdateAt:    GetMillis(),
		DisplayName: "x",
		Name:        "valid-name",
		Header:      "h",
		Purpose:     "p",
	}

	t.Run("group_constrained is allowed on public and private channels", func(t *testing.T) {
		c := base
		c.GroupConstrained = NewPointer(true)

		c.Type = ChannelTypeOpen
		require.Nil(t, c.IsValid())

		c.Type = ChannelTypePrivate
		require.Nil(t, c.IsValid())
	})

	t.Run("group_constrained is rejected on direct, group, and board channels", func(t *testing.T) {
		c := base
		c.GroupConstrained = NewPointer(true)

		c.Type = ChannelTypeDirect
		require.NotNil(t, c.IsValid())

		c.Type = ChannelTypeGroup
		require.NotNil(t, c.IsValid())

		c.Type = ChannelTypeOpenBoard
		require.NotNil(t, c.IsValid())

		c.Type = ChannelTypePrivateBoard
		require.NotNil(t, c.IsValid())
	})
}

func TestChannelIsValid(t *testing.T) {
	o := Channel{}

	require.NotNil(t, o.IsValid())

	o.Id = NewId()
	require.NotNil(t, o.IsValid())

	o.CreateAt = GetMillis()
	require.NotNil(t, o.IsValid())

	o.UpdateAt = GetMillis()
	require.NotNil(t, o.IsValid())

	o.DisplayName = strings.Repeat("01234567890", 20)
	require.NotNil(t, o.IsValid())

	o.DisplayName = "1234"
	o.Name = "ZZZZZZZ"
	require.NotNil(t, o.IsValid())

	o.Name = "zzzzz"
	require.NotNil(t, o.IsValid())

	o.Type = "U"
	require.NotNil(t, o.IsValid())

	o.Type = ChannelTypePrivate
	require.Nil(t, o.IsValid())

	o.Header = strings.Repeat("01234567890", 100)
	require.NotNil(t, o.IsValid())

	o.Header = "1234"
	require.Nil(t, o.IsValid())

	o.Purpose = strings.Repeat("01234567890", 30)
	require.NotNil(t, o.IsValid())

	o.Purpose = "1234"
	require.Nil(t, o.IsValid())

	o.Purpose = strings.Repeat("0123456789", 25)
	require.Nil(t, o.IsValid())

	o.Name = "beu8cc6b3jnxfe9r4na9baooma__36atajbs87dqmpym6o8eiy9saa"
	require.NotNil(t, o.IsValid())

	o.Name = "71b03afcbb2d503d49f87f057549c43db4e19f92"
	require.NotNil(t, o.IsValid())
}

func TestChannelTypeSpace(t *testing.T) {
	t.Run("IsValid accepts a space backing channel", func(t *testing.T) {
		o := Channel{
			Id:          NewId(),
			CreateAt:    GetMillis(),
			UpdateAt:    GetMillis(),
			TeamId:      NewId(),
			DisplayName: "Space",
			Name:        "space-" + NewId(),
			Type:        ChannelTypeSpace,
		}
		require.Nil(t, o.IsValid())
	})
}

func TestChannelIsValidBoard(t *testing.T) {
	t.Run("rejects non-board type", func(t *testing.T) {
		c := &Channel{Type: ChannelTypeOpen, TeamId: NewId(), DisplayName: "Board"}
		err := c.IsValidBoard()
		require.NotNil(t, err)
		require.Equal(t, "model.channel.is_valid_board.type.app_error", err.Id)
	})

	t.Run("rejects missing team_id", func(t *testing.T) {
		c := &Channel{Type: ChannelTypeOpenBoard, DisplayName: "Board"}
		err := c.IsValidBoard()
		require.NotNil(t, err)
		require.Equal(t, "model.channel.is_valid_board.team_id.app_error", err.Id)
	})

	t.Run("rejects empty display name", func(t *testing.T) {
		c := &Channel{Type: ChannelTypeOpenBoard, TeamId: NewId()}
		err := c.IsValidBoard()
		require.NotNil(t, err)
		require.Equal(t, "model.channel.is_valid_board.display_name.app_error", err.Id)
	})

	t.Run("accepts valid open board", func(t *testing.T) {
		c := &Channel{Type: ChannelTypeOpenBoard, TeamId: NewId(), DisplayName: "Board"}
		require.Nil(t, c.IsValidBoard())
	})

	t.Run("accepts valid private board", func(t *testing.T) {
		c := &Channel{Type: ChannelTypePrivateBoard, TeamId: NewId(), DisplayName: "Board"}
		require.Nil(t, c.IsValidBoard())
	})
}

func TestChannelBannerBackgroundColorValidation(t *testing.T) {
	o := Channel{
		Id:       NewId(),
		CreateAt: GetMillis(),
		UpdateAt: GetMillis(),
		Name:     "valid-name",
		Type:     ChannelTypeOpen,
		Header:   "valid-header",
		Purpose:  "valid-purpose",
		BannerInfo: &ChannelBannerInfo{
			Enabled: new(true),
			Text:    new("Banner Text"),
		},
	}

	// Test with nil background color
	o.BannerInfo.BackgroundColor = nil
	require.NotNil(t, o.IsValid())
	require.Equal(t, "model.channel.is_valid.banner_info.background_color.empty.app_error", o.IsValid().Id)

	// Test with empty background color
	o.BannerInfo.BackgroundColor = new("")
	require.NotNil(t, o.IsValid())
	require.Equal(t, "model.channel.is_valid.banner_info.background_color.empty.app_error", o.IsValid().Id)

	// Test with invalid background color (no # prefix)
	o.BannerInfo.BackgroundColor = new("FF0000")
	require.NotNil(t, o.IsValid())
	require.Equal(t, "model.channel.is_valid.banner_info.background_color.invalid.app_error", o.IsValid().Id)

	// Test with invalid background color (invalid characters)
	o.BannerInfo.BackgroundColor = new("#GGGGGG")
	require.NotNil(t, o.IsValid())
	require.Equal(t, "model.channel.is_valid.banner_info.background_color.invalid.app_error", o.IsValid().Id)

	// Test with invalid background color (wrong length)
	o.BannerInfo.BackgroundColor = new("#FF00")
	require.NotNil(t, o.IsValid())
	require.Equal(t, "model.channel.is_valid.banner_info.background_color.invalid.app_error", o.IsValid().Id)

	// Test with invalid background color (wrong length)
	o.BannerInfo.BackgroundColor = new("#FF00000")
	require.NotNil(t, o.IsValid())
	require.Equal(t, "model.channel.is_valid.banner_info.background_color.invalid.app_error", o.IsValid().Id)

	// Test with valid 6-digit hex color
	o.BannerInfo.BackgroundColor = new("#FF0000")
	require.Nil(t, o.IsValid())

	// Test with valid 6-digit hex color (lowercase)
	o.BannerInfo.BackgroundColor = new("#ff0000")
	require.Nil(t, o.IsValid())

	// Test with valid 3-digit hex color
	o.BannerInfo.BackgroundColor = new("#F00")
	require.Nil(t, o.IsValid())

	// Test with valid 3-digit hex color (lowercase)
	o.BannerInfo.BackgroundColor = new("#f00")
	require.Nil(t, o.IsValid())
}

func TestChannelPreSave(t *testing.T) {
	o := Channel{Name: "test"}
	o.PreSave()
}

func TestChannelPreUpdate(t *testing.T) {
	o := Channel{Name: "test"}
	o.PreUpdate()
}

func TestGetGroupDisplayNameFromUsers(t *testing.T) {
	users := make([]*User, 4)
	users[0] = &User{Username: NewId()}
	users[1] = &User{Username: NewId()}
	users[2] = &User{Username: NewId()}
	users[3] = &User{Username: NewId()}

	name := GetGroupDisplayNameFromUsers(users, true)
	require.LessOrEqual(t, len(name), ChannelNameMaxLength)
}

func TestGetGroupNameFromUserIds(t *testing.T) {
	name := GetGroupNameFromUserIds([]string{NewId(), NewId(), NewId(), NewId(), NewId()})

	require.LessOrEqual(t, len(name), ChannelNameMaxLength)
}

func TestSanitize(t *testing.T) {
	schemaId := NewId()
	o := Channel{
		Id:                NewId(),
		CreateAt:          1,
		UpdateAt:          1,
		DeleteAt:          1,
		Name:              NewId(),
		DisplayName:       NewId(),
		Header:            NewId(),
		Purpose:           NewId(),
		LastPostAt:        1,
		TotalMsgCount:     1,
		ExtraUpdateAt:     1,
		CreatorId:         NewId(),
		SchemeId:          &schemaId,
		Props:             make(map[string]any),
		GroupConstrained:  new(true),
		Shared:            new(true),
		TotalMsgCountRoot: 1,
		PolicyID:          &schemaId,
		LastRootPostAt:    1,
	}
	s := o.Sanitize()

	require.NotEqual(t, "", s.Id)
	require.Equal(t, int64(0), s.CreateAt)
	require.Equal(t, int64(0), s.UpdateAt)
	require.Equal(t, int64(0), s.DeleteAt)
	require.Equal(t, "", s.Name)
	require.NotEqual(t, "", s.DisplayName)
	require.Equal(t, "", s.Header)
	require.Equal(t, "", s.Purpose)
	require.Equal(t, int64(0), s.LastPostAt)
	require.Equal(t, int64(0), s.TotalMsgCount)
	require.Equal(t, int64(0), s.ExtraUpdateAt)
	require.Equal(t, "", s.CreatorId)
	require.Nil(t, s.SchemeId)
	require.Nil(t, s.Props)
	require.Nil(t, s.GroupConstrained)
	require.Nil(t, s.Shared)
	require.Equal(t, int64(0), s.TotalMsgCountRoot)
	require.Nil(t, s.PolicyID)
	require.Equal(t, int64(0), s.LastRootPostAt)
}

func TestShouldChannelExcludeMembershipSystemPosts(t *testing.T) {
	t.Run("nil channel returns false", func(t *testing.T) {
		require.False(t, ShouldChannelExcludeMembershipSystemPosts(nil))
	})

	t.Run("DM channel returns false even when flag is set", func(t *testing.T) {
		ch := &Channel{Type: ChannelTypeDirect, DisableJoinLeaveMessages: true}
		require.False(t, ShouldChannelExcludeMembershipSystemPosts(ch))
	})

	t.Run("GM channel returns false even when flag is set", func(t *testing.T) {
		ch := &Channel{Type: ChannelTypeGroup, DisableJoinLeaveMessages: true}
		require.False(t, ShouldChannelExcludeMembershipSystemPosts(ch))
	})

	t.Run("open channel returns false when flag is off", func(t *testing.T) {
		ch := &Channel{Type: ChannelTypeOpen, DisableJoinLeaveMessages: false}
		require.False(t, ShouldChannelExcludeMembershipSystemPosts(ch))
	})

	t.Run("open channel returns true when flag is on", func(t *testing.T) {
		ch := &Channel{Type: ChannelTypeOpen, DisableJoinLeaveMessages: true}
		require.True(t, ShouldChannelExcludeMembershipSystemPosts(ch))
	})

	t.Run("private channel returns true when flag is on", func(t *testing.T) {
		ch := &Channel{Type: ChannelTypePrivate, DisableJoinLeaveMessages: true}
		require.True(t, ShouldChannelExcludeMembershipSystemPosts(ch))
	})
}

func TestChannelPatchDisableJoinLeaveMessages(t *testing.T) {
	t.Run("nil patch field leaves value unchanged", func(t *testing.T) {
		ch := &Channel{DisableJoinLeaveMessages: true}
		ch.Patch(&ChannelPatch{})
		require.True(t, ch.DisableJoinLeaveMessages)
	})

	t.Run("patch applies true", func(t *testing.T) {
		ch := &Channel{DisableJoinLeaveMessages: false}
		val := true
		ch.Patch(&ChannelPatch{DisableJoinLeaveMessages: &val})
		require.True(t, ch.DisableJoinLeaveMessages)
	})

	t.Run("patch applies false", func(t *testing.T) {
		ch := &Channel{DisableJoinLeaveMessages: true}
		val := false
		ch.Patch(&ChannelPatch{DisableJoinLeaveMessages: &val})
		require.False(t, ch.DisableJoinLeaveMessages)
	})
}

func TestChannelAuditableIncludesDisableJoinLeaveMessages(t *testing.T) {
	ch := &Channel{DisableJoinLeaveMessages: true}
	m := ch.Auditable()
	val, ok := m["disable_join_leave_messages"]
	require.True(t, ok)
	require.Equal(t, true, val)
}

func TestChannelPatchAuditableIncludesDisableJoinLeaveMessages(t *testing.T) {
	val := true
	cp := &ChannelPatch{DisableJoinLeaveMessages: &val}
	m := cp.Auditable()
	_, ok := m["disable_join_leave_messages"]
	require.True(t, ok)
}

func TestChannelPatchDefaultReadOnly(t *testing.T) {
	yes, no := true, false

	t.Run("nil patch fields leave values unchanged", func(t *testing.T) {
		ch := &Channel{DefaultUserReadOnly: true, DefaultGuestReadOnly: true}
		ch.Patch(&ChannelPatch{})
		require.True(t, ch.DefaultUserReadOnly)
		require.True(t, ch.DefaultGuestReadOnly)
	})

	t.Run("fields are patched independently", func(t *testing.T) {
		ch := &Channel{}
		ch.Patch(&ChannelPatch{DefaultUserReadOnly: &yes})
		require.True(t, ch.DefaultUserReadOnly)
		require.False(t, ch.DefaultGuestReadOnly)

		ch.Patch(&ChannelPatch{DefaultGuestReadOnly: &yes})
		require.True(t, ch.DefaultUserReadOnly)
		require.True(t, ch.DefaultGuestReadOnly)

		ch.Patch(&ChannelPatch{DefaultUserReadOnly: &no, DefaultGuestReadOnly: &no})
		require.False(t, ch.DefaultUserReadOnly)
		require.False(t, ch.DefaultGuestReadOnly)
	})

	t.Run("auditable includes the fields", func(t *testing.T) {
		m := (&Channel{DefaultUserReadOnly: true}).Auditable()
		require.Equal(t, true, m["default_user_read_only"])
		require.Equal(t, false, m["default_guest_read_only"])

		m = (&ChannelPatch{DefaultGuestReadOnly: &yes}).Auditable()
		require.Contains(t, m, "default_user_read_only")
		require.Contains(t, m, "default_guest_read_only")
	})

	t.Run("JSON field names", func(t *testing.T) {
		var ch Channel
		require.NoError(t, json.Unmarshal([]byte(`{"default_user_read_only":true,"default_guest_read_only":true}`), &ch))
		require.True(t, ch.DefaultUserReadOnly)
		require.True(t, ch.DefaultGuestReadOnly)

		var patch ChannelPatch
		require.NoError(t, json.Unmarshal([]byte(`{"default_user_read_only":false}`), &patch))
		require.NotNil(t, patch.DefaultUserReadOnly)
		require.False(t, *patch.DefaultUserReadOnly)
		require.Nil(t, patch.DefaultGuestReadOnly)
	})
}

func TestChannelIsValidDefaultReadOnly(t *testing.T) {
	newChannel := func(channelType ChannelType) *Channel {
		ch := &Channel{
			Id:          NewId(),
			CreateAt:    GetMillis(),
			UpdateAt:    GetMillis(),
			DisplayName: "Display",
			Name:        "channel-name",
			Type:        channelType,
		}
		if channelType == ChannelTypeGroup {
			ch.Name = strings.Repeat("a", 40)
		}
		if channelType == ChannelTypeDirect {
			ch.Name = NewId() + "__" + NewId()
		}
		return ch
	}

	for _, channelType := range []ChannelType{ChannelTypeOpen, ChannelTypePrivate} {
		t.Run(string(channelType)+" allows both defaults", func(t *testing.T) {
			ch := newChannel(channelType)
			ch.DefaultUserReadOnly = true
			ch.DefaultGuestReadOnly = true
			require.Nil(t, ch.IsValid())
		})
	}

	for _, channelType := range []ChannelType{ChannelTypeDirect, ChannelTypeGroup} {
		t.Run(string(channelType)+" allows no defaults set", func(t *testing.T) {
			require.Nil(t, newChannel(channelType).IsValid())
		})

		t.Run(string(channelType)+" rejects the user default", func(t *testing.T) {
			ch := newChannel(channelType)
			ch.DefaultUserReadOnly = true
			appErr := ch.IsValid()
			require.NotNil(t, appErr)
			require.Equal(t, "model.channel.is_valid.default_read_only.app_error", appErr.Id)
		})

		t.Run(string(channelType)+" rejects the guest default", func(t *testing.T) {
			ch := newChannel(channelType)
			ch.DefaultGuestReadOnly = true
			appErr := ch.IsValid()
			require.NotNil(t, appErr)
			require.Equal(t, "model.channel.is_valid.default_read_only.app_error", appErr.Id)
		})
	}
}

func TestGroupMessageConversionRequestBody(t *testing.T) {
	t.Run("today's body decodes without property values", func(t *testing.T) {
		var body GroupMessageConversionRequestBody
		require.NoError(t, json.Unmarshal([]byte(`{"channel_id":"c1","team_id":"t1","name":"n","display_name":"N"}`), &body))
		require.Equal(t, "c1", body.ChannelID)
		require.Equal(t, "t1", body.TeamID)
		require.Equal(t, "n", body.Name)
		require.Equal(t, "N", body.DisplayName)
		require.Nil(t, body.PropertyValues)
	})

	t.Run("round-trips property values", func(t *testing.T) {
		in := GroupMessageConversionRequestBody{
			ChannelID:      "c1",
			TeamID:         "t1",
			Name:           "n",
			DisplayName:    "N",
			PropertyValues: []PropertyValuePatchItem{{FieldID: "f1", Value: json.RawMessage(`"opt"`)}},
		}
		data, err := json.Marshal(in)
		require.NoError(t, err)
		require.Contains(t, string(data), `"property_values":[{"field_id":"f1","value":"opt"}]`)

		var out GroupMessageConversionRequestBody
		require.NoError(t, json.Unmarshal(data, &out))
		require.Equal(t, in.PropertyValues[0].FieldID, out.PropertyValues[0].FieldID)
		require.JSONEq(t, `"opt"`, string(out.PropertyValues[0].Value))
	})

	t.Run("omits empty property values", func(t *testing.T) {
		data, err := json.Marshal(GroupMessageConversionRequestBody{ChannelID: "c1"})
		require.NoError(t, err)
		require.NotContains(t, string(data), "property_values")
	})
}

func TestChannelPrivacyUpdateRequest(t *testing.T) {
	t.Run("today's body decodes without property values", func(t *testing.T) {
		var body ChannelPrivacyUpdateRequest
		require.NoError(t, json.Unmarshal([]byte(`{"privacy":"P"}`), &body))
		require.Equal(t, "P", body.Privacy)
		require.Nil(t, body.PropertyValues)
	})

	t.Run("round-trips property values", func(t *testing.T) {
		in := ChannelPrivacyUpdateRequest{
			Privacy:        "P",
			PropertyValues: []PropertyValuePatchItem{{FieldID: "f1", Value: json.RawMessage(`["a","b"]`)}},
		}
		data, err := json.Marshal(in)
		require.NoError(t, err)

		var out ChannelPrivacyUpdateRequest
		require.NoError(t, json.Unmarshal(data, &out))
		require.Equal(t, "P", out.Privacy)
		require.Equal(t, "f1", out.PropertyValues[0].FieldID)
		require.JSONEq(t, `["a","b"]`, string(out.PropertyValues[0].Value))
	})

	t.Run("omits empty property values", func(t *testing.T) {
		data, err := json.Marshal(ChannelPrivacyUpdateRequest{Privacy: "O"})
		require.NoError(t, err)
		require.JSONEq(t, `{"privacy":"O"}`, string(data))
	})
}

func TestChannelRestoreRequest(t *testing.T) {
	t.Run("empty object decodes", func(t *testing.T) {
		var body ChannelRestoreRequest
		require.NoError(t, json.Unmarshal([]byte(`{}`), &body))
		require.Nil(t, body.PropertyValues)
	})

	t.Run("round-trips property values", func(t *testing.T) {
		in := ChannelRestoreRequest{PropertyValues: []PropertyValuePatchItem{{FieldID: "f1", Value: json.RawMessage(`"x"`)}}}
		data, err := json.Marshal(in)
		require.NoError(t, err)

		var out ChannelRestoreRequest
		require.NoError(t, json.Unmarshal(data, &out))
		require.Equal(t, "f1", out.PropertyValues[0].FieldID)
		require.JSONEq(t, `"x"`, string(out.PropertyValues[0].Value))
	})

	t.Run("omits empty property values", func(t *testing.T) {
		data, err := json.Marshal(ChannelRestoreRequest{})
		require.NoError(t, err)
		require.JSONEq(t, `{}`, string(data))
	})
}
