// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"net/url"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// spaceLandingURL is where an email or a push takes a user to a space: the spaces route, never the
// channels route, which is how a channel is opened.
func spaceLandingURL(siteURL, teamName, spaceName string) string {
	return siteURL + "/landing#/" + url.PathEscape(teamName) + "/spaces/" + url.PathEscape(spaceName)
}

// notifyAddedToSpace tells a user that somebody added them to a space. A channel does this with a
// system post that notifies the user as a mention. A space has no posts, so the email and the push
// are sent from here, with the same preferences deciding whether the user gets them.
func (a *App) notifyAddedToSpace(rctx request.CTX, adder, added *model.User, space *model.Channel) {
	if adder == nil || added == nil || space == nil || adder.Id == added.Id || added.IsBot || added.IsRemote() || added.DeleteAt != 0 {
		return
	}

	team, appErr := a.GetTeam(space.TeamId)
	if appErr != nil {
		rctx.Logger().Warn("Failed to get the team of a space, so the added user is not notified",
			mlog.String("space_id", space.Id), mlog.String("user_id", added.Id), mlog.Err(appErr))
		return
	}

	status, appErr := a.GetStatus(added.Id)
	if appErr != nil {
		status = &model.Status{UserId: added.Id, Status: model.StatusOffline}
	}

	cfg := a.Config()
	if *cfg.EmailSettings.SendEmailNotifications && a.userAllowsAddedToSpaceEmail(added, status) {
		if err := a.sendAddedToSpaceEmail(rctx, adder, added, team, space); err != nil {
			rctx.Logger().Warn("Failed to send the added to space email",
				mlog.String("space_id", space.Id), mlog.String("user_id", added.Id), mlog.Err(err))
		}
	}

	if a.canSendPushNotifications() && a.userAllowsAddedToSpacePush(added, status, space) {
		if pushErr := a.sendAddedToSpacePush(rctx, adder, added, team, space); pushErr != nil {
			rctx.Logger().Warn("Failed to send the added to space push notification",
				mlog.String("space_id", space.Id), mlog.String("user_id", added.Id), mlog.Err(pushErr))
		}
	}
}

func (a *App) userAllowsAddedToSpaceEmail(user *model.User, status *model.Status) bool {
	if user.NotifyProps[model.EmailNotifyProp] == "false" {
		return false
	}
	if *a.Config().EmailSettings.RequireEmailVerification && !user.EmailVerified {
		return false
	}
	return status.Status != model.StatusOnline && status.Status != model.StatusDnd
}

func (a *App) userAllowsAddedToSpacePush(user *model.User, status *model.Status, space *model.Channel) bool {
	if user.NotifyProps[model.PushNotifyProp] == model.UserNotifyNone {
		return false
	}
	return doesStatusAllowPushNotification(user.NotifyProps, status, space.Id, false) == ""
}

func (a *App) sendAddedToSpaceEmail(rctx request.CTX, adder, added *model.User, team *model.Team, space *model.Channel) error {
	translateFunc := i18n.GetUserTranslations(added.Locale)
	senderName := adder.GetDisplayNameWithPrefix(a.GetNotificationNameFormat(added), "@")
	params := map[string]any{
		"SenderName":      senderName,
		"SpaceName":       space.DisplayName,
		"TeamDisplayName": team.DisplayName,
		"SiteName":        *a.Config().TeamSettings.SiteName,
	}

	data := a.Srv().EmailService.NewEmailTemplateData(added.Locale)
	data.Props["SiteURL"] = a.GetSiteURL()
	data.Props["Title"] = translateFunc("app.notification.added_to_space.title", params)
	data.Props["SubTitle"] = translateFunc("app.notification.added_to_space.subTitle", params)
	data.Props["Button"] = translateFunc("app.notification.added_to_space.button")
	data.Props["ButtonURL"] = spaceLandingURL(a.GetSiteURL(), team.Name, space.Name)
	data.Props["SenderName"] = senderName
	data.Props["InviteFooterTitle"] = translateFunc("app.notification.footer.title")
	data.Props["InviteFooterInfo"] = translateFunc("app.notification.footer.infoLogin") + translateFunc("app.notification.footer.info")
	data.Props["InviteFooterLearnMore"] = ""

	body, err := a.Srv().TemplatesContainer().RenderToString("invite_body", data)
	if err != nil {
		return err
	}

	subject := translateFunc("app.notification.added_to_space.subject", params)
	return a.Srv().EmailService.SendMailWithEmbeddedFiles(added.Email, subject, body, nil, "", "", "", "AddedToSpace")
}

func (a *App) sendAddedToSpacePush(rctx request.CTX, adder, added *model.User, team *model.Team, space *model.Channel) error {
	translateFunc := i18n.GetUserTranslations(added.Locale)

	msg := &model.PushNotification{
		Category:   model.CategoryCanReply,
		Version:    model.PushMessageV2,
		Type:       model.PushTypeMessage,
		TeamId:     team.Id,
		ChannelId:  space.Id,
		SenderId:   adder.Id,
		IsIdLoaded: false,
	}

	// Only the full contents setting puts the names of the sender and of the space on the device.
	if *a.Config().EmailSettings.PushNotificationContents == model.FullNotification {
		senderName := adder.GetDisplayNameWithPrefix(a.GetNotificationNameFormat(added), "@")
		msg.ChannelName = space.DisplayName
		msg.SenderName = senderName
		msg.Message = translateFunc("app.notification.added_to_space.push", map[string]any{
			"SenderName": senderName,
			"SpaceName":  space.DisplayName,
		})
	} else {
		msg.Message = translateFunc("app.notification.added_to_space.push_generic")
	}

	badge, appErr := a.getUserBadgeCount(added.Id, a.IsCRTEnabledForUser(rctx, added.Id))
	if appErr != nil {
		return model.NewAppError("sendAddedToSpacePush", "app.user.get_badge_count.app_error", nil, "", http.StatusInternalServerError).Wrap(appErr)
	}
	msg.Badge = badge
	msg.ChannelType = space.Type

	if pushErr := a.sendPushNotificationToAllSessions(rctx, msg, added.Id, ""); pushErr != nil {
		return pushErr
	}
	return nil
}
