// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"slices"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

const authPolicySimulationPageSize = 200

// authenticationPolicySubject is the subject a policy's "who" reads: the
// user's system roles, the IDs of their groups, their attributes and email.
func (a *App) authenticationPolicySubject(rctx request.CTX, user *model.User) (model.Subject, error) {
	base, appErr := a.BuildAccessControlSubject(rctx, user.Id, user.Roles, "")
	if appErr != nil {
		return model.Subject{}, appErr
	}
	subject := *base
	subject.Roles = user.GetRoles()
	groups, err := a.Srv().Store().Group().GetByUser(user.Id, model.GroupSearchOpts{})
	if err != nil {
		return model.Subject{}, errors.Wrap(err, "failed to read the user's groups")
	}
	subject.Groups = make([]string, 0, len(groups))
	for _, group := range groups {
		subject.Groups = append(subject.Groups, group.Id)
	}
	return subject, nil
}

// SimulateAuthenticationPolicies tests the saved policies, with request's
// draft in place, against the people request names or, without names, every
// active person up to model.AuthenticationPolicySimulationMaxUsers. Per-person
// verdicts are returned only for named people.
func (a *App) SimulateAuthenticationPolicies(rctx request.CTX, simRequest *model.AuthenticationPolicySimulationRequest) (*model.AuthenticationPolicySimulation, error) {
	const where = "SimulateAuthenticationPolicies"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	if appErr := simRequest.IsValid(); appErr != nil {
		return nil, appErr
	}
	checker := a.Srv().AuthenticationPolicy
	if checker == nil {
		return nil, model.NewAppError(where, "app.authentication_policy.unavailable.app_error", nil, "", http.StatusNotImplemented)
	}

	policies, err := a.GetAuthenticationPolicies()
	if err != nil {
		return nil, err
	}
	if simRequest.Policy != nil {
		policies, err = a.withDraftPolicy(where, policies, simRequest.Policy)
		if err != nil {
			return nil, err
		}
	}

	users, truncated, err := a.authenticationPolicySimulationUsers(rctx, simRequest.UserIds)
	if err != nil {
		return nil, model.NewAppError(where, "app.authentication_policy.simulate.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	sim, err := checker.Simulate(a.policiesForEvaluation(policies), users, simRequest.SignIn, a.Srv().License())
	if err != nil {
		return nil, model.NewAppError(where, "app.authentication_policy.simulate.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	sim.Truncated = truncated
	if len(simRequest.UserIds) == 0 {
		sim.Users = []model.AuthenticationPolicySimulationResult{}
	}
	return sim, nil
}

// withDraftPolicy returns policies with draft in place of the saved policy of
// its id, or just above Default when it has none. The draft is checked as a
// save would check it.
func (a *App) withDraftPolicy(where string, policies []*model.AuthenticationPolicy, draft *model.AuthenticationPolicy) ([]*model.AuthenticationPolicy, error) {
	draft = draft.Clone()
	index := len(policies) - 1
	if draft.Id == "" {
		draft.Id = model.NewId()
		policies = slices.Insert(slices.Clone(policies), index, draft)
	} else {
		index = slices.IndexFunc(policies, func(p *model.AuthenticationPolicy) bool { return p.Id == draft.Id })
		if index < 0 {
			return nil, model.NewAppError(where, "app.authentication_policy.not_found.app_error", nil, "", http.StatusNotFound)
		}
		if policies[index].BuiltIn != "" {
			return nil, model.NewAppError(where, "app.authentication_policy.built_in.app_error", nil, "", http.StatusBadRequest)
		}
		policies = slices.Clone(policies)
		policies[index] = draft
	}
	draft.Position = index
	if appErr := draft.IsValid(); appErr != nil {
		return nil, appErr
	}
	if err := a.checkAuthenticationPolicy(where, draft); err != nil {
		return nil, err
	}
	return policies, nil
}

func (a *App) authenticationPolicySimulationUsers(rctx request.CTX, userIds []string) ([]model.AuthenticationPolicySimulationUser, bool, error) {
	var users []*model.User
	truncated := false
	if len(userIds) > 0 {
		var err error
		users, err = a.Srv().Store().User().GetProfileByIds(rctx, userIds, nil, false)
		if err != nil {
			return nil, false, errors.Wrap(err, "failed to read the users")
		}
	} else {
		for page := 0; ; page++ {
			batch, err := a.Srv().Store().User().GetAllProfiles(&model.UserGetOptions{Page: page, PerPage: authPolicySimulationPageSize, Active: true})
			if err != nil {
				return nil, false, errors.Wrap(err, "failed to read the users")
			}
			users = append(users, batch...)
			if len(users) > model.AuthenticationPolicySimulationMaxUsers {
				users = users[:model.AuthenticationPolicySimulationMaxUsers]
				truncated = true
				break
			}
			if len(batch) < authPolicySimulationPageSize {
				break
			}
		}
	}

	providerMfa := map[string]bool{}
	simUsers := make([]model.AuthenticationPolicySimulationUser, 0, len(users))
	for _, user := range users {
		if user.IsBot {
			continue
		}
		subject, err := a.authenticationPolicySubject(rctx, user)
		if err != nil {
			return nil, false, err
		}
		provider := model.SignInProviderOfAccount(user)
		reports, ok := providerMfa[provider]
		if !ok {
			reports, err = a.providerReportsMfa(provider)
			if err != nil {
				return nil, false, err
			}
			providerMfa[provider] = reports
		}
		simUsers = append(simUsers, model.AuthenticationPolicySimulationUser{
			Subject:     subject,
			ProviderId:  provider,
			HasPassword: provider == model.SignInProviderEmail && user.Password != "",
			MfaSetUp:    model.AuthenticationPolicyMfaMethodSetUp{Totp: user.MfaActive, ProviderMfa: reports},
		})
	}
	return simUsers, truncated, nil
}

// providerReportsMfa reports whether a provider can report MFA: it is a
// single sign-on provider with values mapped.
func (a *App) providerReportsMfa(provider string) (bool, error) {
	if !model.IsSsoProviderId(provider) {
		return false, nil
	}
	mapping, err := a.GetProviderMfaMapping(provider)
	if err != nil {
		return false, errors.Wrap(err, "failed to read the provider's MFA mapping")
	}
	return len(mapping.Acr)+len(mapping.Amr)+len(mapping.AuthnContext) > 0, nil
}
