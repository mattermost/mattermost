// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/imports"
	"github.com/mattermost/mattermost/server/v8/channels/app/teams"
	"github.com/mattermost/mattermost/server/v8/channels/app/users"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

// -- Bulk Import Functions --
// These functions import data directly into the database. Security and permission checks are bypassed but validity is
// still enforced.
func (a *App) importScheme(rctx request.CTX, data *imports.SchemeImportData, dryRun bool) *model.AppError {
	var fields []mlog.Field
	if data != nil && data.Name != nil {
		fields = append(fields, mlog.String("scheme_name", *data.Name))
	}
	rctx.Logger().Info("Validating scheme", fields...)

	if err := imports.ValidateSchemeImportData(data); err != nil {
		return err
	}

	// If this is a Dry Run, do not continue any further.
	if dryRun {
		return nil
	}

	rctx.Logger().Info("Importing scheme", fields...)

	scheme, err := a.GetSchemeByName(*data.Name)
	if err != nil {
		scheme = new(model.Scheme)
	} else if scheme.Scope != *data.Scope {
		return model.NewAppError("BulkImport", "app.import.import_scheme.scope_change.error", map[string]any{"SchemeName": scheme.Name}, "", http.StatusBadRequest)
	}

	scheme.Name = *data.Name
	scheme.DisplayName = *data.DisplayName
	scheme.Scope = *data.Scope

	if data.Description != nil {
		scheme.Description = *data.Description
	}

	if scheme.Id == "" {
		scheme, err = a.CreateScheme(scheme)
	} else {
		scheme, err = a.UpdateScheme(scheme)
	}

	if err != nil {
		return err
	}

	if scheme.Scope == model.SchemeScopeTeam {
		data.DefaultTeamAdminRole.Name = &scheme.DefaultTeamAdminRole
		if err := a.importRole(rctx, data.DefaultTeamAdminRole, dryRun); err != nil {
			return err
		}

		data.DefaultTeamUserRole.Name = &scheme.DefaultTeamUserRole
		if err := a.importRole(rctx, data.DefaultTeamUserRole, dryRun); err != nil {
			return err
		}

		if data.DefaultTeamGuestRole == nil {
			data.DefaultTeamGuestRole = &imports.RoleImportData{
				DisplayName:   new("Team Guest Role for Scheme"),
				SchemeManaged: new(true),
			}
		}
		data.DefaultTeamGuestRole.Name = &scheme.DefaultTeamGuestRole
		if err := a.importRole(rctx, data.DefaultTeamGuestRole, dryRun); err != nil {
			return err
		}
	}

	if scheme.Scope == model.SchemeScopeTeam || scheme.Scope == model.SchemeScopeChannel {
		data.DefaultChannelAdminRole.Name = &scheme.DefaultChannelAdminRole
		if err := a.importRole(rctx, data.DefaultChannelAdminRole, dryRun); err != nil {
			return err
		}

		data.DefaultChannelUserRole.Name = &scheme.DefaultChannelUserRole
		if err := a.importRole(rctx, data.DefaultChannelUserRole, dryRun); err != nil {
			return err
		}

		if data.DefaultChannelGuestRole == nil {
			data.DefaultChannelGuestRole = &imports.RoleImportData{
				DisplayName:   new("Channel Guest Role for Scheme"),
				SchemeManaged: new(true),
			}
		}
		data.DefaultChannelGuestRole.Name = &scheme.DefaultChannelGuestRole
		if err := a.importRole(rctx, data.DefaultChannelGuestRole, dryRun); err != nil {
			return err
		}
	}

	return nil
}

func (a *App) importRole(rctx request.CTX, data *imports.RoleImportData, dryRun bool) *model.AppError {
	var fields []mlog.Field
	if data != nil && data.Name != nil {
		fields = append(fields, mlog.String("role_name", *data.Name))
	}

	rctx.Logger().Info("Validating role", fields...)

	if err := imports.ValidateRoleImportData(data); err != nil {
		return err
	}

	// If this is a Dry Run, do not continue any further.
	if dryRun {
		return nil
	}

	rctx.Logger().Info("Importing role", fields...)

	role, err := a.GetRoleByName(rctx, *data.Name)
	if err != nil {
		role = new(model.Role)
	}

	role.Name = *data.Name

	if data.DisplayName != nil {
		role.DisplayName = *data.DisplayName
	}

	if data.Description != nil {
		role.Description = *data.Description
	}

	if data.Permissions != nil {
		role.Permissions = *data.Permissions
	}

	if data.SchemeManaged != nil {
		role.SchemeManaged = *data.SchemeManaged
	}

	if role.Id == "" {
		_, err = a.CreateRole(role)
	} else {
		_, err = a.UpdateRole(role)
	}

	return err
}

func (a *App) importTeam(rctx request.CTX, data *imports.TeamImportData, dryRun bool, destinationTeam string) *model.AppError {
	var fields []mlog.Field
	if data != nil && data.Name != nil {
		fields = append(fields, mlog.String("team_name", *data.Name))
	}
	rctx.Logger().Info("Validating team", fields...)

	if err := imports.ValidateTeamImportData(data); err != nil {
		return err
	}

	// If this is a Dry Run, do not continue any further.
	if dryRun {
		return nil
	}

	rctx.Logger().Info("Importing team", fields...)
	teamName := strings.ToLower(*data.Name)

	var team *model.Team
	team, err := a.Srv().Store().Team().GetByName(teamName)
	if err != nil {
		team = &model.Team{
			Name: teamName,
		}
	}

	if destinationTeam != "" && team.Id != "" {
		// Existing team in a dest migration: preserve whatever display name is
		// already there so a customer's manual rename is not clobbered on
		// incremental re-runs.
	} else {
		// New team (any context) or regular import: use the export display name.
		team.DisplayName = *data.DisplayName
	}
	team.Type = *data.Type

	if data.Description != nil {
		team.Description = *data.Description
	}

	if data.AllowOpenInvite != nil {
		team.AllowOpenInvite = *data.AllowOpenInvite
	}

	if data.Scheme != nil {
		scheme, err := a.GetSchemeByName(*data.Scheme)
		if err != nil {
			return err
		}

		if scheme.DeleteAt != 0 {
			return model.NewAppError("BulkImport", "app.import.import_team.scheme_deleted.error", nil, "", http.StatusBadRequest)
		}

		if scheme.Scope != model.SchemeScopeTeam {
			return model.NewAppError("BulkImport", "app.import.import_team.scheme_wrong_scope.error", nil, "", http.StatusBadRequest)
		}

		team.SchemeId = &scheme.Id
	}

	if team.Id == "" {
		if _, err := a.CreateTeam(rctx, team); err != nil {
			return err
		}
	} else {
		if _, err := a.ch.srv.teamService.UpdateTeam(team, teams.UpdateOptions{Imported: true}); err != nil {
			var invErr *store.ErrInvalidInput
			var nfErr *store.ErrNotFound
			switch {
			case errors.As(err, &nfErr):
				return model.NewAppError("BulkImport", "app.team.get.find.app_error", nil, "", http.StatusNotFound).Wrap(err)
			case errors.As(err, &invErr):
				return model.NewAppError("BulkImport", "app.team.update.find.app_error", nil, "", http.StatusBadRequest).Wrap(err)
			default:
				return model.NewAppError("BulkImport", "app.team.update.updating.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
		}
	}

	return nil
}

func (a *App) importChannel(rctx request.CTX, data *imports.ChannelImportData, dryRun bool) *model.AppError {
	var fields []mlog.Field
	if data != nil && data.Name != nil {
		fields = append(fields, mlog.String("channel_name", *data.Name))
	}
	rctx.Logger().Info("Validating channel", fields...)

	if err := imports.ValidateChannelImportData(data); err != nil {
		return err
	}

	// If this is a Dry Run, do not continue any further.
	if dryRun {
		return nil
	}

	teamName := strings.ToLower(*data.Team)
	channelName := strings.ToLower(*data.Name)

	rctx.Logger().Info("Importing channel", fields...)

	team, err := a.Srv().Store().Team().GetByName(teamName)
	if err != nil {
		return model.NewAppError("BulkImport", "app.import.import_channel.team_not_found.error", map[string]any{"TeamName": teamName}, "", http.StatusBadRequest).Wrap(err)
	}

	var channel *model.Channel
	if result, gErr := a.Srv().Store().Channel().GetByNameIncludeDeleted(team.Id, channelName, true); gErr == nil {
		channel = result
	} else {
		channel = &model.Channel{
			Name: channelName,
		}
	}

	channel.TeamId = team.Id
	channel.DisplayName = *data.DisplayName
	channel.Type = *data.Type

	if data.Header != nil {
		channel.Header = *data.Header
	}

	if data.Purpose != nil {
		channel.Purpose = *data.Purpose
	}

	if data.DefaultUserRestriction != nil {
		channel.DefaultUserRestriction = *data.DefaultUserRestriction
	}

	if data.DefaultGuestRestriction != nil {
		channel.DefaultGuestRestriction = *data.DefaultGuestRestriction
	}

	if data.Scheme != nil {
		scheme, err := a.GetSchemeByName(*data.Scheme)
		if err != nil {
			return err
		}

		if scheme.DeleteAt != 0 {
			return model.NewAppError("BulkImport", "app.import.import_channel.scheme_deleted.error", nil, "", http.StatusBadRequest)
		}

		if scheme.Scope != model.SchemeScopeChannel {
			return model.NewAppError("BulkImport", "app.import.import_channel.scheme_wrong_scope.error", nil, "", http.StatusBadRequest)
		}

		channel.SchemeId = &scheme.Id
	}

	var chErr *model.AppError
	var existingDeleteAt int64
	if channel.Id == "" {
		if _, chErr = a.CreateChannel(rctx, channel, false); chErr != nil {
			return chErr
		}
	} else {
		// UpdateChannel rejects channels with DeleteAt != 0. If the existing
		// channel is currently archived — whether from a prior import run or
		// archived directly on the destination since then — clear it before
		// the update. The correct DeleteAt is restored below.
		existingDeleteAt = channel.DeleteAt
		channel.DeleteAt = 0
		if _, chErr = a.UpdateChannel(rctx, channel); chErr != nil {
			return chErr
		}
	}

	switch {
	case data.DeletedAt != nil && *data.DeletedAt > 0:
		if err := a.Srv().Store().Channel().Delete(channel.Id, *data.DeletedAt); err != nil {
			return model.NewAppError("BulkImport", "app.import.import_channel.deleting.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	case existingDeleteAt > 0:
		// The import data doesn't say this channel is deleted, but it was already
		// archived directly on the destination (e.g. by an admin, between migration
		// runs) — preserve that instead of silently un-archiving it.
		if err := a.Srv().Store().Channel().Delete(channel.Id, existingDeleteAt); err != nil {
			return model.NewAppError("BulkImport", "app.import.import_channel.deleting.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	}

	return nil
}

// createdUserAction maps the created-shell outcome to the report action, so the
// operator log distinguishes a usable auto-created account from one parked for review.
func createdUserAction(createDeactivated bool) imports.UnmatchedUserAction {
	if createDeactivated {
		return imports.UnmatchedUserCreatedInactive
	}
	return imports.UnmatchedUserCreatedActive
}

// hasImportMarker reports whether an earlier, unfinished attempt at this import
// file created the account. A failed lookup counts as no: the account is then
// treated as a username collision.
func (a *App) hasImportMarker(rctx request.CTX, userID string, report *imports.ImportReport) bool {
	if report == nil || report.RunMarker == "" || a.ch.importMarkerFieldID == "" {
		return false
	}
	matches, err := a.Srv().propertyService.ImportMarkerMatches(rctx, a.ch.importMarkerGroupID, a.ch.importMarkerFieldID, userID, report.RunMarker)
	if err != nil {
		rctx.Logger().Warn("Failed to read import marker; treating the account as an existing one", mlog.String("user_id", userID), mlog.Err(err))
		return false
	}
	if !matches {
		return false
	}
	// A concurrent run of the same file may have completed after this run
	// started, leaving markers that only await removal.
	pending, err := a.importMarkerCleanupPending(rctx, report.RunMarker)
	if err != nil {
		rctx.Logger().Warn("Failed to read the import's cleanup state; treating the account as an existing one", mlog.String("user_id", userID), mlog.Err(err))
		return false
	}
	return !pending
}

// setImportMarker marks an account this import created so that a retry of the
// same file recognizes it. A failure only costs the retry that recognition.
func (a *App) setImportMarker(rctx request.CTX, userID string, report *imports.ImportReport) {
	if report == nil || report.RunMarker == "" || a.ch.importMarkerFieldID == "" {
		return
	}
	if err := a.Srv().propertyService.SetImportMarker(rctx, a.ch.importMarkerGroupID, a.ch.importMarkerFieldID, userID, report.RunMarker); err != nil {
		rctx.Logger().Warn("Failed to mark account as created by this import; a retry will treat it as an existing account", mlog.String("user_id", userID), mlog.Err(err))
	}
}

// importMarkerCleanupKey names the system row that records a completed import
// whose markers still have to be removed. The hash is truncated to fit the key.
func importMarkerCleanupKey(runMarker string) string {
	return "ImportMarkerCleanup_" + runMarker[:min(len(runMarker), 40)]
}

// importMarkerCleanupPending reports whether an earlier attempt at this import
// completed its import work but didn't finish removing its markers.
func (a *App) importMarkerCleanupPending(rctx request.CTX, runMarker string) (bool, error) {
	if a.ch.importMarkerFieldID == "" {
		return false, nil
	}
	_, err := a.Srv().Store().System().GetByNameWithContext(store.RequestContextWithMaster(rctx), importMarkerCleanupKey(runMarker))
	if err == nil {
		return true, nil
	}
	if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
		return false, nil
	}
	return false, model.NewAppError("BulkImport", "app.import.bulk_import.import_marker_cleanup_state.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
}

// finishImportMarkers removes the markers of a completed import, after which
// its accounts are treated like any other existing account. The pending row is
// written first so that, if removal fails, a retry only finishes the removal
// instead of setting the accounts up again. Without that row, removing the
// markers is the only way to record that the import completed.
func (a *App) finishImportMarkers(rctx request.CTX, runMarker string) error {
	if a.ch.importMarkerFieldID == "" {
		return nil
	}
	newErr := func(err error) *model.AppError {
		return model.NewAppError("BulkImport", "app.import.bulk_import.import_marker_cleanup.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	key := importMarkerCleanupKey(runMarker)
	saveErr := a.Srv().Store().System().SaveOrUpdate(&model.System{Name: key, Value: "true"})
	cleared, err := a.Srv().propertyService.ClearImportMarkers(rctx, a.ch.importMarkerGroupID, a.ch.importMarkerFieldID, runMarker)
	if err != nil {
		if saveErr != nil {
			rctx.Logger().Error("Failed to record the completed import and to remove its markers; running it again sets up its accounts again", mlog.Int("cleared", cleared), mlog.NamedErr("save_error", saveErr), mlog.Err(err))
			return model.NewAppError("BulkImport", "app.import.bulk_import.import_marker_cleanup_unrecorded.app_error", nil, "", http.StatusInternalServerError).Wrap(errors.Join(saveErr, err))
		}
		rctx.Logger().Error("Failed to remove import markers; run the same import again to finish removing them", mlog.Int("cleared", cleared), mlog.Err(err))
		return newErr(err)
	}
	if saveErr != nil {
		rctx.Logger().Warn("Failed to record the pending marker removal, but the markers were removed", mlog.Int("cleared", cleared), mlog.Err(saveErr))
	}
	// An earlier attempt's row may exist even though this save failed.
	if _, err := a.Srv().Store().System().PermanentDeleteByName(key); err != nil {
		return newErr(err)
	}
	rctx.Logger().Info("Removed import markers", mlog.Int("cleared", cleared))
	return nil
}

func (a *App) importUser(rctx request.CTX, data *imports.UserImportData, dryRun bool, deactivateMissingUsers bool, importedUsers model.ImportedUsersPosture, report *imports.ImportReport) *model.AppError {
	var fields []mlog.Field
	if data != nil && data.Username != nil {
		fields = append(fields, mlog.String("user_name", *data.Username))
	}
	rctx.Logger().Info("Validating user", fields...)

	if data != nil && data.Username != nil && imports.IsRemoteUsername(*data.Username) {
		rctx.Logger().Warn("Skipping Shared Channels remote user; their content is imported only if the user already exists on the destination", fields...)
		return nil
	}

	if err := imports.ValidateUserImportData(data); err != nil {
		return err
	}

	// If this is a Dry Run, do not continue any further.
	if dryRun {
		return nil
	}

	rctx.Logger().Info("Importing user", fields...)

	// We want to avoid database writes if nothing has changed.
	hasUserChanged := false
	hasNotifyPropsChanged := false
	hasUserRolesChanged := false
	hasUserAuthDataChanged := false
	hasUserEmailVerifiedChanged := false

	var user *model.User
	var nErr error
	// createDeactivated is true when this is a scoped import, the user doesn't exist
	// on the destination, and the operator chose --imported-users=inactive. The
	// account is created either way so their posts are preserved; the choice decides
	// whether it arrives usable or pending administrator review. It does not affect a
	// delete_at supplied by the source, which is always preserved below.
	createDeactivated := false

	// pendingUnmatched holds the unmatched-user record for a user we're about to create
	// a shell for. It's recorded in the report only after CreateUser succeeds below:
	// email_exists/username_exists collisions are non-fatal in a scoped import (see
	// stopOnError), so recording up front would log a created_active/inactive entry for
	// an account that was never created.
	var pendingUnmatched *imports.UnmatchedUser

	// hasSSOIdentity is true whenever the import data carries a stable SSO identity
	// (auth_service + auth_data). This is independent of import scope — auth_data
	// is always the safer lookup key when present, regardless of whether this is a
	// scoped or full-server import.
	hasSSOIdentity := data.AuthService != nil && data.AuthData != nil && *data.AuthData != ""
	matchedByAuthData := false
	if hasSSOIdentity {
		// Always match SSO users by auth_data. Falling back to username is unsafe:
		// usernames can change (e.g. via SAML attribute sync), so a username match
		// could silently link content to the wrong account.
		user, nErr = a.Srv().Store().User().GetByAuth(data.AuthData, *data.AuthService)
		if nErr != nil {
			if _, ok := errors.AsType[*store.ErrNotFound](nErr); !ok {
				return model.NewAppError("importUser", "app.user.get_by_auth.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
			}
			// No dest account matched this SSO identity.
			if deactivateMissingUsers {
				// Scoped import: no username fallback — the source and dest are different
				// instances and a username match could silently link content to the wrong
				// account (e.g. if usernames changed via SAML attribute sync). Create a
				// shell so posts are preserved; --imported-users decides whether it
				// arrives usable or pending admin review.
				rctx.Logger().Warn(
					"auth_data match failed during scoped import; creating a shell account to preserve posts",
					mlog.String("username", *data.Username),
					mlog.String("auth_service", *data.AuthService),
					mlog.String("identity_match", "not_found"),
					mlog.String("imported_users", string(importedUsers)),
				)
				createDeactivated = importedUsers == model.ImportedUsersInactive
				pendingUnmatched = &imports.UnmatchedUser{
					Username:    *data.Username,
					AuthService: *data.AuthService,
					Reason:      "sso_auth_data_not_found",
					Action:      createdUserAction(createDeactivated),
				}
				user = &model.User{}
				user.MakeNonNil()
				user.SetDefaultNotifications()
				hasUserChanged = true
			} else {
				// Full import (backup/restore of same instance): fall back to username
				// so existing accounts are found and updated rather than duplicated.
				user, nErr = a.Srv().Store().User().GetByUsername(*data.Username)
				if nErr != nil {
					if _, ok := errors.AsType[*store.ErrNotFound](nErr); !ok {
						return model.NewAppError("importUser", "app.user.get_by_username.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
					}
					user = &model.User{}
					user.MakeNonNil()
					user.SetDefaultNotifications()
					hasUserChanged = true
				}
			}
		} else {
			matchedByAuthData = true
			// If the username changed on the dest, record the mapping so post/reply/reaction
			// processing can find this user even though posts reference the source username.
			if user.Username != *data.Username {
				report.Remap.Add(*data.Username, user.Username)
			}
		}
	} else {
		user, nErr = a.Srv().Store().User().GetByUsername(*data.Username)
		if nErr != nil {
			if _, ok := errors.AsType[*store.ErrNotFound](nErr); !ok {
				return model.NewAppError("importUser", "app.user.get_by_username.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
			}
			if deactivateMissingUsers {
				createDeactivated = importedUsers == model.ImportedUsersInactive
				rctx.Logger().Info("User not found on destination during scoped import; creating to preserve post authorship",
					mlog.String("username", *data.Username),
					mlog.String("imported_users", string(importedUsers)))
				pendingUnmatched = &imports.UnmatchedUser{
					Username: *data.Username,
					Reason:   "username_not_found",
					Action:   createdUserAction(createDeactivated),
				}
			}
			user = &model.User{}
			user.MakeNonNil()
			user.SetDefaultNotifications()
			hasUserChanged = true
		}
	}

	if deactivateMissingUsers && user.Id != "" && !matchedByAuthData &&
		user.Email == strings.ToLower(*data.Email) && a.hasImportMarker(rctx, user.Id, report) {
		// An earlier attempt at this same import file created the account and
		// didn't complete, so this run carries on setting it up.
		rctx.Logger().Info("Scoped import: continuing setup of an account an earlier attempt at this import created",
			mlog.String("username", *data.Username))
		if report != nil {
			report.UnmatchedUsers.Add(imports.UnmatchedUser{
				Username: *data.Username,
				Reason:   "username_not_found",
				Action:   createdUserAction(user.DeleteAt != 0),
			})
		}
	} else if deactivateMissingUsers && user.Id != "" && !matchedByAuthData {
		// A username is not an identity across instances, so in a scoped import an
		// account matched only by username may belong to someone else. Attribute the
		// source user's content and memberships to it, as the username-collision path
		// below does, but never apply the export's email, roles, credentials, profile,
		// or preferences to it.
		rctx.Logger().Warn(
			"Scoped import: source user matched an existing destination account by username only; adding memberships without updating the account",
			mlog.String("source_username", *data.Username),
			mlog.String("matched_dest_username", user.Username),
		)
		if report != nil {
			report.UnmatchedUsers.Add(imports.UnmatchedUser{
				Username: *data.Username,
				Reason:   "username_matched_existing",
				Action:   imports.UnmatchedUserLinkedExisting,
			})
		}
		return a.importUserTeams(rctx, user, *data.Username, data.Teams, deactivateMissingUsers, true, report)
	}

	// When matched by auth_data, preserve the dest username — the whole point of
	// auth_data matching is that the username may have legitimately changed.
	// For new shells (SSO mismatch or missing email user), the source username is used.
	if !matchedByAuthData {
		user.Username = *data.Username
	}

	// When matched by auth_data, preserve the dest email for SAML the same way
	// the store layer already does for OAuth providers (gitlab/google/office365/
	// openid) and effectively does for LDAP (which rejects the whole update on an
	// email mismatch) — SqlUserStore.Update has no equivalent protection for SAML.
	// Without this, a live destination account's current email could be silently
	// reverted to a stale value from the source export.
	preserveEmailForSAML := matchedByAuthData && user.IsSAMLUser()
	if !preserveEmailForSAML && user.Email != *data.Email {
		hasUserChanged = true
		hasUserEmailVerifiedChanged = true // Changing the email resets email verified to false by default.
		user.Email = *data.Email
		user.Email = strings.ToLower(user.Email)
	}

	var password string
	var authService string
	var authData *string

	if data.AuthService != nil {
		if user.AuthService != *data.AuthService {
			hasUserAuthDataChanged = true
		}
		authService = *data.AuthService
	}

	// AuthData and Password are mutually exclusive.
	if data.AuthData != nil {
		if user.AuthData == nil || *user.AuthData != *data.AuthData {
			hasUserAuthDataChanged = true
		}
		authData = data.AuthData
		password = ""
	} else if data.Password != nil {
		password = *data.Password
		authData = nil
	} else {
		var err error
		// If no AuthData or Password is specified, we must generate a password.
		password, err = generatePassword(*a.Config().PasswordSettings.MinimumLength)
		if err != nil {
			return model.NewAppError("importUser", "app.import.generate_password.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		authData = nil
	}

	user.Password = password
	user.AuthService = authService
	user.AuthData = authData

	// Automatically assume all emails are verified.
	emailVerified := true
	if user.EmailVerified != emailVerified {
		user.EmailVerified = emailVerified
		hasUserEmailVerifiedChanged = true
	}

	if data.Nickname != nil {
		if user.Nickname != *data.Nickname {
			user.Nickname = *data.Nickname
			hasUserChanged = true
		}
	}

	if data.FirstName != nil {
		if user.FirstName != *data.FirstName {
			user.FirstName = *data.FirstName
			hasUserChanged = true
		}
	}

	if data.LastName != nil {
		if user.LastName != *data.LastName {
			user.LastName = *data.LastName
			hasUserChanged = true
		}
	}

	if data.Position != nil {
		if user.Position != *data.Position {
			user.Position = *data.Position
			hasUserChanged = true
		}
	}

	if data.Locale != nil {
		if user.Locale != *data.Locale {
			user.Locale = *data.Locale
			hasUserChanged = true
		}
	} else {
		if user.Locale != *a.Config().LocalizationSettings.DefaultClientLocale {
			user.Locale = *a.Config().LocalizationSettings.DefaultClientLocale
			hasUserChanged = true
		}
	}

	if data.DeleteAt != nil {
		if user.DeleteAt != *data.DeleteAt {
			user.DeleteAt = *data.DeleteAt
			hasUserChanged = true
		}
	}

	var roles string
	if data.Roles != nil {
		if user.Roles != *data.Roles {
			roles = *data.Roles
			hasUserRolesChanged = true
		}
	} else if user.Roles == "" {
		// Set SYSTEM_USER roles on newly created users by default.
		if user.Roles != model.SystemUserRoleId {
			roles = model.SystemUserRoleId
			hasUserRolesChanged = true
		}
	}
	user.Roles = roles

	if data.NotifyProps != nil {
		if data.NotifyProps.Desktop != nil {
			if value, ok := user.NotifyProps[model.DesktopNotifyProp]; !ok || value != *data.NotifyProps.Desktop {
				user.AddNotifyProp(model.DesktopNotifyProp, *data.NotifyProps.Desktop)
				hasNotifyPropsChanged = true
			}
		}

		if data.NotifyProps.DesktopSound != nil {
			if value, ok := user.NotifyProps[model.DesktopSoundNotifyProp]; !ok || value != *data.NotifyProps.DesktopSound {
				user.AddNotifyProp(model.DesktopSoundNotifyProp, *data.NotifyProps.DesktopSound)
				hasNotifyPropsChanged = true
			}
		}

		if data.NotifyProps.Email != nil {
			if value, ok := user.NotifyProps[model.EmailNotifyProp]; !ok || value != *data.NotifyProps.Email {
				user.AddNotifyProp(model.EmailNotifyProp, *data.NotifyProps.Email)
				hasNotifyPropsChanged = true
			}
		}

		if data.NotifyProps.Mobile != nil {
			if value, ok := user.NotifyProps[model.PushNotifyProp]; !ok || value != *data.NotifyProps.Mobile {
				user.AddNotifyProp(model.PushNotifyProp, *data.NotifyProps.Mobile)
				hasNotifyPropsChanged = true
			}
		}

		if data.NotifyProps.MobilePushStatus != nil {
			if value, ok := user.NotifyProps[model.PushStatusNotifyProp]; !ok || value != *data.NotifyProps.MobilePushStatus {
				user.AddNotifyProp(model.PushStatusNotifyProp, *data.NotifyProps.MobilePushStatus)
				hasNotifyPropsChanged = true
			}
		}

		if data.NotifyProps.ChannelTrigger != nil {
			if value, ok := user.NotifyProps[model.ChannelMentionsNotifyProp]; !ok || value != *data.NotifyProps.ChannelTrigger {
				user.AddNotifyProp(model.ChannelMentionsNotifyProp, *data.NotifyProps.ChannelTrigger)
				hasNotifyPropsChanged = true
			}
		}

		if data.NotifyProps.CommentsTrigger != nil {
			if value, ok := user.NotifyProps[model.CommentsNotifyProp]; !ok || value != *data.NotifyProps.CommentsTrigger {
				user.AddNotifyProp(model.CommentsNotifyProp, *data.NotifyProps.CommentsTrigger)
				hasNotifyPropsChanged = true
			}
		}

		if data.NotifyProps.MentionKeys != nil {
			if value, ok := user.NotifyProps[model.MentionKeysNotifyProp]; !ok || value != *data.NotifyProps.MentionKeys {
				user.AddNotifyProp(model.MentionKeysNotifyProp, *data.NotifyProps.MentionKeys)
				hasNotifyPropsChanged = true
			}
		} else {
			user.UpdateMentionKeysFromUsername("")
		}
	}

	if data.CustomStatus != nil {
		if err := user.SetCustomStatus(data.CustomStatus); err != nil {
			return model.NewAppError("importUser", "app.import.custom_status.error", nil, "", http.StatusBadRequest).Wrap(err)
		}
	}

	var savedUser *model.User
	var err error
	if user.Id == "" {
		if createDeactivated {
			user.SetProp(model.UserPropsKeyImportedInactive, "true")
			// A delete_at the source supplied is kept: someone deactivated well
			// before the migration keeps their original date.
			if user.DeleteAt == 0 {
				user.DeleteAt = model.GetMillis()
			}
		}
		if savedUser, err = a.ch.srv.userService.CreateUser(rctx, user, users.UserCreateOptions{FromImport: true}); err != nil {
			var appErr *model.AppError
			var invErr *store.ErrInvalidInput
			switch {
			case errors.As(err, &appErr):
				return appErr
			case errors.Is(err, users.AcceptedDomainError):
				return model.NewAppError("importUser", "api.user.create_user.accepted_domain.app_error", nil, "", http.StatusBadRequest).Wrap(err)
			case errors.Is(err, users.UserStoreIsEmptyError):
				return model.NewAppError("importUser", "app.user.store_is_empty.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
			case errors.As(err, &invErr):
				// A shell couldn't be created because the email or username is already taken
				// by a different account on the destination. During a scoped import this is
				// not fatal (see stopOnError), so the collision field decides whether that
				// existing account is a safe place to attribute this user's content.
				if deactivateMissingUsers {
					switch invErr.Field {
					case "username":
						// The collision is on the username itself, so this maps the source
						// username onto the destination account already bearing that name —
						// the account the export's own post records reference. It keeps those
						// posts from being dropped as "user not found" without redirecting
						// them anywhere the export didn't already point. Usernames can still
						// collide by coincidence across instances, so log every remap.
						if existing, getErr := a.Srv().Store().User().GetByUsername(*data.Username); getErr == nil {
							rctx.Logger().Warn(
								"Scoped import: attributing source user's content to the destination account holding the same username — not a verified identity match, review if the two instances don't share username conventions",
								mlog.String("source_username", *data.Username),
								mlog.String("matched_dest_username", existing.Username),
							)
							if report != nil {
								report.Remap.Add(*data.Username, existing.Username)
							}
						}
					case "email":
						// Deliberately NOT remapped. The matched account has a different
						// username (a same-username match would have failed as
						// username_exists), so remapping would route this user's content —
						// DMs and private channels included — to an account the export never
						// referenced, on the strength of a shared email alone. Nothing here
						// can distinguish "same person, renamed" from "different person,
						// recycled address". Leaving the content unresolved is visible in
						// this log and recoverable by re-importing; misattributing it is
						// neither. Resolve the collision on the destination first if the
						// content has to be preserved.
						rctx.Logger().Warn(
							"Scoped import: source user's email already belongs to a differently-named destination account; leaving the source user unresolved rather than attributing their content to it — resolve the collision and re-import if this content matters",
							mlog.String("source_username", *data.Username),
						)
					}
				}
				switch invErr.Field {
				case "email":
					return model.NewAppError("importUser", "app.user.save.email_exists.app_error", nil, "", http.StatusBadRequest).Wrap(err)
				case "username":
					return model.NewAppError("importUser", "app.user.save.username_exists.app_error", nil, "", http.StatusBadRequest).Wrap(err)
				default:
					return model.NewAppError("importUser", "app.user.save.existing.app_error", nil, "", http.StatusBadRequest).Wrap(err)
				}
			default:
				return model.NewAppError("importUser", "app.user.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
		}

		if deactivateMissingUsers {
			a.setImportMarker(rctx, savedUser.Id, report)
		}

		// The shell account now exists, so it's safe to record the unmatched user. Doing
		// this before CreateUser would leave a false created_* entry when a non-fatal
		// email/username collision prevented the shell from being created.
		if pendingUnmatched != nil && report != nil {
			// Reconcile the recorded action with the account's final state. The action was
			// derived from --imported-users, but a delete_at carried over from the source
			// can leave the account deactivated even under --imported-users=active, so log
			// created_inactive whenever the shell ends up deactivated.
			if createDeactivated || savedUser.DeleteAt != 0 {
				pendingUnmatched.Action = imports.UnmatchedUserCreatedInactive
			}
			report.UnmatchedUsers.Add(*pendingUnmatched)
		}

		prefs := model.Preferences{
			{UserId: savedUser.Id, Category: model.PreferenceCategoryTutorialSteps, Name: savedUser.Id, Value: "0"},
			{
				UserId:   savedUser.Id,
				Category: model.PreferenceCategoryDisplaySettings,
				Name:     model.PreferenceNameWysiwygEditor,
				Value:    strconv.FormatBool(*a.Config().ServiceSettings.DefaultMessageEditor == model.DefaultMessageEditorRichText),
			},
		}
		if err := a.Srv().Store().Preference().Save(prefs); err != nil {
			rctx.Logger().Warn("Encountered error saving initial preferences", mlog.Err(err))
		}
	} else {
		var appErr *model.AppError
		if hasUserChanged {
			if savedUser, appErr = a.UpdateUser(rctx, user, false); appErr != nil {
				return appErr
			}
		}
		if hasUserRolesChanged {
			if savedUser, appErr = a.UpdateUserRoles(rctx, user.Id, roles, false); appErr != nil {
				return appErr
			}
		}
		if hasNotifyPropsChanged {
			if appErr = a.updateUserNotifyProps(user.Id, user.NotifyProps); appErr != nil {
				return appErr
			}
			if savedUser, appErr = a.GetUser(rctx, user.Id); appErr != nil {
				return appErr
			}
		}
		// Only update the password of an existing destination account when the
		// import explicitly carried one. Exports never include passwords, so for a
		// user matched to a pre-existing account the password here is an auto-
		// generated value (see the generatePassword branch above); applying it would
		// reset — and lock out — a real destination user who merely shares a
		// username with someone in the export. New accounts still receive their
		// generated password via CreateUser in the user.Id == "" branch above.
		if password != "" && data.Password != nil {
			if appErr = a.UpdatePassword(rctx, user, password); appErr != nil {
				return appErr
			}
		} else {
			if hasUserAuthDataChanged {
				// Revoke sessions issued under the user's current auth
				// binding, and invalidate cached user data, before applying
				// the auth data mutation below via the Store layer directly
				// (bypassing the app-layer helper, UpdateUserAuth, that
				// normally accompanies this mutation). Doing this first
				// keeps the operation retryable: if revocation fails, the
				// mutation never runs, so a retried import still sees
				// hasUserAuthDataChanged and re-attempts revocation instead
				// of silently skipping it because the auth data already
				// matches the target.
				if appErr := a.RevokeAllSessions(rctx, user.Id); appErr != nil {
					return appErr
				}
				a.InvalidateCacheForUser(user.Id)

				if _, nErr := a.Srv().Store().User().UpdateAuthData(user.Id, authService, authData, user.Email, false); nErr != nil {
					var invErr *store.ErrInvalidInput
					switch {
					case errors.As(nErr, &invErr):
						return model.NewAppError("importUser", "app.user.update_auth_data.email_exists.app_error", nil, "", http.StatusBadRequest).Wrap(nErr)
					default:
						return model.NewAppError("importUser", "app.user.update_auth_data.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
					}
				}
			}
		}
		if emailVerified {
			if hasUserEmailVerifiedChanged {
				if err := a.VerifyUserEmail(rctx, user.Id, user.Email); err != nil {
					return err
				}
			}
		}
	}

	if savedUser == nil {
		savedUser = user
	}

	if data.Avatar.ProfileImage != nil {
		appErr := a.importProfileImage(rctx, savedUser.Id, &data.Avatar)
		if appErr != nil {
			return appErr
		}
	}

	// Preferences.
	var preferences model.Preferences

	if data.Theme != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryTheme,
			Name:     "",
			Value:    *data.Theme,
		})
	}

	if data.UseMilitaryTime != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryDisplaySettings,
			Name:     model.PreferenceNameUseMilitaryTime,
			Value:    *data.UseMilitaryTime,
		})
	}

	if data.CollapsePreviews != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryDisplaySettings,
			Name:     model.PreferenceNameCollapseSetting,
			Value:    *data.CollapsePreviews,
		})
	}

	if data.MessageDisplay != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryDisplaySettings,
			Name:     model.PreferenceNameMessageDisplay,
			Value:    *data.MessageDisplay,
		})
	}

	if data.CollapseConsecutive != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryDisplaySettings,
			Name:     model.PreferenceNameCollapseConsecutive,
			Value:    *data.CollapseConsecutive,
		})
	}

	if data.ColorizeUsernames != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryDisplaySettings,
			Name:     model.PreferenceNameColorizeUsernames,
			Value:    *data.ColorizeUsernames,
		})
	}

	if data.ChannelDisplayMode != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryDisplaySettings,
			Name:     model.PreferenceNameChannelDisplayMode,
			Value:    *data.ChannelDisplayMode,
		})
	}

	if data.TutorialStep != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryTutorialSteps,
			Name:     savedUser.Id,
			Value:    *data.TutorialStep,
		})
	}

	if data.UseFormatting != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryAdvancedSettings,
			Name:     "formatting",
			Value:    *data.UseFormatting,
		})
	}

	if data.ShowUnreadSection != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategorySidebarSettings,
			Name:     "show_unread_section",
			Value:    *data.ShowUnreadSection,
		})
	}

	if data.SendOnCtrlEnter != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryAdvancedSettings,
			Name:     "send_on_ctrl_enter",
			Value:    *data.SendOnCtrlEnter,
		})
	}

	if data.CodeBlockCtrlEnter != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryAdvancedSettings,
			Name:     "code_block_ctrl_enter",
			Value:    *data.CodeBlockCtrlEnter,
		})
	}

	if data.ShowJoinLeave != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryAdvancedSettings,
			Name:     "join_leave",
			Value:    *data.ShowJoinLeave,
		})
	}

	if data.ShowUnreadScrollPosition != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryAdvancedSettings,
			Name:     "unread_scroll_position",
			Value:    *data.ShowUnreadScrollPosition,
		})
	}

	if data.SyncDrafts != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryAdvancedSettings,
			Name:     "sync_drafts",
			Value:    *data.SyncDrafts,
		})
	}

	if data.LimitVisibleDmsGms != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategorySidebarSettings,
			Name:     model.PreferenceLimitVisibleDmsGms,
			Value:    *data.LimitVisibleDmsGms,
		})
	}

	if data.NameFormat != nil {
		preferences = append(preferences, model.Preference{
			UserId:   savedUser.Id,
			Category: model.PreferenceCategoryDisplaySettings,
			Name:     model.PreferenceNameNameFormat,
			Value:    *data.NameFormat,
		})
	}

	if data.EmailInterval != nil || savedUser.NotifyProps[model.EmailNotifyProp] == "false" {
		var intervalSeconds string
		if value := savedUser.NotifyProps[model.EmailNotifyProp]; value == "false" {
			intervalSeconds = "0"
		} else {
			switch *data.EmailInterval {
			case model.PreferenceEmailIntervalImmediately:
				intervalSeconds = model.PreferenceEmailIntervalNoBatchingSeconds
			case model.PreferenceEmailIntervalFifteen:
				intervalSeconds = model.PreferenceEmailIntervalFifteenAsSeconds
			case model.PreferenceEmailIntervalHour:
				intervalSeconds = model.PreferenceEmailIntervalHourAsSeconds
			}
		}
		if intervalSeconds != "" {
			preferences = append(preferences, model.Preference{
				UserId:   savedUser.Id,
				Category: model.PreferenceCategoryNotifications,
				Name:     model.PreferenceNameEmailInterval,
				Value:    intervalSeconds,
			})
		}
	}

	if len(preferences) > 0 {
		if err := a.Srv().Store().Preference().Save(preferences); err != nil {
			return model.NewAppError("BulkImport", "app.import.import_user.save_preferences.error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	}

	return a.importUserTeams(rctx, savedUser, *data.Username, data.Teams, deactivateMissingUsers, false, report)
}

func (a *App) importBot(rctx request.CTX, data *imports.BotImportData, dryRun bool, deactivateMissingUsers bool, report *imports.ImportReport) *model.AppError {
	var fields []mlog.Field
	if data != nil && data.Username != nil {
		fields = append(fields, mlog.String("user_name", *data.Username))
	}
	rctx.Logger().Info("Validating bot", fields...)

	if err := imports.ValidateBotImportData(data); err != nil {
		return err
	}

	// If this is a Dry Run, do not continue any further.
	if dryRun {
		return nil
	}

	rctx.Logger().Info("Importing bot", fields...)

	// We want to avoid database writes if nothing has changed.
	hasBotChanged := false

	var bot *model.Bot
	var nErr error
	bot, nErr = a.Srv().Store().Bot().GetByUsername(*data.Username)
	if nErr != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](nErr); !ok {
			return model.NewAppError("importBot", "app.import.import_bot.lookup_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
		}
		bot = &model.Bot{}
		hasBotChanged = true
	} else if deactivateMissingUsers && a.hasImportMarker(rctx, bot.UserId, report) {
		rctx.Logger().Info("Scoped import: continuing setup of a bot an earlier attempt at this import created",
			mlog.String("bot_username", *data.Username))
	} else if deactivateMissingUsers {
		// As with users, a username is not an identity across instances, so in a
		// scoped import an existing bot is used for attribution only.
		rctx.Logger().Warn(
			"Scoped import: source bot matched an existing destination bot by username only; leaving the destination bot unchanged",
			mlog.String("bot_username", *data.Username),
		)
		if report != nil {
			report.UnmatchedUsers.Add(imports.UnmatchedUser{
				Username: *data.Username,
				Reason:   "bot_username_matched_existing",
				Action:   imports.UnmatchedUserLinkedExisting,
			})
		}
		return nil
	}

	bot.Username = *data.Username

	if data.Description != nil && bot.Description != *data.Description {
		bot.Description = *data.Description
		hasBotChanged = true
	}

	if data.DisplayName != nil && bot.DisplayName != *data.DisplayName {
		bot.DisplayName = *data.DisplayName
		hasBotChanged = true
	}

	var owner *model.User
	if data.Owner != nil {
		owner, nErr = a.Srv().Store().User().GetByUsername(*data.Owner)
		if nErr != nil {
			var nfErr *store.ErrNotFound
			switch {
			case errors.As(nErr, &nfErr):
				// Kept verbatim: the owner is either a plugin id or a user id whose account is gone.
				rctx.Logger().Warn("Bot owner did not resolve to a user during import; keeping the value as the owner id",
					mlog.String("bot_username", *data.Username),
					mlog.String("owner", *data.Owner),
				)
				bot.OwnerId = *data.Owner
			default:
				return model.NewAppError("importBot", "app.import.import_bot.owner_could_not_found.error", map[string]any{"Owner": *data.Owner}, "", http.StatusInternalServerError).Wrap(nErr)
			}
		} else {
			bot.OwnerId = owner.Id
		}
	}

	var savedBot *model.Bot
	if bot.UserId == "" {
		var appErr *model.AppError
		if savedBot, appErr = a.CreateBot(rctx, bot); appErr != nil {
			// CreateBot failed — check if it's because the user already exists.
			// CreateBot wraps store.ErrInvalidInput inside a *model.AppError when
			// the username is taken, so we unwrap via errors.As to detect this case.
			// This can happen when a user with this username was created (e.g. by a
			// previous partial import) but has no bot record yet.
			if invErr, ok := errors.AsType[*store.ErrInvalidInput](appErr); !ok || invErr.Field != "username" {
				return appErr
			}

			if deactivateMissingUsers {
				// The username belongs to a destination account that isn't a bot, so
				// nothing confirms it's the account the export refers to. Never convert
				// it; the export's content still resolves to it by username.
				rctx.Logger().Warn(
					"Scoped import: source bot's username belongs to an existing destination user; not converting that account into a bot",
					mlog.String("bot_username", *data.Username),
				)
				if report != nil {
					report.UnmatchedUsers.Add(imports.UnmatchedUser{
						Username: *data.Username,
						Reason:   "bot_username_matched_user",
						Action:   imports.UnmatchedUserLinkedExisting,
					})
				}
				return nil
			}

			rctx.Logger().Info("CreateBot failed with username conflict during import, recovering by linking existing user",
				mlog.String("bot_username", *data.Username))

			// The user already exists; look it up and create only the bot record.
			existingUser, userErr := a.Srv().Store().User().GetByUsername(*data.Username)
			if userErr != nil {
				return model.NewAppError("importBot", "app.import.import_bot.user_not_found.error", nil, "", http.StatusInternalServerError).Wrap(userErr)
			}
			bot.UserId = existingUser.Id

			rctx.Logger().Info("Found existing user for bot import recovery",
				mlog.String("bot_username", *data.Username),
				mlog.String("user_id", existingUser.Id))

			// The existing user account is about to be linked to a bot
			// record directly via the Store layer, bypassing the app-layer
			// helpers that normally accompany this mutation. Revoke any
			// sessions issued before this change and invalidate cached user
			// data BEFORE that link is created (mirroring ConvertUserToBot,
			// but reordered): if revocation fails, the bot record below is
			// never created, so a retried import still hits this recovery
			// branch and re-attempts revocation instead of silently
			// skipping it because the bot record already exists.
			if err := a.RevokeAllSessions(rctx, existingUser.Id); err != nil {
				return err
			}
			a.InvalidateCacheForUser(existingUser.Id)

			var saveErr error
			savedBot, saveErr = a.Srv().Store().Bot().Save(bot)
			if saveErr != nil {
				// Bot().Save failed — this can happen if the bot record was
				// concurrently created between the GetByUsername check at the
				// top of this function and now (race condition). Fall back to
				// updating the existing record.
				rctx.Logger().Warn("Bot record save failed during import recovery, attempting update",
					mlog.String("user_id", bot.UserId),
					mlog.Err(saveErr))
				var updateErr error
				savedBot, updateErr = a.Srv().Store().Bot().Update(bot)
				if updateErr != nil {
					return model.NewAppError("importBot", "app.bot.update.internal_error", nil, "", http.StatusInternalServerError).Wrap(updateErr)
				}
			}
		} else if deactivateMissingUsers {
			a.setImportMarker(rctx, savedBot.UserId, report)
		}
	} else if hasBotChanged {
		var err error
		if savedBot, err = a.Srv().Store().Bot().Update(bot); err != nil {
			return model.NewAppError("importBot", "app.bot.update.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	}

	if savedBot == nil {
		savedBot = bot
	}

	// DisplayName is stored as Users.FirstName, not in the Bots table,
	// so Bot().Update() alone doesn't persist it. Update the user record
	// if the DisplayName has diverged.
	if data.DisplayName != nil && savedBot.UserId != "" {
		botUser, userErr := a.Srv().Store().User().Get(rctx, savedBot.UserId)
		if userErr != nil {
			rctx.Logger().Warn("Failed to fetch bot user for DisplayName update",
				mlog.String("user_id", savedBot.UserId),
				mlog.Err(userErr))
		} else if botUser.FirstName != *data.DisplayName {
			botUser.FirstName = *data.DisplayName
			if _, appErr := a.UpdateUser(rctx, botUser, false); appErr != nil {
				return appErr
			}
		}
	}

	if data.Avatar.ProfileImage != nil {
		appErr := a.importProfileImage(rctx, savedBot.UserId, &data.Avatar)
		if appErr != nil {
			return appErr
		}
	}

	return nil
}

func (a *App) importProfileImage(rctx request.CTX, userID string, data *imports.Avatar) *model.AppError {
	var file io.ReadSeeker
	var err error
	if data.ProfileImageData != nil {
		// *zip.File does not support Seek, and we need a seeker to reset the cursor position after checking the picture dimension
		var f io.ReadCloser
		f, err = data.ProfileImageData.Open()
		if err != nil {
			return model.NewAppError("importProfileImage", "app.import.profile_image.open.app_error", map[string]any{"FileName": data.ProfileImageData.Name}, "", http.StatusInternalServerError).Wrap(err)
		}

		defer func() {
			if closeErr := f.Close(); closeErr != nil {
				rctx.Logger().Warn("Unable to close profile image data.", mlog.String("filename", data.ProfileImageData.Name), mlog.Err(closeErr))
			}
		}()

		limitedReader := io.LimitReader(f, *a.Config().FileSettings.MaxFileSize)
		var b []byte
		b, err = io.ReadAll(limitedReader)
		if err != nil {
			return model.NewAppError("importProfileImage", "app.import.profile_image.read_data.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		file = bytes.NewReader(b)
	} else {
		path := *data.ProfileImage
		file, err = os.Open(path)
		if err != nil {
			return model.NewAppError("importProfileImage", "app.import.profile_image.open.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}

		defer func() {
			if closeErr := file.(*os.File).Close(); closeErr != nil {
				rctx.Logger().Warn("Unable to close profile image file.", mlog.String("filepath", path), mlog.Err(closeErr))
			}
		}()
	}

	if file != nil {
		if err := checkImageLimits(file, *a.Config().FileSettings.MaxImageResolution); err != nil {
			return model.NewAppError("SetProfileImage", "api.user.upload_profile_user.check_image_limits.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		if appErr := a.SetProfileImageFromFile(rctx, userID, file); appErr != nil {
			return appErr
		}
	}

	return nil
}

// importUserTeams adds the user to the given teams and their channels. When
// unverifiedMatch is set, user is an existing account matched only by username
// during a scoped import: new memberships are created with default roles so the
// user's content can be attributed, but the export's roles and preferences are
// not applied and existing memberships are left untouched.
func (a *App) importUserTeams(rctx request.CTX, user *model.User, sourceUsername string, data *[]imports.UserTeamImportData, deactivateMissingUsers bool, unverifiedMatch bool, report *imports.ImportReport) *model.AppError {
	if data == nil {
		return nil
	}

	teamNames := []string{}
	for _, tdata := range *data {
		teamNames = append(teamNames, *tdata.Name)
	}
	allTeams, appErr := a.getTeamsByNames(teamNames, deactivateMissingUsers, report)
	if appErr != nil {
		return appErr
	}

	var (
		teamThemePreferencesByID = map[string]model.Preferences{}
		channels                 = map[string][]imports.UserChannelImportData{}
		teamsByID                = map[string]*model.Team{}
		teamMemberByTeamID       = map[string]*model.TeamMember{}
		newTeamMembers           = []*model.TeamMember{}
		oldTeamMembers           = []*model.TeamMember{}
		rolesByTeamID            = map[string]string{}
		isGuestByTeamID          = map[string]bool{}
		isUserByTeamId           = map[string]bool{}
		isAdminByTeamID          = map[string]bool{}
		joinedTeamIDs            = []string{}
	)

	existingMemberships, nErr := a.Srv().Store().Team().GetTeamsForUser(rctx, user.Id, "", true)
	if nErr != nil {
		return model.NewAppError("importUserTeams", "app.team.get_members.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
	}
	existingMembershipsByTeamId := map[string]*model.TeamMember{}
	for _, teamMembership := range existingMemberships {
		existingMembershipsByTeamId[teamMembership.TeamId] = teamMembership
	}
	for _, tdata := range *data {
		team, ok := allTeams[strings.ToLower(*tdata.Name)]
		if !ok {
			if deactivateMissingUsers {
				// Scoped import: a team referenced by this membership does not exist
				// on the destination (e.g. deleted or renamed between runs). Skip the
				// membership and continue, mirroring how channel memberships for a
				// missing channel are skipped, rather than aborting the whole import.
				rctx.Logger().Warn("Skipping team membership for a team not found on destination during scoped import",
					mlog.String("team", *tdata.Name), mlog.String("user", sourceUsername))
				// Use the source username (as it appears in the export), not user.Username:
				// an SSO user matched by auth_data may have a different username on the
				// destination, and the report keys every row by the source username.
				report.UnmatchedUsers.Add(imports.UnmatchedUser{
					Username: sourceUsername,
					Team:     *tdata.Name,
					Reason:   "team_not_found",
					Action:   imports.UnmatchedUserMembershipSkipped,
				})
				continue
			}
			return model.NewAppError("BulkImport", "app.import.import_user_teams.team_not_found.error", nil, "", http.StatusInternalServerError)
		}

		if existing, ok := existingMembershipsByTeamId[team.Id]; unverifiedMatch && ok && existing.DeleteAt > 0 {
			rctx.Logger().Warn("Scoped import: not restoring a removed team membership of a destination account matched only by username",
				mlog.String("team", team.Name), mlog.String("user", sourceUsername))
			continue
		}

		// Team-specific theme Preferences.
		if tdata.Theme != nil && !unverifiedMatch {
			teamThemePreferencesByID[team.Id] = append(teamThemePreferencesByID[team.Id], model.Preference{
				UserId:   user.Id,
				Category: model.PreferenceCategoryTheme,
				Name:     team.Id,
				Value:    *tdata.Theme,
			})
		}

		isGuestByTeamID[team.Id] = false
		isUserByTeamId[team.Id] = true
		isAdminByTeamID[team.Id] = false

		if tdata.Roles == nil || unverifiedMatch {
			isUserByTeamId[team.Id] = true
		} else {
			rawRoles := *tdata.Roles
			explicitRoles := []string{}
			for role := range strings.FieldsSeq(rawRoles) {
				if role == model.TeamGuestRoleId {
					isGuestByTeamID[team.Id] = true
					isUserByTeamId[team.Id] = false
				} else if role == model.TeamUserRoleId {
					isUserByTeamId[team.Id] = true
				} else if role == model.TeamAdminRoleId {
					isAdminByTeamID[team.Id] = true
				} else {
					explicitRoles = append(explicitRoles, role)
				}
			}
			rolesByTeamID[team.Id] = strings.Join(explicitRoles, " ")
		}

		member := &model.TeamMember{
			TeamId:      team.Id,
			UserId:      user.Id,
			SchemeGuest: user.IsGuest(),
			SchemeUser:  !user.IsGuest(),
			SchemeAdmin: team.Email == user.Email && !user.IsGuest(),
			CreateAt:    model.GetMillis(),
		}
		if !user.IsGuest() {
			var userShouldBeAdmin bool
			userShouldBeAdmin, appErr = a.UserIsInAdminRoleGroup(user.Id, team.Id, model.GroupSyncableTypeTeam)
			if appErr != nil {
				return appErr
			}
			member.SchemeAdmin = member.SchemeAdmin || userShouldBeAdmin
		}

		if tdata.Channels != nil {
			channels[team.Id] = append(channels[team.Id], *tdata.Channels...)
		}
		if !user.IsGuest() {
			channels[team.Id] = append(channels[team.Id], imports.UserChannelImportData{Name: model.NewPointer(model.DefaultChannelName)})
		}

		teamsByID[team.Id] = team
		teamMemberByTeamID[team.Id] = member
		if existing, ok := existingMembershipsByTeamId[team.Id]; !ok {
			newTeamMembers = append(newTeamMembers, member)
			joinedTeamIDs = append(joinedTeamIDs, team.Id)
		} else if !unverifiedMatch {
			oldTeamMembers = append(oldTeamMembers, member)
			if existing.DeleteAt > 0 {
				joinedTeamIDs = append(joinedTeamIDs, team.Id)
			}
		}
	}

	oldMembers, nErr := a.Srv().Store().Team().UpdateMultipleMembers(oldTeamMembers)
	if nErr != nil {
		switch {
		case errors.As(nErr, &appErr):
			return appErr
		default:
			return model.NewAppError("importUserTeams", "app.team.save_member.save.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
		}
	}

	newMembers := []*model.TeamMember{}
	if len(newTeamMembers) > 0 {
		var nErr error
		// MaxUsersPerTeam is not enforced here: concurrent import workers can't
		// enforce it consistently, and hitting it would abort the import partway.
		// checkTeamMemberLimits reports an oversized import before anything is written.
		newMembers, nErr = a.Srv().Store().Team().SaveMultipleMembers(newTeamMembers, 0)
		if nErr != nil {
			var conflictErr *store.ErrConflict
			switch {
			case errors.As(nErr, &appErr): // in case we haven't converted to plain error.
				return appErr
			case errors.As(nErr, &conflictErr):
				return model.NewAppError("BulkImport", "app.import.import_user_teams.save_members.conflict.app_error", nil, "", http.StatusBadRequest).Wrap(nErr)
			default: // last fallback in case it doesn't map to an existing app error.
				return model.NewAppError("BulkImport", "app.import.import_user_teams.save_members.error", nil, "", http.StatusInternalServerError).Wrap(nErr)
			}
		}
	}
	a.warnIfTeamsOverMemberLimit(rctx, joinedTeamIDs, teamsByID)

	// New members of an unverified match keep the default scheme roles they were
	// saved with.
	if !unverifiedMatch {
		for _, member := range append(newMembers, oldMembers...) {
			if member.ExplicitRoles != rolesByTeamID[member.TeamId] {
				// Bulk import uses internal function to support two-phase role updates.
				if _, appErr = a.updateTeamMemberRolesInternal(rctx, member.TeamId, user.Id, rolesByTeamID[member.TeamId], true); appErr != nil {
					return appErr
				}
			}

			if _, appErr := a.UpdateTeamMemberSchemeRoles(rctx, member.TeamId, user.Id, isGuestByTeamID[member.TeamId], isUserByTeamId[member.TeamId], member.SchemeAdmin || isAdminByTeamID[member.TeamId]); appErr != nil {
				rctx.Logger().Warn("Error updating team member scheme roles", mlog.String("team_id", member.TeamId), mlog.String("user_id", user.Id), mlog.Err(appErr))
			}
		}
	} else if len(newMembers) > 0 {
		a.ClearSessionCacheForUser(user.Id)
	}

	for _, team := range allTeams {
		if len(teamThemePreferencesByID[team.Id]) > 0 {
			pref := teamThemePreferencesByID[team.Id]
			if err := a.Srv().Store().Preference().Save(pref); err != nil {
				return model.NewAppError("BulkImport", "app.import.import_user_teams.save_preferences.error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
		}
		channelsToImport := channels[team.Id]
		if err := a.importUserChannels(rctx, user, sourceUsername, team, &channelsToImport, deactivateMissingUsers, unverifiedMatch, report); err != nil {
			return err
		}
	}

	return nil
}

func (a *App) warnIfTeamsOverMemberLimit(rctx request.CTX, joinedTeamIDs []string, teamsByID map[string]*model.Team) {
	maxUsersPerTeam := *a.Config().TeamSettings.MaxUsersPerTeam
	if maxUsersPerTeam <= 0 {
		return
	}
	for _, teamID := range joinedTeamIDs {
		count, err := a.Srv().Store().Team().GetActiveMemberCount(teamID, nil)
		if err != nil {
			rctx.Logger().Warn("Failed to count team members after importing a team membership", mlog.String("team_id", teamID), mlog.Err(err))
			continue
		}
		if count > int64(maxUsersPerTeam) {
			rctx.Logger().Warn("Imported team membership takes the team past TeamSettings.MaxUsersPerTeam",
				mlog.String("team", teamsByID[teamID].Name),
				mlog.Int("max_users_per_team", maxUsersPerTeam),
				mlog.Int("member_count", count))
		}
	}
}

// importUserChannels adds the user to the given channels of team. See
// importUserTeams for the meaning of unverifiedMatch.
func (a *App) importUserChannels(rctx request.CTX, user *model.User, sourceUsername string, team *model.Team, data *[]imports.UserChannelImportData, deactivateMissingUsers bool, unverifiedMatch bool, report *imports.ImportReport) *model.AppError {
	if data == nil {
		return nil
	}

	channelNames := []string{}
	for _, tdata := range *data {
		channelNames = append(channelNames, *tdata.Name)
	}
	allChannels, err := a.getChannelsByNames(channelNames, team.Id)
	if err != nil {
		return err
	}

	var (
		channelsByID             = map[string]*model.Channel{}
		channelMemberByChannelID = map[string]*model.ChannelMember{}
		newChannelMembers        = []*model.ChannelMember{}
		oldChannelMembers        = []*model.ChannelMember{}
		rolesByChannelId         = map[string]string{}
		channelPreferencesByID   = map[string]model.Preferences{}
		isGuestByChannelId       = map[string]bool{}
		isUserByChannelId        = map[string]bool{}
		isAdminByChannelId       = map[string]bool{}
		restrictionByChannelId   = map[string]string{}
	)

	existingMemberships, nErr := a.Srv().Store().Channel().GetMembersForUser(team.Id, user.Id)
	if nErr != nil {
		return model.NewAppError("importUserChannels", "app.channel.get_members.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
	}
	existingMembershipsByChannelId := map[string]model.ChannelMember{}
	for _, channelMembership := range existingMemberships {
		existingMembershipsByChannelId[channelMembership.ChannelId] = channelMembership
	}
	for _, cdata := range *data {
		channel, ok := allChannels[strings.ToLower(*cdata.Name)]
		if !ok {
			if deactivateMissingUsers {
				// Scoped import: a channel referenced by this membership does not exist
				// on the destination (e.g. deleted or renamed between runs). Skip the
				// membership and continue, mirroring how posts for a missing channel are
				// skipped, rather than aborting the whole import.
				rctx.Logger().Warn("Skipping channel membership for a channel not found on destination during scoped import",
					mlog.String("channel", *cdata.Name), mlog.String("user", sourceUsername))
				// Use the source username (as it appears in the export), not user.Username:
				// an SSO user matched by auth_data may have a different username on the
				// destination, and the report keys every row by the source username.
				report.UnmatchedUsers.Add(imports.UnmatchedUser{
					Username: sourceUsername,
					Team:     team.Name,
					Channel:  *cdata.Name,
					Reason:   "channel_not_found",
					Action:   imports.UnmatchedUserMembershipSkipped,
				})
				continue
			}
			return model.NewAppError("BulkImport", "app.import.import_user_channels.channel_not_found.error", nil, "", http.StatusInternalServerError)
		}
		if _, ok = channelsByID[channel.Id]; ok && *cdata.Name == model.DefaultChannelName {
			// town-square membership was in the import and added by the importer (skip the added by the importer)
			continue
		}

		isGuestByChannelId[channel.Id] = false
		isUserByChannelId[channel.Id] = true
		isAdminByChannelId[channel.Id] = false
		restrictionByChannelId[channel.Id] = model.ChannelMemberRestrictionNone

		if unverifiedMatch {
			if _, ok := existingMembershipsByChannelId[channel.Id]; ok {
				channelsByID[channel.Id] = channel
				continue
			}
			cdata = imports.UserChannelImportData{Name: cdata.Name}
			if user.IsGuest() {
				restrictionByChannelId[channel.Id] = channel.DefaultGuestRestriction
			} else {
				restrictionByChannelId[channel.Id] = channel.DefaultUserRestriction
			}
		}

		if cdata.Roles != nil {
			rawRoles := *cdata.Roles
			explicitRoles := []string{}
			for role := range strings.FieldsSeq(rawRoles) {
				if role == model.ChannelGuestRoleId {
					isGuestByChannelId[channel.Id] = true
					isUserByChannelId[channel.Id] = false
				} else if role == model.ChannelUserRoleId {
					isUserByChannelId[channel.Id] = true
				} else if role == model.ChannelAdminRoleId {
					isAdminByChannelId[channel.Id] = true
				} else if restriction, ok := restrictionForChannelRole(role); ok {
					restrictionByChannelId[channel.Id] = restriction
				} else {
					explicitRoles = append(explicitRoles, role)
				}
			}
			rolesByChannelId[channel.Id] = strings.Join(explicitRoles, " ")
		}

		if cdata.Favorite != nil && *cdata.Favorite {
			channelPreferencesByID[channel.Id] = append(channelPreferencesByID[channel.Id], model.Preference{
				UserId:   user.Id,
				Category: model.PreferenceCategoryFavoriteChannel,
				Name:     channel.Id,
				Value:    "true",
			})
		}

		member := &model.ChannelMember{
			ChannelId:   channel.Id,
			UserId:      user.Id,
			NotifyProps: model.GetDefaultChannelNotifyProps(),
			SchemeGuest: user.IsGuest(),
			SchemeUser:  !user.IsGuest(),
			SchemeAdmin: false,
		}
		if !isAdminByChannelId[channel.Id] {
			member.SchemeRestriction = restrictionByChannelId[channel.Id]
		}
		if !user.IsGuest() {
			var userShouldBeAdmin bool
			userShouldBeAdmin, err = a.UserIsInAdminRoleGroup(user.Id, team.Id, model.GroupSyncableTypeTeam)
			if err != nil {
				return err
			}
			member.SchemeAdmin = userShouldBeAdmin
			if userShouldBeAdmin {
				member.SchemeRestriction = model.ChannelMemberRestrictionNone
			}
		}

		if cdata.MentionCount != nil && cdata.MentionCountRoot != nil {
			member.MentionCount = *cdata.MentionCount
			member.MentionCountRoot = *cdata.MentionCountRoot
		}
		if cdata.UrgentMentionCount != nil {
			member.UrgentMentionCount = *cdata.UrgentMentionCount
		}
		if cdata.MsgCount != nil && cdata.MsgCountRoot != nil {
			member.MsgCount = *cdata.MsgCount
			member.MsgCountRoot = *cdata.MsgCountRoot
		}
		if cdata.LastViewedAt != nil {
			member.LastViewedAt = *cdata.LastViewedAt
		}

		if cdata.NotifyProps != nil {
			if cdata.NotifyProps.Desktop != nil {
				member.NotifyProps[model.DesktopNotifyProp] = *cdata.NotifyProps.Desktop
			}

			if cdata.NotifyProps.Mobile != nil {
				member.NotifyProps[model.PushNotifyProp] = *cdata.NotifyProps.Mobile
			}

			if cdata.NotifyProps.MarkUnread != nil {
				member.NotifyProps[model.MarkUnreadNotifyProp] = *cdata.NotifyProps.MarkUnread
			}
		}

		channelsByID[channel.Id] = channel
		channelMemberByChannelID[channel.Id] = member
		if _, ok := existingMembershipsByChannelId[channel.Id]; !ok {
			newChannelMembers = append(newChannelMembers, member)
		} else {
			oldChannelMembers = append(oldChannelMembers, member)
		}
	}

	// UpdateMultipleMembers and SaveMultipleMembers do not invalidate the aggregate
	// membership cache that authorization reads, so drop it on every exit once rows are written.
	membersWritten := false
	defer func() {
		if membersWritten {
			a.Srv().Platform().InvalidateChannelCacheForUser(user.Id)
		}
	}()

	oldMembers, nErr := a.Srv().Store().Channel().UpdateMultipleMembers(oldChannelMembers)
	if nErr != nil {
		var nfErr *store.ErrNotFound
		var appErr *model.AppError
		switch {
		case errors.As(nErr, &appErr):
			return appErr
		case errors.As(nErr, &nfErr):
			return model.NewAppError("importUserChannels", MissingChannelMemberError, nil, "", http.StatusNotFound).Wrap(nErr)
		default:
			return model.NewAppError("importUserChannels", "app.channel.get_member.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
		}
	}

	membersWritten = len(oldMembers) > 0

	newMembers := []*model.ChannelMember{}
	if len(newChannelMembers) > 0 {
		newMembers, nErr = a.Srv().Store().Channel().SaveMultipleMembers(newChannelMembers)
		if nErr != nil {
			var cErr *store.ErrConflict
			var appErr *model.AppError
			switch {
			case errors.As(nErr, &cErr):
				switch cErr.Resource {
				case "ChannelMembers":
					return model.NewAppError("importUserChannels", "app.channel.save_member.exists.app_error", nil, "", http.StatusBadRequest).Wrap(nErr)
				}
			case errors.As(nErr, &appErr):
				return appErr
			default:
				return model.NewAppError("importUserChannels", "app.channel.create_direct_channel.internal_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
			}
		}
		membersWritten = membersWritten || len(newMembers) > 0
	}

	// New members of an unverified match keep the default scheme roles they were
	// saved with.
	if !unverifiedMatch {
		for _, member := range append(newMembers, oldMembers...) {
			if member.ExplicitRoles != rolesByChannelId[member.ChannelId] {
				// Bulk import uses internal function to support two-phase role updates.
				// The write resets the restriction to what the roles name, so name it here too
				// rather than rely on the scheme role update below to restore it.
				roles := rolesByChannelId[member.ChannelId]
				if restrictionRole, ok := channelRoleForRestriction(restrictionByChannelId[member.ChannelId]); ok && !isAdminByChannelId[member.ChannelId] {
					roles = strings.TrimSpace(roles + " " + restrictionRole)
				}
				if _, _, err = a.updateChannelMemberRolesInternal(rctx, member.ChannelId, user.Id, roles, true); err != nil {
					return err
				}
			}

			restriction := restrictionByChannelId[member.ChannelId]
			schemeRoles := &model.SchemeRoles{
				SchemeGuest:       isGuestByChannelId[member.ChannelId],
				SchemeUser:        isUserByChannelId[member.ChannelId],
				SchemeAdmin:       isAdminByChannelId[member.ChannelId],
				SchemeRestriction: &restriction,
			}
			// An export from a server with the ReadOnlyChannelMembers feature flag on must import with it off.
			if _, _, schemeRolesErr := a.updateChannelMemberSchemeRolesInternal(rctx, member.ChannelId, user.Id, schemeRoles, true); schemeRolesErr != nil {
				rctx.Logger().Warn("Error updating channel member scheme roles", mlog.String("channel_id", member.ChannelId), mlog.String("user_id", user.Id), mlog.Err(schemeRolesErr))
			}
		}
	}

	for _, channel := range allChannels {
		if len(channelPreferencesByID[channel.Id]) > 0 {
			pref := channelPreferencesByID[channel.Id]
			if err := a.Srv().Store().Preference().Save(pref); err != nil {
				return model.NewAppError("BulkImport", "app.import.import_user_channels.save_preferences.error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
		}
	}

	return nil
}

func (a *App) importReaction(rctx request.CTX, data *imports.ReactionImportData, post *model.Post, deactivateMissingUsers bool, report *imports.ImportReport) *model.AppError {
	if err := imports.ValidateReactionImportData(data, post.CreateAt); err != nil {
		return err
	}

	var user *model.User
	var nErr error
	if user, nErr = a.Srv().Store().User().GetByUsername(*data.User); nErr != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](nErr); !ok {
			return model.NewAppError("importReaction", "app.user.get_by_username.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
		}
		if report != nil {
			if destUsername, ok := report.Remap.Lookup(*data.User); ok {
				user, nErr = a.Srv().Store().User().GetByUsername(destUsername)
				if nErr != nil {
					if _, ok := errors.AsType[*store.ErrNotFound](nErr); !ok {
						return model.NewAppError("importReaction", "app.user.get_by_username.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
					}
				}
			}
		}
	}
	if nErr != nil {
		if deactivateMissingUsers || imports.IsRemoteUsername(*data.User) {
			rctx.Logger().Warn("Skipping reaction from user not found on destination during scoped import", mlog.String("username", *data.User))
			return nil
		}
		return model.NewAppError("BulkImport", "app.import.import_post.user_not_found.error", map[string]any{"Username": data.User}, "", http.StatusBadRequest).Wrap(nErr)
	}

	reaction := &model.Reaction{
		UserId:    user.Id,
		PostId:    post.Id,
		EmojiName: *data.EmojiName,
		CreateAt:  *data.CreateAt,
	}
	if _, nErr = a.Srv().Store().Reaction().Save(reaction); nErr != nil {
		var appErr *model.AppError
		switch {
		case errors.As(nErr, &appErr):
			return appErr
		default:
			return model.NewAppError("importReaction", "app.reaction.save.save.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
		}
	}

	return nil
}

func (a *App) importPostPriority(post *model.Post, priority *model.PostPriority, acknowledgements *[]imports.PostAcknowledgementImportData, users map[string]*model.User) error {
	if priority == nil {
		return nil
	}

	postPriority := *priority
	postPriority.PostId = post.Id
	postPriority.ChannelId = post.ChannelId
	if _, err := a.Srv().Store().PostPriority().Save(&postPriority); err != nil {
		return model.NewAppError("importPostPriority", "app.import.import_post.save_priority.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	// Imported posts are historical, so reminders must not restart for them.
	if model.SafeDereference(postPriority.PersistentNotifications) {
		if err := a.Srv().Store().PostPersistentNotification().Delete([]string{post.Id}); err != nil {
			return model.NewAppError("importPostPriority", "app.post_priority.delete_persistent_notification_post.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	}

	var acks []*model.PostAcknowledgement
	for _, ack := range model.SafeDereference(acknowledgements) {
		user := users[strings.ToLower(*ack.User)]
		if user == nil {
			continue
		}
		acks = append(acks, &model.PostAcknowledgement{
			UserId:         user.Id,
			PostId:         post.Id,
			ChannelId:      post.ChannelId,
			AcknowledgedAt: *ack.AcknowledgedAt,
		})
	}
	if _, err := a.Srv().Store().PostAcknowledgement().BatchSave(acks); err != nil {
		return model.NewAppError("importPostPriority", "app.acknowledgement.batch_save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return nil
}

func (a *App) importReplies(rctx request.CTX, data []imports.ReplyImportData, post *model.Post, teamID string, extractContent bool, deactivateMissingUsers bool, report *imports.ImportReport) *model.AppError {
	var err *model.AppError
	usernames := []string{}
	for _, replyData := range data {
		if err = imports.ValidateReplyImportData(&replyData, post.CreateAt, a.MaxPostSize()); err != nil {
			return err
		}
		usernames = append(usernames, *replyData.User)
		if replyData.FlaggedBy != nil {
			usernames = append(usernames, *replyData.FlaggedBy...)
		}
	}

	users, err := a.getUsersByUsernames(usernames, deactivateMissingUsers, report)
	if err != nil {
		return err
	}

	type postAndReactions struct {
		post      *model.Post
		reactions *[]imports.ReactionImportData
	}

	var (
		postsWithData         = []postAndData{}
		postsForCreateList    = []*model.Post{}
		postsForOverwriteList = []*model.Post{}
		reactionsForCreateMap = make(map[string]postAndReactions)
		interimReactionsMap   = map[int64]*[]imports.ReactionImportData{}
	)

	for _, replyData := range data {
		user := users[strings.ToLower(*replyData.User)]

		if user == nil {
			rctx.Logger().Warn("Skipping reply from user not found on destination during scoped import", mlog.String("username", *replyData.User))
			continue
		}

		// A reply may not predate its parent. Clamp the effective CreateAt up to the
		// parent's, and use that same value for the existence lookup below — the reply
		// is stored under the clamped value, so a re-import/resume must look it up by
		// the clamped value too or it will fail to find the existing row and insert a
		// duplicate.
		effectiveCreateAt := *replyData.CreateAt
		if effectiveCreateAt < post.CreateAt {
			rctx.Logger().Warn("Reply CreateAt is before parent post CreateAt, setting it to parent post CreateAt", mlog.Int("reply_create_at", *replyData.CreateAt), mlog.Int("parent_create_at", post.CreateAt))
			effectiveCreateAt = post.CreateAt
		}

		// Check if this post already exists.
		replies, nErr := a.Srv().Store().Post().GetPostsCreatedAt(post.ChannelId, effectiveCreateAt)
		if nErr != nil {
			return model.NewAppError("importReplies", "app.post.get_posts_created_at.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
		}

		var reply *model.Post
		for _, r := range replies {
			if r.Message == *replyData.Message && r.RootId == post.Id {
				reply = r
				break
			}
		}

		if reply == nil {
			reply = &model.Post{}
		}
		reply.UserId = user.Id
		reply.ChannelId = post.ChannelId
		reply.RootId = post.Id
		reply.Message = *replyData.Message
		reply.CreateAt = effectiveCreateAt
		if replyData.Props != nil {
			reply.Props = *replyData.Props
		}
		if replyData.Type != nil {
			reply.Type = *replyData.Type
		}
		if replyData.EditAt != nil {
			reply.EditAt = *replyData.EditAt
		}
		if replyData.IsPinned != nil {
			reply.IsPinned = *replyData.IsPinned
		}

		fileIDs := a.uploadAttachments(rctx, replyData.Attachments, reply, teamID, extractContent)
		for _, fileID := range reply.FileIds {
			if _, ok := fileIDs[fileID]; !ok {
				if err := a.Srv().Store().FileInfo().PermanentDelete(rctx, fileID); err != nil {
					rctx.Logger().Warn("Error while permanently deleting file info", mlog.String("file_id", fileID), mlog.Err(err))
				}
			}
		}
		reply.FileIds = make([]string, 0)
		for fileID := range fileIDs {
			reply.FileIds = append(reply.FileIds, fileID)
		}

		if reply.Id == "" {
			postsForCreateList = append(postsForCreateList, reply)
			if replyData.Reactions != nil && len(*replyData.Reactions) > 0 {
				// although createAt is not unique, I think it is safe to
				// assume that it could be near-unique especially for the same thread.
				// If this assumption fails, the last reactions would be used for the
				// posts that share same createAt value.
				interimReactionsMap[reply.CreateAt] = replyData.Reactions
			}
		} else {
			postsForOverwriteList = append(postsForOverwriteList, reply)
			if replyData.Reactions != nil && len(*replyData.Reactions) > 0 {
				reactionsForCreateMap[reply.Id] = postAndReactions{post: reply, reactions: replyData.Reactions}
			}
		}
		postsWithData = append(postsWithData, postAndData{post: reply, replyData: &replyData})
	}

	if len(postsForCreateList) > 0 {
		postsCreated, _, err := a.Srv().Store().Post().SaveMultiple(rctx, postsForCreateList)
		if err != nil {
			var appErr *model.AppError
			var invErr *store.ErrInvalidInput
			switch {
			case errors.As(err, &appErr):
				return appErr
			case errors.As(err, &invErr):
				return model.NewAppError("importReplies", "app.post.save.existing.app_error", nil, "", http.StatusBadRequest).Wrap(err)
			default:
				return model.NewAppError("importReplies", "app.post.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
		}
		for _, created := range postsCreated {
			reactions, ok := interimReactionsMap[created.CreateAt]
			if !ok || reactions == nil {
				continue
			}

			reactionsForCreateMap[created.Id] = postAndReactions{post: created, reactions: reactions}
		}
	}

	if _, _, nErr := a.Srv().Store().Post().OverwriteMultiple(rctx, postsForOverwriteList); nErr != nil {
		return model.NewAppError("importReplies", "app.post.overwrite.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
	}

	for _, postAndReactions := range reactionsForCreateMap {
		for _, reaction := range *postAndReactions.reactions {
			if err := a.importReaction(rctx, &reaction, postAndReactions.post, deactivateMissingUsers, report); err != nil {
				return err
			}
		}
	}

	for _, postWithData := range postsWithData {
		a.updateFileInfoWithPostId(rctx, postWithData.post)

		if postWithData.replyData.FlaggedBy != nil {
			var preferences model.Preferences

			for _, username := range *postWithData.replyData.FlaggedBy {
				user := users[strings.ToLower(username)]
				if user == nil {
					continue
				}

				preferences = append(preferences, model.Preference{
					UserId:   user.Id,
					Category: model.PreferenceCategoryFlaggedPost,
					Name:     postWithData.post.Id,
					Value:    "true",
				})
			}

			if len(preferences) > 0 {
				if err := a.Srv().Store().Preference().Save(preferences); err != nil {
					return model.NewAppError("BulkImport", "app.import.import_post.save_preferences.error", nil, "", http.StatusInternalServerError).Wrap(err)
				}
			}
		}
	}

	return nil
}

func compareFilesContent(fileA, fileB io.Reader, bufSize int64) (bool, error) {
	aHash := sha256.New()
	bHash := sha256.New()

	if bufSize == 0 {
		// This buffer size was selected after some extensive benchmarking
		// (BenchmarkCompareFilesContent) and it showed to provide
		// a good compromise between processing speed and allocated memory,
		// especially in the common case of the readers being part of an S3 stored ZIP file.
		// See https://github.com/mattermost/mattermost/pull/26629 for full context.
		bufSize = 1024 * 1024 * 2 // 2MB
	}

	var nA, nB int64
	var errA, errB error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		var buf []byte
		// If the reader has a WriteTo method (e.g. *os.File)
		// we can avoid the buffer allocation.
		if _, ok := fileA.(io.WriterTo); !ok {
			buf = make([]byte, bufSize)
		}
		nA, errA = io.CopyBuffer(aHash, fileA, buf)
	}()
	go func() {
		defer wg.Done()
		var buf []byte
		// If the reader has a WriteTo method (e.g. *os.File)
		// we can avoid the buffer allocation.
		if _, ok := fileA.(io.WriterTo); !ok {
			buf = make([]byte, bufSize)
		}
		nB, errB = io.CopyBuffer(bHash, fileB, buf)
	}()
	wg.Wait()

	if errA != nil {
		return false, fmt.Errorf("failed to compare files: %w", errA)
	}

	if errB != nil {
		return false, fmt.Errorf("failed to compare files: %w", errB)
	}

	if nA != nB {
		return false, fmt.Errorf("size mismatch: %d != %d", nA, nB)
	}

	return bytes.Equal(aHash.Sum(nil), bHash.Sum(nil)), nil
}

func (a *App) importAttachment(rctx request.CTX, data *imports.AttachmentImportData, post *model.Post, teamID string, extractContent bool) (*model.FileInfo, *model.AppError) {
	var (
		name     string
		file     io.ReadCloser
		fileSize int64
	)
	if data.Data != nil {
		zipFile, err := data.Data.Open()
		if err != nil {
			return nil, model.NewAppError("BulkImport", "app.import.attachment.bad_file.error", map[string]any{"FilePath": *data.Path}, "", http.StatusBadRequest).Wrap(err)
		}
		defer zipFile.Close()
		name = data.Data.Name
		fileSize = int64(data.Data.UncompressedSize64)
		file = zipFile

		rctx.Logger().Info("Preparing file upload from ZIP", mlog.String("file_name", name), mlog.Uint("file_size", data.Data.UncompressedSize64))
	} else {
		realFile, err := os.Open(*data.Path)
		if err != nil {
			return nil, model.NewAppError("BulkImport", "app.import.attachment.bad_file.error", map[string]any{"FilePath": *data.Path}, "", http.StatusBadRequest).Wrap(err)
		}
		defer realFile.Close()
		name = realFile.Name()
		file = realFile

		info, err := realFile.Stat()
		if err != nil {
			return nil, model.NewAppError("BulkImport", "app.import.attachment.file_stat.error", map[string]any{"FilePath": *data.Path}, "", http.StatusBadRequest).Wrap(err)
		}
		fileSize = info.Size()

		rctx.Logger().Info("Preparing file upload from file system", mlog.String("file_name", name), mlog.Int("file_size", info.Size()))
	}

	timestamp := utils.TimeFromMillis(post.CreateAt)

	// Go over existing files in the post and see if there already exists a file with the same name, size and hash. If so - skip it
	if post.Id != "" {
		oldFiles, err := a.Srv().Store().FileInfo().GetForPost(post.Id, true, false, true)
		if err != nil {
			return nil, model.NewAppError("BulkImport", "app.import.attachment.file_upload.error", map[string]any{"FilePath": *data.Path}, "", http.StatusBadRequest).Wrap(err)
		}
		for _, oldFile := range oldFiles {
			if oldFile.Name != path.Base(name) || oldFile.Size != fileSize {
				continue
			}

			oldFileReader, appErr := a.FileReader(oldFile.Path)
			if appErr != nil {
				return nil, model.NewAppError("BulkImport", "app.import.attachment.file_upload.error", map[string]any{"FilePath": *data.Path}, "", http.StatusBadRequest).Wrap(appErr)
			}
			defer oldFileReader.Close()

			if ok, err := compareFilesContent(oldFileReader, file, 0); err != nil {
				rctx.Logger().Error("Failed to compare files content", mlog.String("file_name", name), mlog.Err(err))
			} else if ok {
				rctx.Logger().Info("Skipping uploading of file because name already exists and content matches", mlog.String("file_name", name))
				return oldFile, nil
			}

			rctx.Logger().Info("File contents don't match, will re-upload", mlog.String("file_name", name))

			// Since compareFilesContent needs to read the whole file we need to
			// either seek back (local file) or re-open it (zip file).
			if f, ok := file.(*os.File); ok {
				rctx.Logger().Info("File is *os.File, can seek", mlog.String("file_name", name))
				if _, err := f.Seek(0, io.SeekStart); err != nil {
					return nil, model.NewAppError("BulkImport", "app.import.attachment.seek_file.error", map[string]any{"FilePath": *data.Path}, "", http.StatusBadRequest).Wrap(err)
				}
			} else if data.Data != nil {
				rctx.Logger().Info("File is from ZIP, can't seek, opening again", mlog.String("file_name", name))
				if err := file.Close(); err != nil {
					rctx.Logger().Warn("Error closing file", mlog.String("file_name", name), mlog.Err(err))
				}

				f, err := data.Data.Open()
				if err != nil {
					return nil, model.NewAppError("BulkImport", "app.import.attachment.bad_file.error", map[string]any{"FilePath": *data.Path}, "", http.StatusBadRequest).Wrap(err)
				}
				defer func() {
					if err := f.Close(); err != nil {
						rctx.Logger().Warn("Error closing zip file reader", mlog.String("file_name", name), mlog.Err(err))
					}
				}()

				file = f
			}

			break
		}
	}

	rctx.Logger().Info("Uploading file with name", mlog.String("file_name", name))

	fileInfo, appErr := a.UploadFileX(rctx, post.ChannelId, name, file,
		UploadFileSetTeamId(teamID),
		UploadFileSetUserId(post.UserId),
		UploadFileSetTimestamp(timestamp),
		UploadFileSetContentLength(fileSize),
		UploadFileSetExtractContent(extractContent),
	)
	if appErr != nil {
		rctx.Logger().Error("Failed to upload file", mlog.Err(appErr), mlog.String("file_name", name))
		return nil, appErr
	}

	return fileInfo, nil
}

type postAndData struct {
	post           *model.Post
	postData       *imports.PostImportData
	directPostData *imports.DirectPostImportData
	replyData      *imports.ReplyImportData
	team           *model.Team
	lineNumber     int
}

func (a *App) getUsersByUsernames(usernames []string, deactivateMissingUsers bool, report *imports.ImportReport) (map[string]*model.User, *model.AppError) {
	uniqueUsernames := utils.RemoveDuplicatesFromStringArray(usernames)
	allUsers, err := a.Srv().Store().User().GetProfilesByUsernames(uniqueUsernames, nil)
	if err != nil {
		return nil, model.NewAppError("BulkImport", "app.import.get_users_by_username.some_users_not_found.error", nil, "", http.StatusBadRequest).Wrap(err)
	}

	users := make(map[string]*model.User)
	for _, user := range allUsers {
		users[strings.ToLower(user.Username)] = user
	}

	// For any source username not found, check the remap — the user's username may have
	// changed on the dest since the export was taken (e.g. via SAML attribute sync).
	// Collect all remapped dest usernames and resolve them in a single batch query
	// rather than one GetByUsername call per miss — critical for performance at scale.
	if report != nil {
		var missedSrc []string
		var missedDest []string
		for _, srcUsername := range uniqueUsernames {
			lowerSrc := strings.ToLower(srcUsername)
			if _, found := users[lowerSrc]; !found {
				if destUsername, ok := report.Remap.Lookup(srcUsername); ok {
					missedSrc = append(missedSrc, lowerSrc)
					missedDest = append(missedDest, destUsername)
				}
			}
		}
		if len(missedDest) > 0 {
			remapped, rErr := a.Srv().Store().User().GetProfilesByUsernames(missedDest, nil)
			if rErr != nil {
				return nil, model.NewAppError("BulkImport", "app.import.get_users_by_username.some_users_not_found.error", nil, "", http.StatusInternalServerError).Wrap(rErr)
			}
			destToUser := make(map[string]*model.User, len(remapped))
			for _, u := range remapped {
				destToUser[strings.ToLower(u.Username)] = u
			}
			for i, lowerSrc := range missedSrc {
				if u, ok := destToUser[strings.ToLower(missedDest[i])]; ok {
					users[lowerSrc] = u
				}
			}
		}
	}

	// Check completeness after remap resolution so that SSO users whose username changed
	// on the dest (recorded via report.Remap during user processing) are not falsely
	// reported as missing when the post-processing pass resolves them via remap.
	// Remote users can't be imported, so a missing one is tolerated and callers skip what references them.
	if len(users) != len(uniqueUsernames) && !deactivateMissingUsers {
		for _, username := range uniqueUsernames {
			if _, found := users[strings.ToLower(username)]; !found && !imports.IsRemoteUsername(username) {
				return nil, model.NewAppError("BulkImport", "app.import.get_users_by_username.some_users_not_found.error", nil, "", http.StatusBadRequest)
			}
		}
	}

	return users, nil
}

// prefetchUsersByUsernames batch-fetches usernames into the given users map as a best-effort
// optimization, so callers like extractThreadMembers hit the pre-fetched map instead of issuing
// a GetByUsername call per entry. Unlike getUsersByUsernames, missing usernames are not an error
// here — callers are expected to have their own fallback/error handling for entries not found.
func (a *App) prefetchUsersByUsernames(usernames []string, users map[string]*model.User) {
	if len(usernames) == 0 {
		return
	}

	fetched, err := a.Srv().Store().User().GetProfilesByUsernames(utils.RemoveDuplicatesFromStringArray(usernames), nil)
	if err != nil {
		return
	}

	for _, user := range fetched {
		users[strings.ToLower(user.Username)] = user
	}
}

func (a *App) getTeamsByNames(names []string, tolerateMissing bool, report *imports.ImportReport) (map[string]*model.Team, *model.AppError) {
	// On a scoped import, drop names already confirmed missing this run before hitting
	// the store, so a team that's absent on the destination but referenced by many users
	// doesn't re-trigger the all-or-nothing miss (and the per-name fallback below) for
	// every one of them. Teams are imported before users and posts, so a name's absence
	// is stable for the rest of the run.
	lookup := names
	if tolerateMissing && report != nil {
		lookup = make([]string, 0, len(names))
		for _, name := range names {
			if !report.IsTeamKnownMissing(name) {
				lookup = append(lookup, name)
			}
		}
	}

	allTeams, err := a.Srv().Store().Team().GetByNames(lookup)
	if err != nil {
		var nfErr *store.ErrNotFound
		if !tolerateMissing || !errors.As(err, &nfErr) {
			return nil, model.NewAppError("BulkImport", "app.import.get_teams_by_names.some_teams_not_found.error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		// Scoped import: at least one requested team does not exist on the destination.
		// GetByNames is all-or-nothing, so resolve each name individually and keep only the
		// teams that exist; the caller nil-checks the rest and skips/logs them rather than
		// aborting the whole import. Dedup first, and remember misses on the report so a
		// later call for the same missing team skips the store entirely (see the filter
		// above).
		allTeams = allTeams[:0]
		for _, name := range utils.RemoveDuplicatesFromStringArray(lookup) {
			team, tErr := a.Srv().Store().Team().GetByName(name)
			if tErr != nil {
				if errors.As(tErr, &nfErr) {
					if report != nil {
						report.MarkTeamMissing(name)
					}
					continue
				}
				return nil, model.NewAppError("BulkImport", "app.import.get_teams_by_names.some_teams_not_found.error", nil, "", http.StatusBadRequest).Wrap(tErr)
			}
			allTeams = append(allTeams, team)
		}
	}

	teams := make(map[string]*model.Team)
	for _, team := range allTeams {
		teams[strings.ToLower(team.Name)] = team
	}
	return teams, nil
}

func (a *App) getChannelsByNames(names []string, teamID string) (map[string]*model.Channel, *model.AppError) {
	allChannels, err := a.Srv().Store().Channel().GetByNamesIncludeDeleted(teamID, names, true)
	if err != nil {
		return nil, model.NewAppError("BulkImport", "app.import.get_teams_by_names.some_teams_not_found.error", nil, "", http.StatusBadRequest).Wrap(err)
	}

	channels := make(map[string]*model.Channel)
	for _, channel := range allChannels {
		channels[strings.ToLower(channel.Name)] = channel
	}
	return channels, nil
}

// getChannelsForPosts returns map[teamName]map[channelName]*model.Channel
func (a *App) getChannelsForPosts(teams map[string]*model.Team, data []*imports.PostImportData, deactivateMissingUsers bool) (map[string]map[string]*model.Channel, *model.AppError) {
	teamChannels := make(map[string]map[string]*model.Channel)
	unavailableTeamChannels := make(map[string]map[string]struct{})
	for _, postData := range data {
		teamName := strings.ToLower(*postData.Team)
		if _, ok := teamChannels[teamName]; !ok {
			teamChannels[teamName] = make(map[string]*model.Channel)
			unavailableTeamChannels[teamName] = make(map[string]struct{})
		}
		team := teams[teamName]
		if team == nil {
			// Team not found on destination; caller will nil-check the channel and skip the post.
			continue
		}
		channelName := strings.ToLower(*postData.Channel)
		if _, unavailable := unavailableTeamChannels[teamName][channelName]; unavailable {
			continue
		}
		if _, ok := teamChannels[teamName][channelName]; !ok {
			channel, err := a.Srv().Store().Channel().GetByNameIncludeDeleted(team.Id, *postData.Channel, true)
			if err != nil {
				var nfErr *store.ErrNotFound
				if deactivateMissingUsers && errors.As(err, &nfErr) {
					// Scoped migration: channel not found on destination (partially-
					// completed migration retry, channel renamed/deleted on dest
					// between runs). Caller will nil-check and skip the post, same
					// as a missing team or user — a full/non-scoped import still
					// treats this as a hard data-integrity error below.
					unavailableTeamChannels[teamName][channelName] = struct{}{}
					continue
				}
				return nil, model.NewAppError("BulkImport", "app.import.import_post.channel_not_found.error", map[string]any{"ChannelName": *postData.Channel}, "", http.StatusBadRequest).Wrap(err)
			}
			if deactivateMissingUsers && channel.DeleteAt != 0 {
				unavailableTeamChannels[teamName][channelName] = struct{}{}
				continue
			}
			teamChannels[teamName][channelName] = channel
		}
	}
	return teamChannels, nil
}

// getPostStrID returns a string ID composed of several post fields to
// uniquely identify a post before it's imported, so it has no ID yet
func getPostStrID(post *model.Post) string {
	return fmt.Sprintf("%d%s%s", post.CreateAt, post.ChannelId, post.Message)
}

// importMultiplePostLines will return an error and the line that
// caused it whenever possible
func (a *App) importMultiplePostLines(rctx request.CTX, lines []imports.LineImportWorkerData, dryRun, extractContent, deactivateMissingUsers bool, report *imports.ImportReport) (int, *model.AppError) {
	if len(lines) == 0 {
		return 0, nil
	}

	rctx.Logger().Info("Validating post lines", mlog.Int("count", len(lines)), mlog.Int("first_line", lines[0].LineNumber))

	for _, line := range lines {
		if err := imports.ValidatePostImportData(line.Post, a.MaxPostSize()); err != nil {
			return line.LineNumber, err
		}
	}

	// If this is a Dry Run, do not continue any further.
	if dryRun {
		return 0, nil
	}

	rctx.Logger().Info("Importing post lines", mlog.Int("count", len(lines)), mlog.Int("first_line", lines[0].LineNumber))

	usernames := []string{}
	followerUsernames := []string{}
	teamNames := make([]string, len(lines))
	postsData := make([]*imports.PostImportData, len(lines))
	for i, line := range lines {
		usernames = append(usernames, *line.Post.User)
		if line.Post.FlaggedBy != nil {
			usernames = append(usernames, *line.Post.FlaggedBy...)
		}
		for _, ack := range model.SafeDereference(line.Post.Acknowledgements) {
			usernames = append(usernames, *ack.User)
		}
		if line.Post.ThreadFollowers != nil {
			for _, follower := range *line.Post.ThreadFollowers {
				followerUsernames = append(followerUsernames, *follower.User)
			}
		}
		teamNames[i] = *line.Post.Team
		postsData[i] = line.Post
	}

	users, err := a.getUsersByUsernames(usernames, deactivateMissingUsers, report)
	if err != nil {
		return 0, err
	}
	a.prefetchUsersByUsernames(followerUsernames, users)

	teams, err := a.getTeamsByNames(teamNames, deactivateMissingUsers, report)
	if err != nil {
		return 0, err
	}

	channels, err := a.getChannelsForPosts(teams, postsData, deactivateMissingUsers)
	if err != nil {
		return 0, err
	}

	var (
		postsWithData                = []postAndData{}
		postsForCreateList           = []*model.Post{}
		postsForCreateMap            = map[string]int{}
		postsForOverwriteList        = []*model.Post{}
		postsForOverwriteMap         = map[string]int{}
		threadMembersToCreateMap     = map[string][]*model.ThreadMembership{}
		threadMembersToOverwriteList = []*model.ThreadMembership{}
	)

	for _, line := range lines {
		team := teams[strings.ToLower(*line.Post.Team)]
		channel := channels[strings.ToLower(*line.Post.Team)][strings.ToLower(*line.Post.Channel)]
		user := users[strings.ToLower(*line.Post.User)]

		if team == nil {
			rctx.Logger().Warn("Skipping post for team not found on destination during scoped import", mlog.String("team", *line.Post.Team), mlog.Int("line_number", line.LineNumber))
			continue
		}

		if channel == nil {
			rctx.Logger().Warn("Skipping post for channel not found on destination during scoped import", mlog.String("channel", *line.Post.Channel), mlog.Int("line_number", line.LineNumber))
			continue
		}

		if user == nil {
			rctx.Logger().Warn("Skipping post from user not found on destination during scoped import", mlog.String("username", *line.Post.User), mlog.Int("line_number", line.LineNumber))
			continue
		}

		// Check if this post already exists.
		posts, nErr := a.Srv().Store().Post().GetPostsCreatedAt(channel.Id, *line.Post.CreateAt)
		if nErr != nil {
			return line.LineNumber, model.NewAppError("importMultiplePostLines", "app.post.get_posts_created_at.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
		}

		var post *model.Post
		for _, p := range posts {
			if p.Message == *line.Post.Message {
				post = p
				break
			}
		}

		if post == nil {
			post = &model.Post{}
		}

		post.ChannelId = channel.Id
		post.Message = *line.Post.Message
		post.UserId = user.Id
		post.CreateAt = *line.Post.CreateAt
		post.Hashtags, _ = model.ParseHashtags(post.Message)

		if line.Post.Type != nil {
			post.Type = *line.Post.Type
		}
		if line.Post.EditAt != nil {
			post.EditAt = *line.Post.EditAt
		}
		if line.Post.Props != nil {
			post.Props = *line.Post.Props
		}
		if line.Post.IsPinned != nil {
			post.IsPinned = *line.Post.IsPinned
		}
		if line.Post.ThreadFollowers != nil {
			threadMemberships, lineNumber, err := a.extractThreadMembers(rctx, &line, users, post, deactivateMissingUsers, report)
			if err != nil {
				return lineNumber, model.AsAppError(err)
			}

			if post.Id == "" {
				threadMembersToCreateMap[getPostStrID(post)] = threadMemberships
			} else {
				threadMembersToOverwriteList = append(threadMembersToOverwriteList, threadMemberships...)
			}
		}

		fileIDs := a.uploadAttachments(rctx, line.Post.Attachments, post, team.Id, extractContent)
		for _, fileID := range post.FileIds {
			if _, ok := fileIDs[fileID]; !ok {
				if err := a.Srv().Store().FileInfo().PermanentDelete(rctx, fileID); err != nil {
					rctx.Logger().Warn("Error while permanently deleting file info", mlog.String("file_id", fileID), mlog.Err(err))
				}
			}
		}
		post.FileIds = make([]string, 0)
		for fileID := range fileIDs {
			post.FileIds = append(post.FileIds, fileID)
		}

		if post.Id == "" {
			postsForCreateList = append(postsForCreateList, post)
			postsForCreateMap[getPostStrID(post)] = line.LineNumber
		} else {
			postsForOverwriteList = append(postsForOverwriteList, post)
			postsForOverwriteMap[getPostStrID(post)] = line.LineNumber
		}
		// Tip: the post ID is getting populated after the post is saved, if it's a new post. Otherwise, it's already set.
		postsWithData = append(postsWithData, postAndData{post: post, postData: line.Post, team: team, lineNumber: line.LineNumber})
	}

	if len(postsForCreateList) > 0 {
		_, idx, nErr := a.Srv().Store().Post().SaveMultiple(rctx, postsForCreateList)
		if nErr != nil {
			var appErr *model.AppError
			var invErr *store.ErrInvalidInput
			var retErr *model.AppError
			switch {
			case errors.As(nErr, &appErr):
				retErr = appErr
			case errors.As(nErr, &invErr):
				retErr = model.NewAppError("importMultiplePostLines", "app.post.save.existing.app_error", nil, "", http.StatusBadRequest).Wrap(nErr)
			default:
				retErr = model.NewAppError("importMultiplePostLines", "app.post.save.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
			}

			if idx != -1 && idx < len(postsForCreateList) {
				post := postsForCreateList[idx]
				if lineNumber, ok := postsForCreateMap[getPostStrID(post)]; ok {
					return lineNumber, retErr
				}
			}
			return 0, retErr
		}

		var membersToCreate []*model.ThreadMembership
		for _, post := range postsForCreateList {
			members, ok := threadMembersToCreateMap[getPostStrID(post)]
			if !ok {
				continue
			}

			for _, member := range members {
				if post.Id == "" {
					appErr := model.NewAppError("importMultiplePostLines", "app.post.save.thread_membership.app_error", nil, "", http.StatusInternalServerError).Wrap(errors.New("post id cannot be empty"))
					if lineNumber, ok := postsForCreateMap[getPostStrID(post)]; ok {
						return lineNumber, appErr
					}
					return 0, appErr
				}
				member.PostId = post.Id
			}

			membersToCreate = append(membersToCreate, members...)
		}

		// we have an assumption here is that all these memberships should be brand new because the corresponding posts
		// do not exist in the target until the import.
		if _, err := a.Srv().Store().Thread().SaveMultipleMemberships(membersToCreate); err != nil {
			// we don't know the line number of the post that caused the error
			// so we return 0. But at this stage, it's unlikely to receive an error
			// due to the thread member itself, most likely it's due to the DB connection etc.
			return 0, model.NewAppError("importMultiplePostLines", "app.post.save.thread_membership.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	}

	if _, idx, err := a.Srv().Store().Post().OverwriteMultiple(rctx, postsForOverwriteList); err != nil {
		if idx != -1 && idx < len(postsForOverwriteList) {
			post := postsForOverwriteList[idx]
			if lineNumber, ok := postsForOverwriteMap[getPostStrID(post)]; ok {
				return lineNumber, model.NewAppError("importMultiplePostLines", "app.post.overwrite.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
		}
		return 0, model.NewAppError("importMultiplePostLines", "app.post.overwrite.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	// Update thread memberships for posts that were overwritten. Here some of the memberships
	// can be brand new, needs to be updated or an older membership should not get updated.
	// MaintainMembership method has some logic within to handle those decisions. Unfortunately
	// some application code leaked to the store layer here, which should be revisited when there
	// is resource (eg. time, human or maybe AI).
	if _, sErr := a.Srv().Store().Thread().MaintainMultipleFromImport(threadMembersToOverwriteList); sErr != nil {
		return 0, model.NewAppError("importMultiplePostLines", "app.post.save.thread_membership.app_error", nil, "", http.StatusInternalServerError).Wrap(sErr)
	}

	for _, postWithData := range postsWithData {
		if postWithData.postData.FlaggedBy != nil {
			var preferences model.Preferences

			for _, username := range *postWithData.postData.FlaggedBy {
				user := users[strings.ToLower(username)]
				if user == nil {
					continue
				}

				preferences = append(preferences, model.Preference{
					UserId:   user.Id,
					Category: model.PreferenceCategoryFlaggedPost,
					Name:     postWithData.post.Id,
					Value:    "true",
				})
			}

			if len(preferences) > 0 {
				if err := a.Srv().Store().Preference().Save(preferences); err != nil {
					return postWithData.lineNumber, model.NewAppError("BulkImport", "app.import.import_post.save_preferences.error", nil, "", http.StatusInternalServerError).Wrap(err)
				}
			}
		}

		if postWithData.postData.Reactions != nil {
			for _, reaction := range *postWithData.postData.Reactions {
				if err := a.importReaction(rctx, &reaction, postWithData.post, deactivateMissingUsers, report); err != nil {
					return postWithData.lineNumber, err
				}
			}
		}

		if err := a.importPostPriority(postWithData.post, postWithData.postData.Priority, postWithData.postData.Acknowledgements, users); err != nil {
			return postWithData.lineNumber, model.AsAppError(err)
		}

		if postWithData.postData.Replies != nil && len(*postWithData.postData.Replies) > 0 {
			err := a.importReplies(rctx, *postWithData.postData.Replies, postWithData.post, postWithData.team.Id, extractContent, deactivateMissingUsers, report)
			if err != nil {
				return postWithData.lineNumber, err
			}
		}
		a.updateFileInfoWithPostId(rctx, postWithData.post)
	}
	return 0, nil
}

// uploadAttachments imports new attachments and returns current attachments of the post as a map
func (a *App) uploadAttachments(rctx request.CTX, attachments *[]imports.AttachmentImportData, post *model.Post, teamID string, extractContent bool) map[string]bool {
	if attachments == nil {
		return nil
	}
	fileIDs := make(map[string]bool)
	for _, attachment := range *attachments {
		fileInfo, err := a.importAttachment(rctx, &attachment, post, teamID, extractContent)
		if err != nil {
			if attachment.Path != nil {
				rctx.Logger().Warn(
					"failed to import attachment",
					mlog.String("path", *attachment.Path),
					mlog.String("error", err.Error()))
			} else {
				rctx.Logger().Warn("failed to import attachment; path was nil",
					mlog.String("error", err.Error()))
			}
			continue
		}
		fileIDs[fileInfo.Id] = true
	}
	return fileIDs
}

func (a *App) updateFileInfoWithPostId(rctx request.CTX, post *model.Post) {
	for _, fileID := range post.FileIds {
		if err := a.Srv().Store().FileInfo().AttachToPost(rctx, fileID, post.Id, post.ChannelId, post.UserId); err != nil {
			rctx.Logger().Error("Error attaching files to post.", mlog.String("post_id", post.Id), mlog.Array("post_file_ids", post.FileIds), mlog.Err(err))
		}
	}
}

func (a *App) importDirectChannel(rctx request.CTX, data *imports.DirectChannelImportData, dryRun, deactivateMissingUsers bool, report *imports.ImportReport) *model.AppError {
	var err *model.AppError
	if err = imports.ValidateDirectChannelImportData(data); err != nil {
		return err
	}

	// If this is a Dry Run, do not continue any further.
	if dryRun {
		return nil
	}

	var members []string
	if data.Participants != nil {
		members = make([]string, len(data.Participants))
		for i, member := range data.Participants {
			members[i] = *member.Username
		}
	} else if data.Members != nil {
		members = make([]string, len(*data.Members))
		copy(members, *data.Members)
	} else {
		return model.NewAppError("BulkImport", "app.import.import_direct_channel.no_members.error", nil, "", http.StatusBadRequest)
	}

	var userIDs []string
	userMap, err := a.getUsersByUsernames(members, deactivateMissingUsers, report)
	if err != nil {
		return err
	}
	for _, user := range members {
		member, ok := userMap[strings.ToLower(user)]
		if !ok && imports.IsRemoteUsername(user) {
			rctx.Logger().Warn("Skipping direct channel with a remote member not found on destination", mlog.String("username", user))
			return nil
		}
		if !ok {
			// Intentionally not added to report.UnmatchedUsers: the unmatched-users
			// report is scoped to team/channel membership outcomes. DMs are not
			// team-scoped, and a self-consistent export emits a user line for every
			// DM participant (so a genuinely-in-scope user is already created and
			// recorded by importUser). Logging DM-only misses here would add noise
			// for out-of-scope users without a scope anchor to make it actionable.
			rctx.Logger().Warn("Skipping direct channel member not found on destination during scoped import", mlog.String("username", user))
			continue
		}
		userIDs = append(userIDs, member.Id)
	}

	var channel *model.Channel

	switch {
	case len(userIDs) == 2:
		ch, err2 := a.createDirectChannel(rctx, userIDs[0], userIDs[1])
		if err2 != nil && err2.Id != store.ChannelExistsError {
			return model.NewAppError("BulkImport", "app.import.import_direct_channel.create_direct_channel.error", nil, "", http.StatusBadRequest).Wrap(err2)
		}
		channel = ch
	case len(userIDs) > 2:
		ch, err2 := a.createGroupChannel(rctx, userIDs, "")
		if err2 != nil && err2.Id != store.ChannelExistsError {
			return model.NewAppError("BulkImport", "app.import.import_direct_channel.create_group_channel.error", nil, "", http.StatusBadRequest).Wrap(err2)
		}
		channel = ch
	default:
		rctx.Logger().Warn("Not enough users to create a direct channel during scoped import")
		return nil
	}

	totalMembers, err := a.GetChannelMemberCount(rctx, channel.Id)
	if err != nil {
		return model.NewAppError("BulkImport", "app.import.import_direct_channel.get_channel_members.error", nil, "", http.StatusBadRequest).Wrap(err)
	}

	ems := make([]model.ChannelMember, 0, totalMembers)
	var page int

	for int64(len(ems)) < totalMembers {
		res, err := a.GetChannelMembersPage(rctx, channel.Id, page, 100)
		if err != nil {
			return model.NewAppError("BulkImport", "app.import.import_direct_channel.get_channel_members.error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		ems = append(ems, res...)
		page++
	}

	existingMembers := make(map[string]model.ChannelMember)
	for _, member := range ems {
		existingMembers[member.UserId] = member
	}

	// Distinguish "this membership was never established" (crash mid-loop, or a
	// concurrent worker still mid-SaveMember-loop — the recovery case) from "this user
	// joined before and has since left or been removed" (a deliberate change on the
	// destination that a re-import must not silently undo) using ChannelMemberHistory,
	// which records every join/leave and is never purged when a membership ends.
	var candidateMissingIDs []string
	for _, member := range data.Participants {
		if u, ok := userMap[strings.ToLower(*member.Username)]; ok {
			if _, isMember := existingMembers[u.Id]; !isMember {
				candidateMissingIDs = append(candidateMissingIDs, u.Id)
			}
		}
	}
	previouslyLeftMembers := make(map[string]bool)
	if len(candidateMissingIDs) > 0 {
		everMembers, nErr := a.Srv().Store().ChannelMemberHistory().GetEverMembersInChannel(channel.Id, candidateMissingIDs)
		if nErr != nil {
			return model.NewAppError("BulkImport", "app.import.import_direct_channel.get_ever_members.error", nil, "", http.StatusInternalServerError).Wrap(nErr)
		}
		for _, id := range everMembers {
			previouslyLeftMembers[id] = true
		}
	}

	newChannelMembers := make([]*model.ChannelMember, 0)
	for _, member := range data.Participants {
		u, ok := userMap[strings.ToLower(*member.Username)]
		if !ok {
			// Missing on the destination during a scoped import — already skipped
			// out of userIDs above, so there's no membership to set up for them.
			continue
		}
		// Default scheme flags so that imports omitting them still produce a
		// usable role on the resulting channel member, matching the regular
		// user-channel import path. Explicit values in the import data still
		// override these defaults below.
		m := &model.ChannelMember{
			NotifyProps: model.GetDefaultChannelNotifyProps(),
			SchemeGuest: u.IsGuest(),
			SchemeUser:  !u.IsGuest(),
		}
		if member.LastViewedAt != nil {
			m.LastViewedAt = *member.LastViewedAt
		}
		if member.MsgCount != nil {
			m.MsgCount = *member.MsgCount
		}
		if member.MentionCount != nil {
			m.MentionCount = *member.MentionCount
		}
		if member.MentionCountRoot != nil {
			m.MentionCountRoot = *member.MentionCountRoot
		}
		if member.UrgentMentionCount != nil {
			m.UrgentMentionCount = *member.UrgentMentionCount
		}
		if member.MsgCountRoot != nil {
			m.MsgCountRoot = *member.MsgCountRoot
		}
		if member.SchemeUser != nil {
			m.SchemeUser = *member.SchemeUser
		}
		if member.SchemeAdmin != nil {
			m.SchemeAdmin = *member.SchemeAdmin
		}
		if member.SchemeGuest != nil {
			m.SchemeGuest = *member.SchemeGuest
		}

		if member.NotifyProps != nil {
			if member.NotifyProps.Desktop != nil {
				if value, ok := m.NotifyProps[model.DesktopNotifyProp]; !ok || value != *member.NotifyProps.Desktop {
					m.NotifyProps[model.DesktopNotifyProp] = *member.NotifyProps.Desktop
				}
			}

			if member.NotifyProps.MarkUnread != nil {
				if value, ok := m.NotifyProps[model.DesktopSoundNotifyProp]; !ok || value != *member.NotifyProps.MarkUnread {
					m.NotifyProps[model.MarkUnreadNotifyProp] = *member.NotifyProps.MarkUnread
				}
			}

			if member.NotifyProps.Mobile != nil {
				if value, ok := m.NotifyProps[model.PushNotifyProp]; !ok || value != *member.NotifyProps.Mobile {
					m.NotifyProps[model.PushNotifyProp] = *member.NotifyProps.Mobile
				}
			}

			if member.NotifyProps.Email != nil {
				if value, ok := m.NotifyProps[model.EmailNotifyProp]; !ok || value != *member.NotifyProps.Email {
					m.NotifyProps[model.EmailNotifyProp] = *member.NotifyProps.Email
				}
			}

			if member.NotifyProps.IgnoreChannelMentions != nil {
				if value, ok := m.NotifyProps[model.IgnoreChannelMentionsNotifyProp]; !ok || value != *member.NotifyProps.IgnoreChannelMentions {
					m.NotifyProps[model.IgnoreChannelMentionsNotifyProp] = *member.NotifyProps.IgnoreChannelMentions
				}
			}

			if member.NotifyProps.ChannelAutoFollowThreads != nil {
				if value, ok := m.NotifyProps[model.ChannelAutoFollowThreads]; !ok || value != *member.NotifyProps.ChannelAutoFollowThreads {
					m.NotifyProps[model.ChannelAutoFollowThreads] = *member.NotifyProps.ChannelAutoFollowThreads
				}
			}
		}

		if existing, ok := existingMembers[u.Id]; ok {
			// Decide which membership is newer. We have LastViewedAt in the import data, which should
			// give us a good idea of which membership is newer.
			if existing.LastViewedAt > m.LastViewedAt {
				continue
			}
		} else {
			if previouslyLeftMembers[u.Id] {
				// This participant left or was removed from the channel at some point in the
				// past (per ChannelMemberHistory) — respect that instead of silently re-adding
				// them just because the source data still lists them as a participant.
				continue
			}
			// The channel pre-existed (either from a concurrent worker that committed the Channels
			// row but had not finished its SaveMember loop yet, or an earlier import that crashed
			// mid-loop) without this participant ever having joined. Insert the ChannelMembers row
			// first so UpdateMultipleMembers below has something to UPDATE — otherwise it returns
			// ErrNotFound and aborts the import.
			toInsert := &model.ChannelMember{
				UserId:      u.Id,
				ChannelId:   channel.Id,
				NotifyProps: model.GetDefaultChannelNotifyProps(),
				SchemeUser:  !u.IsGuest(),
				SchemeGuest: u.IsGuest(),
			}
			if _, nErr := a.Srv().Store().Channel().SaveMember(rctx, toInsert); nErr != nil {
				// A concurrent importer may have inserted the row in the meantime — the row
				// exists, which is all we need before the UPDATE.
				if _, ok := errors.AsType[*store.ErrConflict](nErr); !ok {
					return model.NewAppError("BulkImport", "app.import.import_direct_channel.save_member.error", nil, "", http.StatusInternalServerError).Wrap(nErr)
				}
			} else {
				if histErr := a.Srv().Store().ChannelMemberHistory().LogJoinEvent(u.Id, channel.Id, model.GetMillis()); histErr != nil {
					rctx.Logger().Warn("Failed to log channel member history join event during import",
						mlog.String("user_id", u.Id),
						mlog.String("channel_id", channel.Id),
						mlog.Err(histErr))
				}
			}
		}
		m.UserId = u.Id
		m.ChannelId = channel.Id
		newChannelMembers = append(newChannelMembers, m)
	}

	// the channel memberships are already created in the channel creation
	// we always going to update the channel memberships
	if len(newChannelMembers) > 0 {
		_, nErr := a.Srv().Store().Channel().UpdateMultipleMembers(newChannelMembers)
		if nErr != nil {
			return model.NewAppError("BulkImport", "app.import.import_direct_channel.create_group_channel.error", nil, "", http.StatusBadRequest).Wrap(nErr)
		}
	}

	var preferences model.Preferences

	if data.ShownBy != nil {
		for _, username := range *data.ShownBy {
			shower, ok := userMap[strings.ToLower(username)]
			if !ok {
				// Missing on the destination during a scoped import — nothing to set a
				// channel-show preference for.
				continue
			}
			switch channel.Type {
			case model.ChannelTypeDirect:
				otherUserId := shower.Id
				for uname, user := range userMap {
					if uname != username {
						otherUserId = user.Id
						break
					}
				}
				preferences = append(preferences, model.Preference{
					UserId:   shower.Id,
					Category: model.PreferenceCategoryDirectChannelShow,
					Name:     otherUserId,
					Value:    "true",
				})
			case model.ChannelTypeGroup:
				preferences = append(preferences, model.Preference{
					UserId:   shower.Id,
					Category: model.PreferenceCategoryGroupChannelShow,
					Name:     channel.Id,
					Value:    "true",
				})
			}
		}
	}

	if data.FavoritedBy != nil {
		for _, favoriter := range *data.FavoritedBy {
			favoriterUser, ok := userMap[strings.ToLower(favoriter)]
			if !ok {
				// Missing on the destination during a scoped import — nothing to
				// favorite the channel for.
				continue
			}
			preferences = append(preferences, model.Preference{
				UserId:   favoriterUser.Id,
				Category: model.PreferenceCategoryFavoriteChannel,
				Name:     channel.Id,
				Value:    "true",
			})
		}
	}

	if len(preferences) > 0 {
		if err := a.Srv().Store().Preference().Save(preferences); err != nil {
			var appErr *model.AppError
			switch {
			case errors.As(err, &appErr):
				appErr.StatusCode = http.StatusBadRequest
				return appErr
			default:
				return model.NewAppError("importDirectChannel", "app.preference.save.updating.app_error", nil, "", http.StatusBadRequest).Wrap(err)
			}
		}
	}

	if data.Header != nil {
		channel.Header = *data.Header
		if _, appErr := a.Srv().Store().Channel().Update(rctx, channel); appErr != nil {
			return model.NewAppError("BulkImport", "app.import.import_direct_channel.update_header_failed.error", nil, "", http.StatusBadRequest).Wrap(appErr)
		}
	}

	return nil
}

// importMultipleDirectPostLines will return an error and the line
// that caused it whenever possible
func (a *App) importMultipleDirectPostLines(rctx request.CTX, lines []imports.LineImportWorkerData, dryRun, extractContent, deactivateMissingUsers bool, report *imports.ImportReport) (int, *model.AppError) {
	if len(lines) == 0 {
		return 0, nil
	}

	for _, line := range lines {
		if err := imports.ValidateDirectPostImportData(line.DirectPost, a.MaxPostSize()); err != nil {
			return line.LineNumber, err
		}
	}

	// If this is a Dry Run, do not continue any further.
	if dryRun {
		return 0, nil
	}

	usernames := []string{}
	followerUsernames := []string{}
	for _, line := range lines {
		usernames = append(usernames, *line.DirectPost.User)
		if line.DirectPost.FlaggedBy != nil {
			usernames = append(usernames, *line.DirectPost.FlaggedBy...)
		}
		for _, ack := range model.SafeDereference(line.DirectPost.Acknowledgements) {
			usernames = append(usernames, *ack.User)
		}
		if line.DirectPost.ThreadFollowers != nil {
			for _, follower := range *line.DirectPost.ThreadFollowers {
				followerUsernames = append(followerUsernames, *follower.User)
			}
		}
		usernames = append(usernames, *line.DirectPost.ChannelMembers...)
	}

	users, err := a.getUsersByUsernames(usernames, deactivateMissingUsers, report)
	if err != nil {
		return 0, err
	}
	a.prefetchUsersByUsernames(followerUsernames, users)

	var (
		postsWithData                = []postAndData{}
		postsForCreateList           = []*model.Post{}
		postsForCreateMap            = map[string]int{}
		postsForOverwriteList        = []*model.Post{}
		postsForOverwriteMap         = map[string]int{}
		threadMembersToCreateMap     = map[string][]*model.ThreadMembership{}
		threadMembersToOverwriteList = []*model.ThreadMembership{}
	)

	for _, line := range lines {
		hasMissingRemoteMember := slices.ContainsFunc(*line.DirectPost.ChannelMembers, func(username string) bool {
			return users[strings.ToLower(username)] == nil && imports.IsRemoteUsername(username)
		})
		if hasMissingRemoteMember {
			rctx.Logger().Warn("Skipping direct post in a channel with a remote member not found on destination", mlog.Int("line_number", line.LineNumber))
			continue
		}

		var userIDs []string
		var err *model.AppError
		for _, username := range *line.DirectPost.ChannelMembers {
			user := users[strings.ToLower(username)]
			if user == nil {
				rctx.Logger().Warn("Skipping direct post channel member not found on destination during scoped import", mlog.String("username", username), mlog.Int("line_number", line.LineNumber))
				continue
			}
			userIDs = append(userIDs, user.Id)
		}

		var channel *model.Channel
		var ch *model.Channel
		if len(userIDs) == 2 {
			ch, err = a.GetOrCreateDirectChannel(rctx, userIDs[0], userIDs[1])
			if err != nil && err.Id != store.ChannelExistsError {
				return line.LineNumber, model.NewAppError("BulkImport", "app.import.import_direct_post.create_direct_channel.error", nil, "", http.StatusBadRequest).Wrap(err)
			}
			channel = ch
		} else if len(userIDs) > 2 {
			ch, err = a.createGroupChannel(rctx, userIDs, "")
			if err != nil && err.Id != store.ChannelExistsError {
				return line.LineNumber, model.NewAppError("BulkImport", "app.import.import_direct_post.create_group_channel.error", nil, "", http.StatusBadRequest).Wrap(err)
			}
			channel = ch
		} else {
			rctx.Logger().Warn("Not enough users to create a direct channel", mlog.Int("line_number", line.LineNumber))
			continue
		}

		user := users[strings.ToLower(*line.DirectPost.User)]
		if user == nil {
			rctx.Logger().Warn("Skipping direct post from user not found on destination during scoped import", mlog.String("username", *line.DirectPost.User), mlog.Int("line_number", line.LineNumber))
			continue
		}

		// Check if this post already exists.
		posts, nErr := a.Srv().Store().Post().GetPostsCreatedAt(channel.Id, *line.DirectPost.CreateAt)
		if nErr != nil {
			return line.LineNumber, model.NewAppError("BulkImport", "app.post.get_posts_created_at.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
		}

		var post *model.Post
		for _, p := range posts {
			if p.Message == *line.DirectPost.Message {
				post = p
				break
			}
		}

		if post == nil {
			post = &model.Post{}
		}

		post.ChannelId = channel.Id
		post.Message = *line.DirectPost.Message
		post.UserId = user.Id
		post.CreateAt = *line.DirectPost.CreateAt
		post.Hashtags, _ = model.ParseHashtags(post.Message)

		if line.DirectPost.Type != nil {
			post.Type = *line.DirectPost.Type
		}
		if line.DirectPost.EditAt != nil {
			post.EditAt = *line.DirectPost.EditAt
		}
		if line.DirectPost.Props != nil {
			post.Props = *line.DirectPost.Props
		}
		if line.DirectPost.IsPinned != nil {
			post.IsPinned = *line.DirectPost.IsPinned
		}
		if line.DirectPost.ThreadFollowers != nil {
			threadMemberships, lineNumber, err := a.extractThreadMembers(rctx, &line, users, post, deactivateMissingUsers, report)
			if err != nil {
				return lineNumber, model.AsAppError(err)
			}

			if post.Id == "" {
				threadMembersToCreateMap[getPostStrID(post)] = threadMemberships
			} else {
				threadMembersToOverwriteList = append(threadMembersToOverwriteList, threadMemberships...)
			}
		}

		fileIDs := a.uploadAttachments(rctx, line.DirectPost.Attachments, post, "noteam", extractContent)
		for _, fileID := range post.FileIds {
			if _, ok := fileIDs[fileID]; !ok {
				if err := a.Srv().Store().FileInfo().PermanentDelete(rctx, fileID); err != nil {
					rctx.Logger().Warn("Error while permanently deleting file info", mlog.String("file_id", fileID), mlog.Err(err))
				}
			}
		}
		post.FileIds = make([]string, 0)
		for fileID := range fileIDs {
			post.FileIds = append(post.FileIds, fileID)
		}

		if post.Id == "" {
			postsForCreateList = append(postsForCreateList, post)
			postsForCreateMap[getPostStrID(post)] = line.LineNumber
		} else {
			postsForOverwriteList = append(postsForOverwriteList, post)
			postsForOverwriteMap[getPostStrID(post)] = line.LineNumber
		}
		postsWithData = append(postsWithData, postAndData{post: post, directPostData: line.DirectPost, lineNumber: line.LineNumber})
	}

	if len(postsForCreateList) > 0 {
		if _, idx, err := a.Srv().Store().Post().SaveMultiple(rctx, postsForCreateList); err != nil {
			var appErr *model.AppError
			var invErr *store.ErrInvalidInput
			var retErr *model.AppError
			switch {
			case errors.As(err, &appErr):
				retErr = appErr
			case errors.As(err, &invErr):
				retErr = model.NewAppError("importMultiplePostLines", "app.post.save.existing.app_error", nil, "", http.StatusBadRequest).Wrap(err)
			default:
				retErr = model.NewAppError("importMultiplePostLines", "app.post.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
			}

			if idx != -1 && idx < len(postsForCreateList) {
				post := postsForCreateList[idx]
				if lineNumber, ok := postsForCreateMap[getPostStrID(post)]; ok {
					return lineNumber, retErr
				}
			}
			return 0, retErr
		}

		var membersToCreate []*model.ThreadMembership
		for _, post := range postsForCreateList {
			members, ok := threadMembersToCreateMap[getPostStrID(post)]
			if !ok {
				continue
			}

			for _, member := range members {
				if post.Id == "" {
					appErr := model.NewAppError("importMultiplePostLines", "app.post.save.thread_membership.app_error", nil, "", http.StatusInternalServerError).Wrap(errors.New("post id cannot be empty"))
					if lineNumber, ok := postsForCreateMap[getPostStrID(post)]; ok {
						return lineNumber, appErr
					}
					return 0, appErr
				}
				member.PostId = post.Id
			}

			membersToCreate = append(membersToCreate, members...)
		}

		if _, err := a.Srv().Store().Thread().SaveMultipleMemberships(membersToCreate); err != nil {
			return 0, model.NewAppError("importMultiplePostLines", "app.post.save.thread_membership.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	}

	if _, idx, err := a.Srv().Store().Post().OverwriteMultiple(rctx, postsForOverwriteList); err != nil {
		if idx != -1 && idx < len(postsForOverwriteList) {
			post := postsForOverwriteList[idx]
			if lineNumber, ok := postsForOverwriteMap[getPostStrID(post)]; ok {
				return lineNumber, model.NewAppError("importMultiplePostLines", "app.post.overwrite.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
		}
		return 0, model.NewAppError("importMultiplePostLines", "app.post.overwrite.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if _, sErr := a.Srv().Store().Thread().MaintainMultipleFromImport(threadMembersToOverwriteList); sErr != nil {
		return 0, model.NewAppError("importMultiplePostLines", "app.post.save.thread_membership.app_error", nil, "", http.StatusInternalServerError).Wrap(sErr)
	}

	for _, postWithData := range postsWithData {
		if postWithData.directPostData.FlaggedBy != nil {
			var preferences model.Preferences

			for _, username := range *postWithData.directPostData.FlaggedBy {
				user := users[strings.ToLower(username)]
				if user == nil {
					continue
				}

				preferences = append(preferences, model.Preference{
					UserId:   user.Id,
					Category: model.PreferenceCategoryFlaggedPost,
					Name:     postWithData.post.Id,
					Value:    "true",
				})
			}

			if len(preferences) > 0 {
				if err := a.Srv().Store().Preference().Save(preferences); err != nil {
					return postWithData.lineNumber, model.NewAppError("BulkImport", "app.import.import_post.save_preferences.error", nil, "", http.StatusInternalServerError).Wrap(err)
				}
			}
		}

		if postWithData.directPostData.Reactions != nil {
			for _, reaction := range *postWithData.directPostData.Reactions {
				if err := a.importReaction(rctx, &reaction, postWithData.post, deactivateMissingUsers, report); err != nil {
					return postWithData.lineNumber, err
				}
			}
		}

		if err := a.importPostPriority(postWithData.post, postWithData.directPostData.Priority, postWithData.directPostData.Acknowledgements, users); err != nil {
			return postWithData.lineNumber, model.AsAppError(err)
		}

		if postWithData.directPostData.Replies != nil {
			if err := a.importReplies(rctx, *postWithData.directPostData.Replies, postWithData.post, "noteam", extractContent, deactivateMissingUsers, report); err != nil {
				return postWithData.lineNumber, err
			}
		}

		a.updateFileInfoWithPostId(rctx, postWithData.post)
	}
	return 0, nil
}

func (a *App) importEmoji(rctx request.CTX, data *imports.EmojiImportData, dryRun bool) *model.AppError {
	var fields []mlog.Field
	if data != nil && data.Name != nil {
		fields = append(fields, mlog.String("emoji_name", *data.Name))
	}
	rctx.Logger().Info("Validating emoji", fields...)

	aerr := imports.ValidateEmojiImportData(data)
	if aerr != nil {
		if aerr.Id == "model.emoji.system_emoji_name.app_error" {
			rctx.Logger().Warn("Skipping emoji import due to name conflict with system emoji", mlog.String("emoji_name", *data.Name))
			return nil
		}
		return aerr
	}

	// If this is a Dry Run, do not continue any further.
	if dryRun {
		return nil
	}

	rctx.Logger().Info("Importing emoji", fields...)

	var emoji *model.Emoji

	emoji, err := a.Srv().Store().Emoji().GetByName(rctx, *data.Name, true)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); !ok {
			return model.NewAppError("importEmoji", "app.emoji.get_by_name.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	}

	alreadyExists := emoji != nil

	if !alreadyExists {
		emoji = &model.Emoji{
			Name: *data.Name,
		}
		emoji.PreSave()
	}

	var file io.ReadCloser
	if data.Data != nil {
		file, err = data.Data.Open()
	} else {
		file, err = os.Open(*data.Image)
	}
	if err != nil {
		return model.NewAppError("BulkImport", "app.import.emoji.bad_file.error", map[string]any{"EmojiName": *data.Name}, "", http.StatusBadRequest).Wrap(err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			rctx.Logger().Warn("Error closing emoji file", mlog.String("emoji_name", *data.Name), mlog.Err(err))
		}
	}()

	reader := utils.NewLimitedReaderWithError(file, MaxEmojiFileSize)
	if _, err := a.WriteFile(reader, getEmojiImagePath(emoji.Id)); err != nil {
		return err
	}

	if !alreadyExists {
		if _, err := a.Srv().Store().Emoji().Save(emoji); err != nil {
			return model.NewAppError("importEmoji", "api.emoji.create.internal_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
	}

	return nil
}

func (a *App) extractThreadMembers(rctx request.CTX, line *imports.LineImportWorkerData, users map[string]*model.User, post *model.Post, deactivateMissingUsers bool, report *imports.ImportReport) ([]*model.ThreadMembership, int, error) {
	threadMemberships := []*model.ThreadMembership{}

	var importedFollowers []imports.ThreadFollowerImportData
	if line.Post != nil && line.Post.ThreadFollowers != nil {
		importedFollowers = *line.Post.ThreadFollowers
	} else if line.DirectPost != nil && line.DirectPost.ThreadFollowers != nil {
		importedFollowers = *line.DirectPost.ThreadFollowers
	}
	participants := make([]*model.User, 0, len(importedFollowers))

	for _, member := range importedFollowers {
		user, ok := users[strings.ToLower(*member.User)]
		if !ok {
			// User not in pre-fetched map — try the remap first (username may have changed
			// on dest via SAML attribute sync), then fall back to a direct lookup.
			lookupUsername := *member.User
			if report != nil {
				if destUsername, remapped := report.Remap.Lookup(*member.User); remapped {
					lookupUsername = destUsername
				}
			}
			var uErr error
			user, uErr = a.Srv().Store().User().GetByUsername(lookupUsername)
			if uErr != nil {
				if _, ok := errors.AsType[*store.ErrNotFound](uErr); !ok {
					return nil, line.LineNumber, model.NewAppError("extractThreadMembers", "app.user.get_by_username.app_error", nil, "", http.StatusInternalServerError).Wrap(uErr)
				}
				if deactivateMissingUsers || imports.IsRemoteUsername(*member.User) {
					rctx.Logger().Warn("Skipping thread follower not found on destination during scoped import", mlog.String("username", *member.User))
					continue
				}
				return nil, line.LineNumber, model.NewAppError("importMultiplePostLines", "app.import.get_users_by_username.some_users_not_found.error", nil, "", http.StatusBadRequest).Wrap(uErr)
			}
		}
		membership := &model.ThreadMembership{
			PostId:    post.Id, // empty if it's a new post, will set later while inserting to the DB.
			UserId:    user.Id,
			Following: true,
		}

		if member.LastViewed != nil {
			membership.LastViewed = *member.LastViewed
		}
		if member.UnreadMentions != nil {
			membership.UnreadMentions = *member.UnreadMentions
		}
		// We only need the user ID to update the thread.
		participants = append(participants, &model.User{Id: user.Id})
		threadMemberships = append(threadMemberships, membership)
	}
	post.Participants = participants

	return threadMemberships, 0, nil
}
