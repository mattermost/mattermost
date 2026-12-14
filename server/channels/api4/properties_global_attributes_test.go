// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

const globalAttributesSearchRoute = "/properties/groups/access_control/attributes/search"

func searchGlobalAttributes(tb testing.TB, client *model.Client4, body string) (*model.GlobalAttributeListing, *model.Response, error) {
	tb.Helper()
	r, err := client.DoAPIPost(context.Background(), globalAttributesSearchRoute, body)
	if err != nil {
		return nil, model.BuildResponse(r), err
	}
	defer r.Body.Close()
	return model.DecodeJSONFromResponse[*model.GlobalAttributeListing](r)
}

func searchGlobalAttributesBody(tb testing.TB, search model.GlobalAttributeListingSearch) string {
	tb.Helper()
	data, err := json.Marshal(search)
	require.NoError(tb, err)
	return string(data)
}

func seedListingTemplates(tb testing.TB, th *TestHelper, token string, names ...string) []*model.PropertyField {
	tb.Helper()
	group, err := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(tb, err)

	fields := make([]*model.PropertyField, 0, len(names))
	for _, name := range names {
		field, storeErr := th.App.Srv().Store().PropertyField().Create(&model.PropertyField{
			GroupID:    group.ID,
			Name:       token + "_" + name,
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		require.NoError(tb, storeErr)
		fields = append(fields, field)
	}
	return fields
}

func TestSearchGlobalAttributeListing(t *testing.T) {
	// SetupConfig, unlike Setup, leaves feature flags writable so a subtest can toggle them.
	th := SetupConfig(t, func(cfg *model.Config) { cfg.FeatureFlags.PropertyFieldPermissionsV3 = true }).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	t.Cleanup(func() { _ = th.App.Srv().RemoveLicense() })

	token := "ga" + strings.ToLower(model.NewId()[:10])
	seedListingTemplates(t, th, token, "alpha", "bravo", "charlie")
	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	_, err := th.App.Srv().Store().PropertyField().Create(&model.PropertyField{
		GroupID:    group.ID,
		Name:       token + "_ldap_user",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs:      model.StringInterface{"ldap": "mail"},
	})
	require.NoError(t, err)

	byToken := func(search model.GlobalAttributeListingSearch) string {
		search.Term = token
		return searchGlobalAttributesBody(t, search)
	}

	t.Run("a system admin gets every matching row in order", func(t *testing.T) {
		listing, resp, err := searchGlobalAttributes(t, th.SystemAdminClient, byToken(model.GlobalAttributeListingSearch{}))
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		names := make([]string, 0, len(listing.Rows))
		for _, row := range listing.Rows {
			names = append(names, row.Field.Name)
		}
		assert.Equal(t, []string{token + "_alpha", token + "_bravo", token + "_charlie", token + "_ldap_user"}, names)
	})

	t.Run("the response carries every row key, with lists as arrays", func(t *testing.T) {
		r, err := th.SystemAdminClient.DoAPIPost(context.Background(), globalAttributesSearchRoute, searchGlobalAttributesBody(t, model.GlobalAttributeListingSearch{Term: token + "_ldap"}))
		require.NoError(t, err)
		defer r.Body.Close()

		var raw map[string]json.RawMessage
		require.NoError(t, json.NewDecoder(r.Body).Decode(&raw))
		assert.Equal(t, []string{"rows"}, slices.Collect(maps.Keys(raw)))

		var rows []map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(raw["rows"], &rows))
		require.Len(t, rows, 1)

		row := rows[0]
		for _, key := range []string{"field", "applies_to", "owners", "source_kind", "sync_sources", "is_classification"} {
			assert.Contains(t, row, key)
		}
		assert.JSONEq(t, `["user"]`, string(row["applies_to"]))
		assert.JSONEq(t, `[]`, string(row["owners"]))
		assert.JSONEq(t, `["ldap"]`, string(row["sync_sources"]))
		assert.JSONEq(t, `"external"`, string(row["source_kind"]))
		assert.JSONEq(t, `false`, string(row["is_classification"]))
		assert.NotContains(t, row, "name_conflict")
	})

	t.Run("a system manager can read it, being read-only on User Management", func(t *testing.T) {
		th.LoginSystemManager(t)
		listing, resp, err := searchGlobalAttributes(t, th.SystemManagerClient, byToken(model.GlobalAttributeListingSearch{}))
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.Len(t, listing.Rows, 4)
	})

	t.Run("a regular user is refused", func(t *testing.T) {
		_, resp, err := searchGlobalAttributes(t, th.Client, byToken(model.GlobalAttributeListingSearch{}))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, "api.context.permissions.app_error")
	})

	t.Run("a request without a session is refused", func(t *testing.T) {
		_, resp, err := searchGlobalAttributes(t, th.CreateClient(), byToken(model.GlobalAttributeListingSearch{}))
		require.Error(t, err)
		CheckUnauthorizedStatus(t, resp)
	})

	t.Run("a role holding only one User Management read permission can read it", func(t *testing.T) {
		role, appErr := th.App.CreateRole(&model.Role{
			Name:        "ga_listing_" + strings.ToLower(model.NewId()[:8]),
			DisplayName: "ga listing reader",
			Permissions: []string{model.PermissionSysconsoleReadUserManagementUsers.Id},
		})
		require.Nil(t, appErr)
		_, appErr = th.App.UpdateUserRoles(th.Context, th.BasicUser2.Id, model.SystemUserRoleId+" "+role.Name, false)
		require.Nil(t, appErr)
		t.Cleanup(func() {
			_, _ = th.App.UpdateUserRoles(th.Context, th.BasicUser2.Id, model.SystemUserRoleId, false)
		})

		th.LoginBasic2(t)
		_, resp, err := searchGlobalAttributes(t, th.Client, byToken(model.GlobalAttributeListingSearch{}))
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		th.LoginBasic(t)
	})

	t.Run("an unrelated sysconsole read permission is not enough", func(t *testing.T) {
		role, appErr := th.App.CreateRole(&model.Role{
			Name:        "ga_listing_" + strings.ToLower(model.NewId()[:8]),
			DisplayName: "ga unrelated reader",
			Permissions: []string{model.PermissionSysconsoleReadReportingSiteStatistics.Id},
		})
		require.Nil(t, appErr)
		_, appErr = th.App.UpdateUserRoles(th.Context, th.BasicUser2.Id, model.SystemUserRoleId+" "+role.Name, false)
		require.Nil(t, appErr)
		t.Cleanup(func() {
			_, _ = th.App.UpdateUserRoles(th.Context, th.BasicUser2.Id, model.SystemUserRoleId, false)
		})

		th.LoginBasic2(t)
		_, resp, err := searchGlobalAttributes(t, th.Client, byToken(model.GlobalAttributeListingSearch{}))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		th.LoginBasic(t)
	})

	t.Run("a licence below Enterprise is refused with the generic endpoints' licence error", func(t *testing.T) {
		for name, license := range map[string]*model.License{
			"professional": model.NewTestLicenseSKU(model.LicenseShortSkuProfessional),
			"none":         nil,
		} {
			t.Run(name, func(t *testing.T) {
				if license == nil {
					require.Nil(t, th.App.Srv().RemoveLicense())
				} else {
					th.App.Srv().SetLicense(license)
				}
				t.Cleanup(func() {
					th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
				})

				_, resp, err := searchGlobalAttributes(t, th.SystemAdminClient, byToken(model.GlobalAttributeListingSearch{}))
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)
				CheckErrorID(t, err, "app.property.license_error")
			})
		}
	})

	t.Run("a non-admin without a licence is refused for permission, not licence", func(t *testing.T) {
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuProfessional))
		t.Cleanup(func() {
			th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		})

		_, resp, err := searchGlobalAttributes(t, th.Client, byToken(model.GlobalAttributeListingSearch{}))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, "api.context.permissions.app_error")
	})

	t.Run("invalid input is a bad request", func(t *testing.T) {
		for name, body := range map[string]string{
			"malformed JSON":          `{"term":`,
			"not JSON":                `term=abc`,
			"empty body":              ``,
			"wrong type for term":     `{"term":5}`,
			"term too long":           `{"term":"` + strings.Repeat("a", model.PropertyFieldNameMaxRunes+1) + `"}`,
			"unknown source":          `{"source":"bogus"}`,
			"source kind":             `{"source":"external"}`,
			"uppercase source":        `{"source":"LDAP"}`,
			"wrong type for source":   `{"source":["ldap"]}`,
			"unknown resource type":   `{"resource_type":"team"}`,
			"template resource":       `{"resource_type":"template"}`,
			"uppercase resource":      `{"resource_type":"User"}`,
			"wrong type for resource": `{"resource_type":["user"]}`,
		} {
			t.Run(name, func(t *testing.T) {
				_, resp, err := searchGlobalAttributes(t, th.SystemAdminClient, body)
				require.Error(t, err)
				CheckBadRequestStatus(t, resp)
				CheckErrorID(t, err, "api.context.invalid_body_param.app_error")
			})
		}
	})

	t.Run("an empty object lists everything", func(t *testing.T) {
		listing, resp, err := searchGlobalAttributes(t, th.SystemAdminClient, `{}`)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.GreaterOrEqual(t, len(listing.Rows), 4)
	})

	t.Run("the term matches ignoring case", func(t *testing.T) {
		listing, _, err := searchGlobalAttributes(t, th.SystemAdminClient, searchGlobalAttributesBody(t, model.GlobalAttributeListingSearch{Term: strings.ToUpper(token) + "_BRAVO"}))
		require.NoError(t, err)
		require.Len(t, listing.Rows, 1)
		assert.Equal(t, token+"_bravo", listing.Rows[0].Field.Name)
	})

	t.Run("the source filters the rows and combines with the term", func(t *testing.T) {
		listing, _, err := searchGlobalAttributes(t, th.SystemAdminClient, byToken(model.GlobalAttributeListingSearch{Source: model.GlobalAttributeSourceLDAP}))
		require.NoError(t, err)
		require.Len(t, listing.Rows, 1)
		assert.Equal(t, token+"_ldap_user", listing.Rows[0].Field.Name)

		listing, _, err = searchGlobalAttributes(t, th.SystemAdminClient, byToken(model.GlobalAttributeListingSearch{Source: model.GlobalAttributeSourceManaged}))
		require.NoError(t, err)
		names := make([]string, 0, len(listing.Rows))
		for _, row := range listing.Rows {
			names = append(names, row.Field.Name)
		}
		assert.Equal(t, []string{token + "_alpha", token + "_bravo", token + "_charlie"}, names)

		listing, _, err = searchGlobalAttributes(t, th.SystemAdminClient, searchGlobalAttributesBody(t, model.GlobalAttributeListingSearch{Term: token + "_bravo", Source: model.GlobalAttributeSourceLDAP}))
		require.NoError(t, err)
		assert.Empty(t, listing.Rows, "bravo is managed here, not LDAP-synced")

		listing, _, err = searchGlobalAttributes(t, th.SystemAdminClient, byToken(model.GlobalAttributeListingSearch{Source: model.GlobalAttributeSourcePlugin}))
		require.NoError(t, err)
		assert.Empty(t, listing.Rows)
	})

	t.Run("term, source and resource type filter together", func(t *testing.T) {
		listing, _, err := searchGlobalAttributes(t, th.SystemAdminClient, byToken(model.GlobalAttributeListingSearch{ResourceType: model.PropertyFieldObjectTypeUser}))
		require.NoError(t, err)
		require.Len(t, listing.Rows, 1)
		assert.Equal(t, token+"_ldap_user", listing.Rows[0].Field.Name)

		listing, _, err = searchGlobalAttributes(t, th.SystemAdminClient, byToken(model.GlobalAttributeListingSearch{Source: model.GlobalAttributeSourceLDAP, ResourceType: model.PropertyFieldObjectTypeUser}))
		require.NoError(t, err)
		require.Len(t, listing.Rows, 1)
		assert.Equal(t, token+"_ldap_user", listing.Rows[0].Field.Name)

		listing, _, err = searchGlobalAttributes(t, th.SystemAdminClient, byToken(model.GlobalAttributeListingSearch{Source: model.GlobalAttributeSourceManaged, ResourceType: model.PropertyFieldObjectTypeUser}))
		require.NoError(t, err)
		assert.Empty(t, listing.Rows, "the only user field is LDAP-synced")

		listing, _, err = searchGlobalAttributes(t, th.SystemAdminClient, byToken(model.GlobalAttributeListingSearch{ResourceType: model.PropertyFieldObjectTypeChannel}))
		require.NoError(t, err)
		assert.Empty(t, listing.Rows, "the templates are linked to nothing")
	})

	t.Run("a term with LIKE wildcards matches them literally", func(t *testing.T) {
		listing, _, err := searchGlobalAttributes(t, th.SystemAdminClient, searchGlobalAttributesBody(t, model.GlobalAttributeListingSearch{Term: "%"}))
		require.NoError(t, err)
		for _, row := range listing.Rows {
			assert.Contains(t, strings.ToLower(row.Field.Name+fmt.Sprint(row.Field.Attrs["display_name"])), "%")
		}
	})

	t.Run("a stored permissions object is withheld like the field endpoints withhold it from a v2 group", func(t *testing.T) {
		// access_control is a v3 group, so it serves the v2 shape only with the flag off.
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.PropertyFieldPermissionsV3 = false })
		defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.PropertyFieldPermissionsV3 = true })

		permissionsToken := "gaperm" + strings.ToLower(model.NewId()[:10])
		created, storeErr := th.App.Srv().Store().PropertyField().Create(&model.PropertyField{
			GroupID:    group.ID,
			Name:       permissionsToken,
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{
					Field: model.WriteOnly{Write: model.PermissionLevelSysadmin},
				},
				Grants: []model.Grant{{
					Identity: model.Identity{Type: model.PropertyOwnerTypeUser, ID: model.NewId()},
					Allow:    []string{model.PropertyActionValueWrite},
				}},
			},
		})
		require.NoError(t, storeErr)
		require.NotNil(t, created.Permissions)

		listing, resp, err := searchGlobalAttributes(t, th.SystemAdminClient, searchGlobalAttributesBody(t, model.GlobalAttributeListingSearch{Term: permissionsToken}))
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Len(t, listing.Rows, 1)
		assert.Equal(t, created.ID, listing.Rows[0].Field.ID)
		assert.Nil(t, listing.Rows[0].Field.Permissions)
	})

	t.Run("only POST is routed", func(t *testing.T) {
		r, err := th.SystemAdminClient.DoAPIRequestWithHeaders(context.Background(), http.MethodGet, th.SystemAdminClient.APIURL+globalAttributesSearchRoute, "", nil)
		if r != nil {
			defer r.Body.Close()
			assert.Equal(t, http.StatusNotFound, r.StatusCode, "the router answers an unrouted method like an unknown path")
		}
		require.Error(t, err)
	})
}

func TestSearchGlobalAttributeListingReturnsEveryRow(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	t.Cleanup(func() { _ = th.App.Srv().RemoveLicense() })

	token := "ga" + strings.ToLower(model.NewId()[:10])
	names := make([]string, model.AccessControlGroupFieldLimit)
	for i := range names {
		names[i] = fmt.Sprintf("t%03d", i)
	}
	seedListingTemplates(t, th, token, names...)

	listing, resp, err := searchGlobalAttributes(t, th.SystemAdminClient, searchGlobalAttributesBody(t, model.GlobalAttributeListingSearch{Term: token}))
	require.NoError(t, err)
	CheckOKStatus(t, resp)
	require.Len(t, listing.Rows, len(names))
	for i, row := range listing.Rows {
		assert.Equal(t, token+"_"+names[i], row.Field.Name)
	}
}

func TestSearchGlobalAttributeListingClassificationGating(t *testing.T) {
	th := Setup(t).InitBasic(t)
	t.Cleanup(func() { _ = th.App.Srv().RemoveLicense() })

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	classification, err := th.App.Srv().Store().PropertyField().Create(&model.PropertyField{
		GroupID:    group.ID,
		Name:       "classification",
		Type:       model.PropertyFieldTypeRank,
		ObjectType: model.PropertyFieldObjectTypeTemplate,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	require.NoError(t, err)

	search := func(tb testing.TB) *model.GlobalAttributeListing {
		listing, _, err := searchGlobalAttributes(tb, th.SystemAdminClient, `{"term":"classification"}`)
		require.NoError(tb, err)
		return listing
	}

	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	assert.Empty(t, search(t).Rows, "Classification Markings needs Enterprise Advanced")

	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	listing := search(t)
	require.Len(t, listing.Rows, 1)
	assert.Equal(t, classification.ID, listing.Rows[0].Field.ID)
	assert.True(t, listing.Rows[0].IsClassification)
}

func TestSearchGlobalAttributeListingResourceTypeGating(t *testing.T) {
	t.Setenv("MM_FEATUREFLAGS_CHANNELATTRIBUTES", "true")
	t.Setenv("MM_FEATUREFLAGS_POSTATTRIBUTES", "false")
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.ChannelAttributes = true
		cfg.FeatureFlags.PostAttributes = false
	}).InitBasic(t)
	t.Cleanup(func() { _ = th.App.Srv().RemoveLicense() })

	token := "ga" + strings.ToLower(model.NewId()[:10])
	template := seedListingTemplates(t, th, token, "linked")[0]
	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	for _, objectType := range []string{model.PropertyFieldObjectTypeChannel, model.PropertyFieldObjectTypePost} {
		for _, linked := range []bool{false, true} {
			field := &model.PropertyField{
				GroupID:    group.ID,
				Name:       token + "_" + objectType + "_" + strconv.FormatBool(linked),
				Type:       model.PropertyFieldTypeText,
				ObjectType: objectType,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
			}
			if linked {
				field.LinkedFieldID = &template.ID
			}
			_, err := th.App.Srv().Store().PropertyField().Create(field)
			require.NoError(t, err)
		}
	}

	search := func(tb testing.TB, resourceType string) []string {
		tb.Helper()
		listing, resp, err := searchGlobalAttributes(tb, th.SystemAdminClient, searchGlobalAttributesBody(tb, model.GlobalAttributeListingSearch{Term: token, ResourceType: resourceType}))
		require.NoError(tb, err)
		CheckOKStatus(tb, resp)
		names := make([]string, 0, len(listing.Rows))
		for _, row := range listing.Rows {
			names = append(names, row.Field.Name)
		}
		return names
	}

	t.Run("a type the server does not offer lists nothing, though fields of it exist", func(t *testing.T) {
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
		assert.Empty(t, search(t, model.PropertyFieldObjectTypeChannel), "channel attributes need Enterprise Advanced")
		assert.Empty(t, search(t, model.PropertyFieldObjectTypePost), "post attributes need the PostAttributes flag")

		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		assert.Empty(t, search(t, model.PropertyFieldObjectTypePost), "post attributes need the PostAttributes flag")
	})

	t.Run("an offered type lists its unlinked fields and the templates linked to it", func(t *testing.T) {
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		assert.Equal(t, []string{token + "_channel_false", template.Name}, search(t, model.PropertyFieldObjectTypeChannel))
	})
}

const globalAttributesOrderRoute = "/properties/groups/access_control/attributes/order"

func TestReorderGlobalAttributes(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) { cfg.FeatureFlags.PropertyFieldPermissionsV3 = true }).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	t.Cleanup(func() { _ = th.App.Srv().RemoveLicense() })

	token := "ord" + strings.ToLower(model.NewId()[:10])
	seedListingTemplates(t, th, token, "alpha", "bravo")

	listing, resp, err := searchGlobalAttributes(t, th.SystemAdminClient, searchGlobalAttributesBody(t, model.GlobalAttributeListingSearch{}))
	require.NoError(t, err)
	CheckOKStatus(t, resp)
	require.GreaterOrEqual(t, len(listing.Rows), 2)

	original := make([]string, len(listing.Rows))
	for i, row := range listing.Rows {
		original[i] = row.Field.ID
	}
	reversed := slices.Clone(original)
	slices.Reverse(reversed)

	putOrder := func(tb testing.TB, client *model.Client4, ids []string) (*model.GlobalAttributeListing, *model.Response, error) {
		tb.Helper()
		body, marshalErr := json.Marshal(model.GlobalAttributeListingOrder{Order: ids})
		require.NoError(tb, marshalErr)
		r, putErr := client.DoAPIPut(context.Background(), globalAttributesOrderRoute, string(body))
		if putErr != nil {
			if r != nil && r.Body != nil {
				r.Body.Close()
			}
			return nil, model.BuildResponse(r), putErr
		}
		defer r.Body.Close()
		return model.DecodeJSONFromResponse[*model.GlobalAttributeListing](r)
	}

	t.Cleanup(func() {
		_, _, _ = putOrder(t, th.SystemAdminClient, original)
	})

	t.Run("a system admin saves the order and search returns it", func(t *testing.T) {
		saved, putResp, putErr := putOrder(t, th.SystemAdminClient, reversed)
		require.NoError(t, putErr)
		CheckOKStatus(t, putResp)
		got := make([]string, len(saved.Rows))
		for i, row := range saved.Rows {
			got[i] = row.Field.ID
		}
		assert.Equal(t, reversed, got)

		again, searchResp, searchErr := searchGlobalAttributes(t, th.SystemAdminClient, searchGlobalAttributesBody(t, model.GlobalAttributeListingSearch{}))
		require.NoError(t, searchErr)
		CheckOKStatus(t, searchResp)
		got = make([]string, len(again.Rows))
		for i, row := range again.Rows {
			got[i] = row.Field.ID
		}
		assert.Equal(t, reversed, got)
	})

	t.Run("a system manager cannot reorder", func(t *testing.T) {
		th.LoginSystemManager(t)
		_, putResp, putErr := putOrder(t, th.SystemManagerClient, original)
		require.Error(t, putErr)
		CheckForbiddenStatus(t, putResp)
	})

	t.Run("a partial list is a conflict", func(t *testing.T) {
		_, putResp, putErr := putOrder(t, th.SystemAdminClient, original[:len(original)-1])
		require.Error(t, putErr)
		require.Equal(t, http.StatusConflict, putResp.StatusCode)
	})

	t.Run("an unknown id is a conflict", func(t *testing.T) {
		bogus := slices.Clone(original)
		bogus[0] = model.NewId()
		_, putResp, putErr := putOrder(t, th.SystemAdminClient, bogus)
		require.Error(t, putErr)
		require.Equal(t, http.StatusConflict, putResp.StatusCode)
	})

	t.Run("a repeated id is a bad request", func(t *testing.T) {
		repeated := slices.Clone(original)
		repeated[1] = repeated[0]
		_, putResp, putErr := putOrder(t, th.SystemAdminClient, repeated)
		require.Error(t, putErr)
		CheckBadRequestStatus(t, putResp)
	})

	t.Run("a basic user cannot reorder", func(t *testing.T) {
		_, putResp, putErr := putOrder(t, th.Client, original)
		require.Error(t, putErr)
		CheckForbiddenStatus(t, putResp)
	})
}

func TestReorderGlobalAttributesEvents(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) { cfg.FeatureFlags.PropertyFieldPermissionsV3 = true }).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	t.Cleanup(func() { _ = th.App.Srv().RemoveLicense() })

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	token := "evt" + strings.ToLower(model.NewId()[:10])
	for _, name := range []string{"template", "user_a", "user_b"} {
		objectType := model.PropertyFieldObjectTypeUser
		if name == "template" {
			objectType = model.PropertyFieldObjectTypeTemplate
		}
		_, err := th.App.Srv().Store().PropertyField().Create(&model.PropertyField{
			GroupID:    group.ID,
			Name:       token + "_" + name,
			Type:       model.PropertyFieldTypeText,
			ObjectType: objectType,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		require.NoError(t, err)
	}

	listing, resp, err := searchGlobalAttributes(t, th.SystemAdminClient, searchGlobalAttributesBody(t, model.GlobalAttributeListingSearch{}))
	require.NoError(t, err)
	CheckOKStatus(t, resp)

	ids := make([]string, len(listing.Rows))
	userRows := map[string]bool{}
	for i, row := range listing.Rows {
		ids[i] = row.Field.ID
		userRows[row.Field.ID] = row.Field.ObjectType == model.PropertyFieldObjectTypeUser
	}
	require.GreaterOrEqual(t, len(ids), 3)

	put := func(order []string, connectionID string) {
		t.Helper()
		body, marshalErr := json.Marshal(model.GlobalAttributeListingOrder{Order: order})
		require.NoError(t, marshalErr)
		headers := map[string]string{}
		if connectionID != "" {
			headers[model.ConnectionId] = connectionID
		}
		r, putErr := th.SystemAdminClient.DoAPIRequestWithHeaders(context.Background(), http.MethodPut, globalAttributesOrderRoute, string(body), headers)
		require.NoError(t, putErr)
		r.Body.Close()
	}
	// Numbers every row, so the reorder below moves each of them.
	put(ids, "")

	connect := func() (*model.WebSocketClient, string) {
		t.Helper()
		wsClient, wsErr := th.CreateWebSocketClientWithClient(th.SystemAdminClient)
		require.NoError(t, wsErr)
		wsClient.Listen()
		t.Cleanup(wsClient.Close)
		select {
		case hello := <-wsClient.EventChannel:
			require.Equal(t, model.WebsocketEventHello, hello.EventType())
			connectionID, _ := hello.GetData()["connection_id"].(string)
			require.NotEmpty(t, connectionID)
			return wsClient, connectionID
		case <-time.After(5 * time.Second):
			require.FailNow(t, "hello event was not received")
			return nil, ""
		}
	}
	clientA, connectionA := connect()
	clientB, _ := connect()

	// collect reads a client's events until it has seen wantUpdated distinct
	// property_field_updated rows and wantCPA distinct CPA rows, then keeps
	// reading briefly so an event that should not arrive has the time to.
	collect := func(client *model.WebSocketClient, wantUpdated, wantCPA int) (updated, cpa map[string]bool) {
		t.Helper()
		updated, cpa = map[string]bool{}, map[string]bool{}
		deadline := time.After(5 * time.Second)
		var settle <-chan time.Time
		for {
			if settle == nil && len(updated) >= wantUpdated && len(cpa) >= wantCPA {
				settle = time.After(500 * time.Millisecond)
			}
			select {
			case event := <-client.EventChannel:
				switch event.EventType() {
				case model.WebsocketEventPropertyFieldUpdated:
					var field model.PropertyField
					require.NoError(t, json.Unmarshal([]byte(event.GetData()["property_field"].(string)), &field))
					updated[field.ID] = true
				case model.WebsocketEventCPAFieldUpdated:
					field, ok := event.GetData()["field"].(map[string]any)
					require.True(t, ok)
					cpa[field["id"].(string)] = true
				}
			case <-settle:
				return updated, cpa
			case <-deadline:
				return updated, cpa
			}
		}
	}

	rotated := append(slices.Clone(ids[1:]), ids[0])
	put(rotated, connectionA)

	userCount := 0
	for _, isUser := range userRows {
		if isUser {
			userCount++
		}
	}
	updatedB, cpaB := collect(clientB, len(ids), userCount)
	assert.Len(t, updatedB, len(ids), "the other connection gets property_field_updated for every written row")
	assert.Len(t, cpaB, userCount, "and the CPA event for every written user row")
	for id := range cpaB {
		assert.True(t, userRows[id])
	}

	updatedA, cpaA := collect(clientA, 0, userCount)
	assert.Empty(t, updatedA, "the requesting connection does not get property_field_updated")
	assert.Len(t, cpaA, userCount, "but does get the CPA event")
}

func TestPatchSortOrderStillNeedsFieldWrite(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) { cfg.FeatureFlags.PropertyFieldPermissionsV3 = true }).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	t.Cleanup(func() { _ = th.App.Srv().RemoveLicense() })

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	field, err := th.App.Srv().Store().PropertyField().Create(&model.PropertyField{
		GroupID:    group.ID,
		Name:       "owned" + strings.ToLower(model.NewId()[:10]),
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs:      model.StringInterface{model.PropertyAttrsSourcePluginID: "listing-plugin", model.PropertyAttrsProtected: true, model.PropertyFieldAttrSortOrder: float64(1)},
		Permissions: &model.Permissions{
			Restrictions: &model.Restrictions{
				Field:  model.WriteOnly{Write: model.PermissionLevelNone},
				Value:  model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelNone},
				Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelNone},
			},
		},
	})
	require.NoError(t, err)

	_, resp, patchErr := th.SystemAdminClient.PatchPropertyField(context.Background(), group.Name, model.PropertyFieldObjectTypeUser, field.ID, &model.PropertyFieldPatch{
		Attrs: &model.StringInterface{model.PropertyFieldAttrSortOrder: float64(9)},
	})
	require.Error(t, patchErr)
	CheckForbiddenStatus(t, resp)

	stored, getErr := th.App.Srv().Store().PropertyField().Get(th.Context, group.ID, field.ID)
	require.NoError(t, getErr)
	assert.EqualValues(t, float64(1), stored.Attrs[model.PropertyFieldAttrSortOrder])
}
