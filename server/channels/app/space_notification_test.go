// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/email"
)

type capturedMail struct {
	to, subject, body string
}

// capturingEmailService records the emails an app sends instead of handing them to an SMTP server.
type capturingEmailService struct {
	email.ServiceInterface
	mut   sync.Mutex
	mails []capturedMail
}

func (c *capturingEmailService) SendMailWithEmbeddedFiles(to, subject, htmlBody string, _ map[string]io.Reader, _, _, _, _ string) error {
	c.mut.Lock()
	defer c.mut.Unlock()
	c.mails = append(c.mails, capturedMail{to: to, subject: subject, body: htmlBody})
	return nil
}

// sent returns the emails about being added to a space, and none of the others the server sends.
func (c *capturingEmailService) sent() []capturedMail {
	c.mut.Lock()
	defer c.mut.Unlock()
	var out []capturedMail
	for _, m := range c.mails {
		if strings.Contains(m.subject, "added you to the space") {
			out = append(out, m)
		}
	}
	return out
}

func TestSpaceLandingURL(t *testing.T) {
	tests := []struct {
		name, siteURL, team, space, want string
	}{
		{"plain", "http://localhost:8065", "eng", "design", "http://localhost:8065/landing#/eng/spaces/design"},
		{"with a path", "https://example.com/mm", "eng", "design", "https://example.com/mm/landing#/eng/spaces/design"},
		{"names are escaped", "http://localhost:8065", "eng", "a/b", "http://localhost:8065/landing#/eng/spaces/a%2Fb"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, spaceLandingURL(tc.siteURL, tc.team, tc.space))
		})
	}
}

func TestNotifyAddedToSpace(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	handler := &testPushNotificationHandler{t: t, behavior: "simple"}
	pushServer := httptest.NewServer(http.HandlerFunc(handler.handleReq))
	defer pushServer.Close()

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
		*cfg.EmailSettings.SendEmailNotifications = true
		*cfg.EmailSettings.RequireEmailVerification = false
		*cfg.EmailSettings.SendPushNotifications = true
		*cfg.EmailSettings.PushNotificationServer = pushServer.URL
		*cfg.EmailSettings.PushNotificationContents = model.FullNotification
	})

	mails := &capturingEmailService{ServiceInterface: th.Server.EmailService}
	th.Server.EmailService = mails

	id := model.NewId()
	space, spaceErr := th.App.CreateSpace(th.Context, &model.Channel{
		DisplayName: "Design " + id,
		Name:        "space-" + id,
		Type:        model.ChannelTypeOpen,
		TeamId:      th.BasicTeam.Id,
	}, th.BasicUser.Id)
	require.NoError(t, spaceErr)

	adder := th.BasicUser
	session, sessionErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser2.Id,
		DeviceId:  model.PushNotifyAppleReactNative + ":spacetoken",
		ExpiresAt: model.GetMillis() + 100000,
	})
	require.Nil(t, sessionErr)
	require.NotNil(t, session)

	bot := th.CreateBot(t)
	botUser, userErr := th.App.GetUser(th.Context, bot.UserId)
	require.Nil(t, userErr)

	tests := []struct {
		name      string
		added     func() *model.User
		adder     *model.User
		wantEmail bool
		wantPush  bool
	}{
		{
			name:      "a user with the default settings gets an email and a push",
			added:     func() *model.User { return th.BasicUser2.DeepCopy() },
			adder:     adder,
			wantEmail: true,
			wantPush:  true,
		},
		{
			name: "a user who turned email notifications off gets only the push",
			added: func() *model.User {
				u := th.BasicUser2.DeepCopy()
				u.NotifyProps[model.EmailNotifyProp] = "false"
				return u
			},
			adder:    adder,
			wantPush: true,
		},
		{
			name: "a user who turned push notifications off gets only the email",
			added: func() *model.User {
				u := th.BasicUser2.DeepCopy()
				u.NotifyProps[model.PushNotifyProp] = model.UserNotifyNone
				return u
			},
			adder:     adder,
			wantEmail: true,
		},
		{
			name: "a user whose email is not verified gets only the push when verification is required",
			added: func() *model.User {
				u := th.BasicUser2.DeepCopy()
				u.EmailVerified = false
				th.App.UpdateConfig(func(cfg *model.Config) { *cfg.EmailSettings.RequireEmailVerification = true })
				return u
			},
			adder:    adder,
			wantPush: true,
		},
		{
			name:  "nobody is told about adding themselves",
			added: func() *model.User { return th.BasicUser.DeepCopy() },
			adder: adder,
		},
		{
			name:  "a bot is not told",
			added: func() *model.User { return botUser },
			adder: adder,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.EmailSettings.RequireEmailVerification = false })
			mailsBefore := len(mails.sent())
			pushesBefore := len(handler.notifications())

			added := tc.added()
			th.App.notifyAddedToSpace(th.Context, tc.adder, added, space)

			sentMails := mails.sent()[mailsBefore:]
			pushes := handler.notifications()[pushesBefore:]

			if tc.wantEmail {
				require.Len(t, sentMails, 1)
				assert.Equal(t, added.Email, sentMails[0].to)
				assert.Contains(t, sentMails[0].subject, "added you to the space "+space.DisplayName)
				assert.NotContains(t, sentMails[0].subject, "channel")
				assert.Contains(t, sentMails[0].body, "http://localhost:8065/landing#/"+th.BasicTeam.Name+"/spaces/"+space.Name)
				assert.NotContains(t, sentMails[0].body, "/channels/")
			} else {
				assert.Empty(t, sentMails)
			}

			if tc.wantPush {
				require.Len(t, pushes, 1)
				assert.Equal(t, space.Id, pushes[0].ChannelId)
				assert.Equal(t, th.BasicTeam.Id, pushes[0].TeamId)
				assert.Empty(t, pushes[0].PostId)
				assert.Contains(t, pushes[0].Message, "added you to the space "+space.DisplayName)
				assert.NotContains(t, pushes[0].Message, "channel")
			} else {
				assert.Empty(t, pushes)
			}
		})
	}

	t.Run("a push with generic contents names neither the space nor the sender", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.PushNotificationContents = model.GenericNotification
		})
		pushesBefore := len(handler.notifications())

		th.App.notifyAddedToSpace(th.Context, adder, th.BasicUser2.DeepCopy(), space)

		pushes := handler.notifications()[pushesBefore:]
		require.Len(t, pushes, 1)
		assert.Equal(t, "You were added to a space", pushes[0].Message)
		assert.Empty(t, pushes[0].ChannelName)
		assert.Empty(t, pushes[0].SenderName)
	})

	t.Run("adding a user to a space through the app notifies them without making a post", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.PushNotificationContents = model.FullNotification
		})
		mailsBefore := len(mails.sent())

		_, appErr := th.App.AddChannelMember(th.Context, th.BasicUser2.Id, space, ChannelMemberOpts{UserRequestorID: adder.Id})
		require.Nil(t, appErr)

		require.Eventually(t, func() bool { return len(mails.sent()) > mailsBefore }, 10*time.Second, 20*time.Millisecond)
		assert.Zero(t, postCountIn(t, th, space.Id))
	})
}
