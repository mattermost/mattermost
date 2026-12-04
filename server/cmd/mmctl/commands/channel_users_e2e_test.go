// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"fmt"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/api4"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/spf13/cobra"

	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/client"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
)

func (s *MmctlE2ETestSuite) TestChannelUsersAddCmdF() {
	s.SetupTestHelper().InitBasic(s.T())

	user, appErr := s.th.App.CreateUser(s.th.Context, &model.User{Email: s.th.GenerateTestEmail(), Username: model.NewUsername(), Password: model.NewId()})
	s.Require().Nil(appErr)

	_, _, appErr = s.th.App.AddUserToTeam(s.th.Context, s.th.BasicTeam.Id, user.Id, "")
	s.Require().Nil(appErr)

	channelName := api4.GenerateTestChannelName()
	channel, appErr := s.th.App.CreateChannel(s.th.Context, &model.Channel{
		TeamId:      s.th.BasicTeam.Id,
		Name:        channelName,
		DisplayName: "dn_" + channelName,
		Type:        model.ChannelTypeOpen,
	}, false)
	s.Require().Nil(appErr)

	s.RunForSystemAdminAndLocal("Add user to nonexistent channel", func(c client.Client) {
		printer.Clean()

		nonexistentChannelName := "nonexistent"
		err := channelUsersAddCmdF(c, &cobra.Command{}, []string{nonexistentChannelName, user.Id})
		s.Require().NotNil(err)
		s.Require().Equal(fmt.Sprintf("unable to find channel %q", nonexistentChannelName), err.Error())
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Add user to nonexistent channel/Client", func() {
		printer.Clean()

		_, appErr := s.th.App.AddChannelMember(s.th.Context, s.th.BasicUser.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)
		defer func() {
			appErr := s.th.App.RemoveUserFromChannel(s.th.Context, s.th.BasicUser.Id, s.th.SystemAdminUser.Id, channel)
			s.Require().Nil(appErr)
		}()

		nonexistentChannelName := "nonexistent"
		err := channelUsersAddCmdF(s.th.Client, &cobra.Command{}, []string{nonexistentChannelName, user.Id})
		s.Require().NotNil(err)
		s.Require().Equal(fmt.Sprintf("unable to find channel %q", nonexistentChannelName), err.Error())
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.RunForSystemAdminAndLocal("Add nonexistent user to channel", func(c client.Client) {
		printer.Clean()

		nonexistentUserName := "nonexistent"
		err := channelUsersAddCmdF(c, &cobra.Command{}, []string{channel.Id, nonexistentUserName})
		s.Require().ErrorContains(err, "unable to find user")
		s.Require().ErrorContains(err, nonexistentUserName)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 1)
	})

	s.Run("Add nonexistent user to channel/Client", func() {
		printer.Clean()

		_, appErr := s.th.App.AddChannelMember(s.th.Context, s.th.BasicUser.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)
		defer func() {
			appErr := s.th.App.RemoveUserFromChannel(s.th.Context, s.th.BasicUser.Id, s.th.SystemAdminUser.Id, channel)
			s.Require().Nil(appErr)
		}()

		nonexistentUserName := "nonexistent"
		err := channelUsersAddCmdF(s.th.Client, &cobra.Command{}, []string{channel.Id, nonexistentUserName})
		s.Require().ErrorContains(err, "unable to find user")
		s.Require().ErrorContains(err, nonexistentUserName)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 1)
	})

	s.Run("Add user to channel without permission/Client", func() {
		printer.Clean()

		err := channelUsersAddCmdF(s.th.Client, &cobra.Command{}, []string{channel.Id, user.Id})
		s.Require().ErrorContains(err, "unable to add")
		s.Require().ErrorContains(err, user.Id)
		s.Require().ErrorContains(err, channelName)
		s.Require().ErrorContains(err, "You do not have the appropriate permissions")
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 1)
		s.Require().Equal(fmt.Sprintf("unable to add %q to %q. Error: You do not have the appropriate permissions.", user.Id, channelName), printer.GetErrorLines()[0])
	})

	s.Run("Add user to channel/Client", func() {
		printer.Clean()

		_, appErr := s.th.App.AddChannelMember(s.th.Context, s.th.BasicUser.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)
		defer func() {
			appErr = s.th.App.RemoveUserFromChannel(s.th.Context, s.th.BasicUser.Id, s.th.SystemAdminUser.Id, channel)
			s.Require().Nil(appErr)
		}()

		err := channelUsersAddCmdF(s.th.Client, &cobra.Command{}, []string{channel.Id, user.Id})
		s.Require().Nil(err)
		defer func() {
			appErr = s.th.App.RemoveUserFromChannel(s.th.Context, user.Id, s.th.SystemAdminUser.Id, channel)
			s.Require().Nil(appErr)
		}()
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)

		members, appErr := s.th.App.GetChannelMembersByIds(s.th.Context, channel.Id, []string{user.Id})
		s.Require().Nil(appErr)
		s.Require().Len(members, 1)
		s.Require().Equal(user.Id, (members)[0].UserId)
	})

	s.RunForSystemAdminAndLocal("Add user to channel", func(c client.Client) {
		printer.Clean()

		err := channelUsersAddCmdF(c, &cobra.Command{}, []string{channel.Id, user.Id})
		s.Require().Nil(err)
		defer func() {
			appErr := s.th.App.RemoveUserFromChannel(s.th.Context, user.Id, s.th.SystemAdminUser.Id, channel)
			s.Require().Nil(appErr)
		}()
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)

		members, appErr := s.th.App.GetChannelMembersByIds(s.th.Context, channel.Id, []string{user.Id})
		s.Require().Nil(appErr)
		s.Require().Len(members, 1)
		s.Require().Equal(user.Id, (members)[0].UserId)
	})
}

func (s *MmctlE2ETestSuite) TestChannelUsersListCmd() {
	s.SetupTestHelper().InitBasic(s.T())

	user, appErr := s.th.App.CreateUser(s.th.Context, &model.User{Email: s.th.GenerateTestEmail(), Username: model.NewUsername(), Password: model.NewId()})
	s.Require().Nil(appErr)

	_, _, appErr = s.th.App.AddUserToTeam(s.th.Context, s.th.BasicTeam.Id, user.Id, "")
	s.Require().Nil(appErr)

	channelName := api4.GenerateTestChannelName()
	channel, appErr := s.th.App.CreateChannel(s.th.Context, &model.Channel{
		TeamId:      s.th.BasicTeam.Id,
		Name:        channelName,
		DisplayName: "dn_" + channelName,
		Type:        model.ChannelTypeOpen,
	}, false)
	s.Require().Nil(appErr)

	_, appErr = s.th.App.AddChannelMember(s.th.Context, user.Id, channel, app.ChannelMemberOpts{})
	s.Require().Nil(appErr)

	s.RunForSystemAdminAndLocal("List users of a channel", func(c client.Client) {
		printer.Clean()

		err := channelUsersListCmdF(c, channelUsersListTestCmd(), []string{channel.Id})
		s.Require().Nil(err)
		s.Require().Len(printer.GetErrorLines(), 0)
		s.Require().NotEmpty(printer.GetLines())

		var found bool
		for _, line := range printer.GetLines() {
			out, ok := line.(channelUserOut)
			s.Require().True(ok)
			if out.Id == user.Id {
				found = true
				s.Require().Equal(user.Username, out.Username)
				s.Require().Equal(user.Email, out.Email)
				s.Require().NotEmpty(out.Roles)
			}
		}
		s.Require().True(found, "expected the added user to be listed as a channel member")
	})

	s.RunForSystemAdminAndLocal("List all users of a channel with the --all flag", func(c client.Client) {
		printer.Clean()

		cmd := channelUsersListTestCmd()
		err := cmd.Flags().Set("all", "true")
		s.Require().NoError(err)

		err = channelUsersListCmdF(c, cmd, []string{channel.Id})
		s.Require().Nil(err)
		s.Require().Len(printer.GetErrorLines(), 0)

		var found bool
		for _, line := range printer.GetLines() {
			out, ok := line.(channelUserOut)
			s.Require().True(ok)
			if out.Id == user.Id {
				found = true
				s.Require().Equal(user.Username, out.Username)
				s.Require().Equal(user.Email, out.Email)
				s.Require().NotEmpty(out.Roles)
			}
		}
		s.Require().True(found, "expected the added user to be listed as a channel member")
	})

	s.RunForSystemAdminAndLocal("List users of a nonexistent channel", func(c client.Client) {
		printer.Clean()

		nonexistentChannelName := "nonexistent"
		err := channelUsersListCmdF(c, channelUsersListTestCmd(), []string{nonexistentChannelName})
		s.Require().NotNil(err)
		s.Require().Equal(fmt.Sprintf("unable to find channel %q", nonexistentChannelName), err.Error())
		s.Require().Len(printer.GetLines(), 0)
	})
}

func (s *MmctlE2ETestSuite) TestChannelUsersRemoveCmd() {
	s.SetupTestHelper().InitBasic(s.T())

	user, appErr := s.th.App.CreateUser(s.th.Context, &model.User{Email: s.th.GenerateTestEmail(), Username: model.NewUsername(), Password: model.NewId()})
	s.Require().Nil(appErr)

	_, _, appErr = s.th.App.AddUserToTeam(s.th.Context, s.th.BasicTeam.Id, user.Id, "")
	s.Require().Nil(appErr)

	channelName := api4.GenerateTestChannelName()
	channel, appErr := s.th.App.CreateChannel(s.th.Context, &model.Channel{
		TeamId:      s.th.BasicTeam.Id,
		Name:        channelName,
		DisplayName: "dn_" + channelName,
		Type:        model.ChannelTypeOpen,
	}, false)
	s.Require().Nil(appErr)

	s.RunForSystemAdminAndLocal("Remove user from nonexistent channel", func(c client.Client) {
		printer.Clean()

		nonexistentChannelName := "nonexistent"
		err := channelUsersRemoveCmdF(c, &cobra.Command{}, []string{nonexistentChannelName, user.Id})
		s.Require().NotNil(err)
		s.Require().Equal(fmt.Sprintf("unable to find channel %q", nonexistentChannelName), err.Error())
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Remove user from nonexistent channel/Client", func() {
		printer.Clean()

		_, appErr = s.th.App.AddChannelMember(s.th.Context, s.th.BasicUser.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)
		defer func() {
			appErr = s.th.App.RemoveUserFromChannel(s.th.Context, s.th.BasicUser.Id, s.th.SystemAdminUser.Id, channel)
			s.Require().Nil(appErr)
		}()

		nonexistentChannelName := "nonexistent"
		err := channelUsersRemoveCmdF(s.th.Client, &cobra.Command{}, []string{nonexistentChannelName, user.Id})
		s.Require().NotNil(err)
		s.Require().Equal(fmt.Sprintf("unable to find channel %q", nonexistentChannelName), err.Error())
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.RunForSystemAdminAndLocal("Remove nonexistent user from channel", func(c client.Client) {
		printer.Clean()

		nonexistentUserName := "nonexistent"
		err := channelUsersRemoveCmdF(c, &cobra.Command{}, []string{channel.Id, nonexistentUserName})
		s.Require().ErrorContains(err, "unable to find user")
		s.Require().ErrorContains(err, nonexistentUserName)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 1)
		s.Require().Equal(fmt.Sprintf("unable to find user %q", nonexistentUserName), printer.GetErrorLines()[0])
	})

	s.Run("Remove nonexistent user from channel/Client", func() {
		printer.Clean()

		_, appErr = s.th.App.AddChannelMember(s.th.Context, s.th.BasicUser.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)
		defer func() {
			appErr = s.th.App.RemoveUserFromChannel(s.th.Context, s.th.BasicUser.Id, s.th.SystemAdminUser.Id, channel)
			s.Require().Nil(appErr)
		}()

		nonexistentUserName := "nonexistent"
		err := channelUsersRemoveCmdF(s.th.Client, &cobra.Command{}, []string{channel.Id, nonexistentUserName})
		s.Require().ErrorContains(err, "unable to find user")
		s.Require().ErrorContains(err, nonexistentUserName)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 1)
		s.Require().Equal(fmt.Sprintf("unable to find user %q", nonexistentUserName), printer.GetErrorLines()[0])
	})

	s.Run("Remove user from channel without permission/Client", func() {
		printer.Clean()

		var members model.ChannelMembers
		_, appErr = s.th.App.AddChannelMember(s.th.Context, user.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)
		members, appErr = s.th.App.GetChannelMembersByIds(s.th.Context, channel.Id, []string{user.Id})
		s.Require().Nil(appErr)
		s.Require().Len(members, 1)
		s.Require().Equal(user.Id, (members)[0].UserId)

		err := channelUsersRemoveCmdF(s.th.Client, &cobra.Command{}, []string{channel.Id, user.Id})
		s.Require().ErrorContains(err, "unable to remove")
		s.Require().ErrorContains(err, user.Id)
		s.Require().ErrorContains(err, channelName)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 1)
		s.Require().Contains(printer.GetErrorLines()[0], fmt.Sprintf("unable to remove %q from %q", user.Id, channelName))
		s.Require().Contains(printer.GetErrorLines()[0], "You do not have the appropriate permissions")
	})

	s.Run("Remove user from channel/Client", func() {
		printer.Clean()

		_, appErr = s.th.App.AddChannelMember(s.th.Context, s.th.BasicUser.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)
		defer func() {
			appErr = s.th.App.RemoveUserFromChannel(s.th.Context, s.th.BasicUser.Id, s.th.SystemAdminUser.Id, channel)
			s.Require().Nil(appErr)
		}()

		var members model.ChannelMembers
		_, appErr = s.th.App.AddChannelMember(s.th.Context, user.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)
		members, appErr = s.th.App.GetChannelMembersByIds(s.th.Context, channel.Id, []string{user.Id})
		s.Require().Nil(appErr)
		s.Require().Len(members, 1)
		s.Require().Equal(user.Id, (members)[0].UserId)

		err := channelUsersRemoveCmdF(s.th.Client, &cobra.Command{}, []string{channel.Id, user.Id})
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)

		members, appErr = s.th.App.GetChannelMembersByIds(s.th.Context, channel.Id, []string{user.Id})
		s.Require().Nil(appErr)
		s.Require().Len(members, 0)
	})

	s.RunForSystemAdminAndLocal("Remove user from channel", func(c client.Client) {
		printer.Clean()

		_, appErr = s.th.App.AddChannelMember(s.th.Context, user.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)
		members, appErr := s.th.App.GetChannelMembersByIds(s.th.Context, channel.Id, []string{user.Id})
		s.Require().Nil(appErr)
		s.Require().Len(members, 1)
		s.Require().Equal(user.Id, (members)[0].UserId)

		err := channelUsersRemoveCmdF(c, &cobra.Command{}, []string{channel.Id, user.Id})
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)

		members, appErr = s.th.App.GetChannelMembersByIds(s.th.Context, channel.Id, []string{user.Id})
		s.Require().Nil(appErr)
		s.Require().Len(members, 0)
	})
}

func (s *MmctlE2ETestSuite) TestChannelUsersRestrictionCmdF() {
	s.SetupTestHelper().InitBasic(s.T())

	s.th.ConfigStore.SetReadOnlyFF(false)
	defer s.th.ConfigStore.SetReadOnlyFF(true)

	enableReadOnlyMembers := func() {
		s.th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.ReadOnlyChannelMembers = true })
	}

	newTeamMember := func(guest bool) *model.User {
		user := &model.User{Email: s.th.GenerateTestEmail(), Username: model.NewUsername(), Password: model.NewId()}
		var appErr *model.AppError
		if guest {
			user, appErr = s.th.App.CreateGuest(s.th.Context, user)
		} else {
			user, appErr = s.th.App.CreateUser(s.th.Context, user)
		}
		s.Require().Nil(appErr)

		_, _, appErr = s.th.App.AddUserToTeam(s.th.Context, s.th.BasicTeam.Id, user.Id, "")
		s.Require().Nil(appErr)
		return user
	}

	channelName := api4.GenerateTestChannelName()
	channel, appErr := s.th.App.CreateChannel(s.th.Context, &model.Channel{
		TeamId:      s.th.BasicTeam.Id,
		Name:        channelName,
		DisplayName: "dn_" + channelName,
		Type:        model.ChannelTypeOpen,
	}, false)
	s.Require().Nil(appErr)

	getMember := func(user *model.User) *model.ChannelMember {
		member, appErr := s.th.App.GetChannelMember(s.th.Context, channel.Id, user.Id)
		s.Require().Nil(appErr)
		return member
	}

	s.RunForSystemAdminAndLocal("Make a user read-only and remove it again", func(c client.Client) {
		printer.Clean()
		enableReadOnlyMembers()

		user := newTeamMember(false)
		_, appErr := s.th.App.AddChannelMember(s.th.Context, user.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)

		err := channelUsersRestrictionCmdF(c, channelUsersRestrictionTestCmd(s.T()), []string{channel.Id, "read-only", user.Id})
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Len(printer.GetErrorLines(), 0)

		member := getMember(user)
		s.Require().Equal(model.ChannelMemberRestrictionReadOnly, member.SchemeRestriction)
		s.Require().True(member.SchemeUser)
		s.Require().Equal(model.ChannelReadOnlyRoleId, member.Roles)

		printer.Clean()
		err = channelUsersRestrictionCmdF(c, channelUsersRestrictionTestCmd(s.T()), []string{channel.Id, "none", user.Id})
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Len(printer.GetErrorLines(), 0)

		member = getMember(user)
		s.Require().Equal(model.ChannelMemberRestrictionNone, member.SchemeRestriction)
		s.Require().True(member.SchemeUser)
		s.Require().Equal(model.ChannelUserRoleId, member.Roles)
	})

	s.RunForSystemAdminAndLocal("Make a guest read-only and remove it again", func(c client.Client) {
		printer.Clean()
		enableReadOnlyMembers()

		guest := newTeamMember(true)
		_, appErr := s.th.App.AddChannelMember(s.th.Context, guest.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)

		err := channelUsersRestrictionCmdF(c, channelUsersRestrictionTestCmd(s.T()), []string{channel.Id, "read-only", guest.Id})
		s.Require().Nil(err)
		s.Require().Len(printer.GetErrorLines(), 0)

		member := getMember(guest)
		s.Require().Equal(model.ChannelMemberRestrictionReadOnly, member.SchemeRestriction)
		s.Require().True(member.SchemeGuest)
		s.Require().Equal(model.ChannelReadOnlyRoleId, member.Roles)

		err = channelUsersRestrictionCmdF(c, channelUsersRestrictionTestCmd(s.T()), []string{channel.Id, "none", guest.Id})
		s.Require().Nil(err)
		s.Require().Len(printer.GetErrorLines(), 0)

		member = getMember(guest)
		s.Require().Equal(model.ChannelMemberRestrictionNone, member.SchemeRestriction)
		s.Require().True(member.SchemeGuest)
		s.Require().Equal(model.ChannelGuestRoleId, member.Roles)
	})

	s.RunForSystemAdminAndLocal("Make a user and a guest commenters and switch them to read-only", func(c client.Client) {
		enableReadOnlyMembers()

		user := newTeamMember(false)
		guest := newTeamMember(true)
		for _, u := range []*model.User{user, guest} {
			_, appErr := s.th.App.AddChannelMember(s.th.Context, u.Id, channel, app.ChannelMemberOpts{})
			s.Require().Nil(appErr)

			err := channelUsersRestrictionCmdF(c, channelUsersRestrictionTestCmd(s.T()), []string{channel.Id, "commenter", u.Id})
			s.Require().Nil(err)

			member := getMember(u)
			s.Require().Equal(model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
			s.Require().Equal(model.ChannelCommenterRoleId, member.Roles)

			err = channelUsersRestrictionCmdF(c, channelUsersRestrictionTestCmd(s.T()), []string{channel.Id, "read-only", u.Id})
			s.Require().Nil(err)
			s.Require().Equal(model.ChannelReadOnlyRoleId, getMember(u).Roles)
		}
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.RunForSystemAdminAndLocal("A channel admin cannot be made read-only", func(c client.Client) {
		printer.Clean()
		enableReadOnlyMembers()

		user := newTeamMember(false)
		_, appErr := s.th.App.AddChannelMember(s.th.Context, user.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)
		_, appErr = s.th.App.UpdateChannelMemberSchemeRoles(s.th.Context, channel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeAdmin: true})
		s.Require().Nil(appErr)

		err := channelUsersRestrictionCmdF(c, channelUsersRestrictionTestCmd(s.T()), []string{channel.Id, "read-only", user.Id})
		s.Require().ErrorContains(err, "channel admin")
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 1)

		member := getMember(user)
		s.Require().Equal(model.ChannelMemberRestrictionNone, member.SchemeRestriction)
		s.Require().True(member.SchemeAdmin)
	})

	s.RunForSystemAdminAndLocal("Make a nonexistent user read-only", func(c client.Client) {
		printer.Clean()

		err := channelUsersRestrictionCmdF(c, channelUsersRestrictionTestCmd(s.T()), []string{channel.Id, "read-only", "nonexistent"})
		s.Require().ErrorContains(err, "unable to find user")
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 1)
	})

	s.RunForSystemAdminAndLocal("Make a user read-only in a nonexistent channel", func(c client.Client) {
		printer.Clean()

		err := channelUsersRestrictionCmdF(c, channelUsersRestrictionTestCmd(s.T()), []string{"nonexistent", "read-only", s.th.BasicUser.Id})
		s.Require().EqualError(err, fmt.Sprintf("unable to find channel %q", "nonexistent"))
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Make a user read-only without permission/Client", func() {
		printer.Clean()

		user := newTeamMember(false)
		_, appErr := s.th.App.AddChannelMember(s.th.Context, user.Id, channel, app.ChannelMemberOpts{})
		s.Require().Nil(appErr)

		err := channelUsersRestrictionCmdF(s.th.Client, channelUsersRestrictionTestCmd(s.T()), []string{channel.Id, "read-only", user.Id})
		s.Require().ErrorContains(err, "unable to")
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 1)

		s.Require().Equal(model.ChannelMemberRestrictionNone, getMember(user).SchemeRestriction)
	})
}
