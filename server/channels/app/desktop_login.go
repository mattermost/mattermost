// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

func (a *App) GenerateAndSaveDesktopToken(createAt int64, user *model.User, signIn *model.SignInRecord) (*string, *model.AppError) {
	token := model.NewRandomString(64)
	err := a.Srv().Store().DesktopTokens().Insert(token, createAt, user.Id, a.handoffSignInRecord(signIn))
	if err != nil {
		// Delete any other related tokens if there's an error
		if deleteErr := a.Srv().Store().DesktopTokens().DeleteByUserId(user.Id); deleteErr != nil {
			a.Log().Error("Unable to delete desktop token", mlog.Err(deleteErr))
		}
		return nil, model.NewAppError("GenerateAndSaveDesktopToken", "app.desktop_token.generateServerToken.invalid_or_expired", nil, "", http.StatusBadRequest).Wrap(err)
	}

	return &token, nil
}

// ValidateDesktopToken consumes the token and returns its user and the record
// of the sign-in that issued it, if any.
func (a *App) ValidateDesktopToken(rctx request.CTX, token string, expiryTime int64) (*model.User, *model.SignInRecord, *model.AppError) {
	// Atomically consume the token: delete it and return its UserId in one operation.
	// This prevents duplicate sessions from concurrent requests racing on the same token.
	userId, signIn, err := a.Srv().Store().DesktopTokens().ConsumeToken(token, expiryTime)
	if err != nil {
		return nil, nil, model.NewAppError("ValidateDesktopToken", "app.desktop_token.validate.invalid", nil, "", http.StatusUnauthorized).Wrap(err)
	}
	if userId == nil {
		// Token was not found or already consumed.
		return nil, nil, model.NewAppError("ValidateDesktopToken", "app.desktop_token.validate.invalid", nil, "", http.StatusUnauthorized)
	}

	// Get the user profile
	user, userErr := a.GetUser(rctx, *userId)
	if userErr != nil {
		return nil, nil, model.NewAppError("ValidateDesktopToken", "app.desktop_token.validate.no_user", nil, "", http.StatusInternalServerError).Wrap(userErr)
	}

	// Clean up any remaining tokens for this user (e.g. from multiple concurrent login attempts).
	if deleteErr := a.Srv().Store().DesktopTokens().DeleteByUserId(*userId); deleteErr != nil {
		a.Log().Error("Unable to delete desktop token", mlog.Err(deleteErr))
	}

	return user, signIn, nil
}
