// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"net/http"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

// signInClient is the client a single sign-on sign-in completes in, which the
// browser that came back from the provider may not be.
func signInClient(r *http.Request, resume model.PendingSignInResume) string {
	switch {
	case resume.Flow == model.PendingSignInFlowDesktop:
		return model.SignInClientDesktop
	case resume.Flow == model.PendingSignInFlowMobile, resume.Flow == model.PendingSignInFlowMobileCode, resume.IsMobile:
		return model.SignInClientMobile
	}
	return app.SignInClientOfUserAgent(r.UserAgent(), false)
}

func desktopPendingSignInResume(c *Context, desktopToken, redirectTo string) model.PendingSignInResume {
	return model.PendingSignInResume{
		Flow:              model.PendingSignInFlowDesktop,
		RedirectURL:       c.GetSiteURLHeader() + "/login/desktop",
		DesktopRedirectTo: redirectTo,
		IsDesktopDev:      strings.HasPrefix(desktopToken, "dev-"),
	}
}

// pauseForSecondStep holds a single sign-on sign-in that still owes a second
// step and sends the browser to the second-step page, before any desktop
// token, mobile redirect or session exists. It reports whether it did.
func pauseForSecondStep(c *Context, w http.ResponseWriter, r *http.Request, user *model.User, signIn *model.SignInRecord, resume model.PendingSignInResume, clientToken string) (bool, *model.AppError) {
	purpose, err := c.App.SecondStepOwed(c.AppContext, user, signIn, signInClient(r, resume))
	if err != nil || purpose == "" {
		return false, model.AsAppError(err)
	}

	token, err := c.App.StartPendingSignIn(c.AppContext, user, signIn, purpose, resume, clientToken)
	if err != nil {
		return false, model.AsAppError(err)
	}
	http.SetCookie(w, c.App.PendingSignInCookie(r, token))

	page := c.GetSiteURLHeader() + model.PendingSignInPagePath
	if clientToken != "" {
		page = utils.AppendQueryParamsToURL(page, map[string]string{"client_token": clientToken})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.Redirect(w, r, page, http.StatusFound)
	return true, nil
}
