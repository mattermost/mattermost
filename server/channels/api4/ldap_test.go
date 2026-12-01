// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

var spPrivateKey = `-----BEGIN PRIVATE KEY-----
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
kSU80FrXITorOgZogkDk0FVpJA3qvQ==
-----END PRIVATE KEY-----`

var spPublicCertificate = `-----BEGIN CERTIFICATE-----
MIIFijCCA3KgAwIBAgIJAIRQ3EwrvOprMA0GCSqGSIb3DQEBCwUAMFwxCzAJBgNV
BAYTAlVTMRIwEAYDVQQHDAlQYWxvIEFsdG8xEzARBgNVBAoMCk1hdHRlcm1vc3Qx
DzANBgNVBAsMBkRldk9wczETMBEGA1UEAwwKY2xpZW50LmNvbTAeFw0xOTA5MTIx
NzM1MzdaFw0yOTA5MDkxNzM1MzdaMFwxCzAJBgNVBAYTAlVTMRIwEAYDVQQHDAlQ
YWxvIEFsdG8xEzARBgNVBAoMCk1hdHRlcm1vc3QxDzANBgNVBAsMBkRldk9wczET
MBEGA1UEAwwKY2xpZW50LmNvbTCCAiIwDQYJKoZIhvcNAQEBBQADggIPADCCAgoC
ggIBANtVtR87yAUOCrHDdnuBfmVrJMopdBPrbeHR5Qdej3mMh0CkzIJ2FFihjP05
S+jTVpDRTIStzJYpQkTcTRgQ/8yO8EZMh6aaSP81Ba0uojFlkWeXy5VybmA9ZMmA
SHPL2Lj8Pj2qiVhqQk5WQr5+cBZTMiI7kYgzoi3zO4Mgr1ryWcsroIZaFZQNHyzq
eXE6aIbfYtEo8A4muXE09sMk7lJX9aS17/VR1UJH1xbkWugnlp79xQSkx42mIUwJ
zj2AM8Q4s5MCuhizVs6FLiYYCuU7RZlTPftzJlKj8y1YmjZjtuRV6MC3ql0xya9g
3LnJ12uyUD7Q6K15lLh03TW0drhCIRo1Vn4N0pZ+kkViqpU02r9gy95SOTshuecm
nP7KU5zzM2d6iLATkIj6aYWnRfT5m3UgkPsFdkTDfsmGT5h4F1BSeQc9YoePh2Qo
+l+M9f8rWvYbUJjuIMbdXV8+wgUB8JS8ttYf33iFp7PP1T6Fe7z0uaGcqrrfx8N2
4ZgpA7JjPz8GxDUxA/mQKsODkeGepTH90QISUWUcKerdn+AehA6JzEDx/UZ4IOIg
TZUVhlFAsMvbWVv2jNAEVstll8ZosaZQ+F5xDRGtD9bhg82EG/JcQs6MKwN+7qW2
ehvoTwu7Huw2iEW4tpiDQDMNF97OFTRGpZdREqWmKobSpqhbAgMBAAGjTzBNMBIG
A1UdEwEB/wQIMAYBAf8CAQAwNwYDVR0RBDAwLoIOd3d3LmNsaWVudC5jb22CEGFk
bWluLmNsaWVudC5jb22HBMCoAQqHBAoAAOowDQYJKoZIhvcNAQELBQADggIBAFEI
D1ySRS+lQYVm24PPIUH5OmBEJUsVKI/zUXEQ4hdqEqN4UA3NGKkujajTz2fStaOj
LfGDup1ZQRYG6VVvNwbZHX9G9mb8TyZ12XFLVjPTbxoG+NZb3ipue9S6qZcT9WEF
sjaXhkVNhhVc1GOMnv/FNiclLPWLMnR8WST+Y+WSsT59wP40kJynaT7wQt2TmImg
kQfM69jQNgAkyrFwO8y1YcnH7Avrw9YvzhUWG2FfNCTTVNb+StxNtqGwvDV33iZ2
bBUWIy2fsNUA4tUYK31Ye6thJiKmvy/LqVJ415gPsI3zHzTCLU/GBUCNCNnEDnhU
KO2K3mk1wK3sshMGcda/Xz2a9TfkIxs0pkenS57bZ8xT7mxBzXsZGm7Mnb2fujmX
fBEyxQ2ot0Nl9Lp26WrBjQZojJ10Ic2IRxU3spC/FYK7BenQEAdnNHkyQ3lowAto
NpOL+j+1ooksPQbp4DeIBbrZDNKvFot+ja2aDJ738sgXf8ht7kGXA5DPNtPLsmUr
wpZrhxKD6pXVPhA6EeG2efdUP1ODslmehl4t2yX+FqHChnl7E012W8Cf0Ugybp1t
15IXg8GxCRENSNAwpOvTMkoonHqNvBkaCDZHtxeyJMJWQW1B0Xek1JY3CNHvnY7I
MCOV5SHi05kD42JSSbmw190VAa4QRGikaeWRhDsj
-----END CERTIFICATE-----`

func TestTestLdap(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		resp, err := client.TestLdap(context.Background())
		CheckNotImplementedStatus(t, resp)
		require.Error(t, err)
		CheckErrorID(t, err, "api.ldap_groups.license_error")
	})
	th.App.Srv().SetLicense(model.NewTestLicense("ldap_groups"))

	resp, err := th.Client.TestLdap(context.Background())
	CheckForbiddenStatus(t, resp)
	require.Error(t, err)
	CheckErrorID(t, err, "api.context.permissions.app_error")

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		resp, err = client.TestLdap(context.Background())
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		require.Error(t, err)
		CheckErrorID(t, err, "ent.ldap.disabled.app_error")
	})
}

func TestSyncLdap(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		resp, err := client.TestLdap(context.Background())
		CheckNotImplementedStatus(t, resp)
		require.Error(t, err)
		CheckErrorID(t, err, "api.ldap_groups.license_error")
	})

	th.App.Srv().SetLicense(model.NewTestLicense("ldap_groups"))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.LdapSettings.EnableSync = true
	})

	ldapMock := &mocks.LdapInterface{}
	ldapMock.On(
		"StartSynchronizeJob",
		mock.AnythingOfType("*request.Context"),
		false,
	).Return(nil, nil)
	th.App.Channels().Ldap = ldapMock

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, err := client.SyncLdap(context.Background())
		require.NoError(t, err)
	})

	resp, err := th.Client.SyncLdap(context.Background())
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)
}

func hcPostRaw(ctx context.Context, client *model.Client4, url, body string) (*model.Response, error) {
	r, err := client.DoAPIPost(ctx, url, body)
	if r == nil {
		return nil, err
	}
	return model.BuildResponse(r), err
}

func TestHC_LdapTestConnectionLicenseAndPermission(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	ctx := context.Background()
	url := "/ldap/test_connection"

	// No license: 501 before the permission check, even for a non-admin.
	for _, client := range []*model.Client4{th.SystemAdminClient, th.Client} {
		resp, err := hcPostRaw(ctx, client, url, "{}")
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		CheckErrorID(t, err, "api.ldap_groups.license_error")
	}

	// License without the LDAP feature is rejected too.
	lic := model.NewTestLicense()
	lic.Features.LDAP = model.NewPointer(false)
	th.App.Srv().SetLicense(lic)
	resp, err := hcPostRaw(ctx, th.SystemAdminClient, url, "{}")
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
	CheckErrorID(t, err, "api.ldap_groups.license_error")

	// Licensed: non-admin gets 403, also before the body is parsed.
	th.App.Srv().SetLicense(model.NewTestLicense("ldap"))
	for _, body := range []string{"{}", "{not json"} {
		resp, err = hcPostRaw(ctx, th.Client, url, body)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, "api.context.permissions.app_error")
	}
}

func TestHC_LdapTestConnectionInvalidBody(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	ctx := context.Background()
	th.App.Srv().SetLicense(model.NewTestLicense("ldap"))

	for _, body := range []string{"{not json", "", `{"LdapServer": 5}`} {
		resp, err := hcPostRaw(ctx, th.SystemAdminClient, "/ldap/test_connection", body)
		require.Error(t, err, body)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "api.context.invalid_body_param.app_error")
	}
}

func TestHC_LdapTestConnectionReachesApp(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	ctx := context.Background()
	th.App.Srv().SetLicense(model.NewTestLicense("ldap"))

	// Valid body, licensed admin: the app layer answers with its own error id
	// (no enterprise implementation), proving the handler decoded and delegated.
	resp, err := hcPostRaw(ctx, th.SystemAdminClient, "/ldap/test_connection", `{"LdapServer":"ldap.example.com"}`)
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
	CheckErrorID(t, err, "ent.ldap.disabled.app_error")

	// App errors are propagated: changing the server without re-entering the
	// bind password is a 400 from the app layer.
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.LdapSettings.BindPassword = "secret"
		*cfg.LdapSettings.LdapServer = "ldap.saved.example.com"
	})
	resp, err = hcPostRaw(ctx, th.SystemAdminClient, "/ldap/test_connection", `{"LdapServer":"other.example.com"}`)
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)
	CheckErrorID(t, err, "api.ldap.test.reenter_password")
}

func TestHC_LdapDiagnosticsLicenseAndPermission(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	ctx := context.Background()
	url := "/ldap/test_diagnostics?test=filters"

	// No license: 501 before anything else, even for a non-admin.
	resp, err := hcPostRaw(ctx, th.SystemAdminClient, url, "{}")
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
	CheckErrorID(t, err, "api.ldap_groups.license_error")
	resp, err = hcPostRaw(ctx, th.Client, url, "{}")
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
	CheckErrorID(t, err, "api.ldap_groups.license_error")

	// A license without the LDAP feature is also rejected.
	lic := model.NewTestLicense()
	lic.Features.LDAP = model.NewPointer(false)
	th.App.Srv().SetLicense(lic)
	resp, err = hcPostRaw(ctx, th.SystemAdminClient, url, "{}")
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
	CheckErrorID(t, err, "api.ldap_groups.license_error")

	// Licensed: non-admin gets 403.
	th.App.Srv().SetLicense(model.NewTestLicense("ldap"))
	resp, err = hcPostRaw(ctx, th.Client, url, "{}")
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)
	CheckErrorID(t, err, "api.context.permissions.app_error")

	// Permission is checked before parameter validation.
	resp, err = hcPostRaw(ctx, th.Client, "/ldap/test_diagnostics", "{")
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)
}

func TestHC_LdapDiagnosticsInvalidRequest(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	ctx := context.Background()
	th.App.Srv().SetLicense(model.NewTestLicense("ldap"))

	func(t *testing.T, client *model.Client4) {
		for _, url := range []string{
			"/ldap/test_diagnostics",
			"/ldap/test_diagnostics?test=",
			"/ldap/test_diagnostics?test=bogus",
			"/ldap/test_diagnostics?test=FILTERS",
		} {
			resp, err := hcPostRaw(ctx, client, url, "{}")
			require.Error(t, err, url)
			CheckBadRequestStatus(t, resp)
			CheckErrorID(t, err, "api.context.invalid_body_param.app_error")
		}

		// Valid test type but malformed body.
		resp, err := hcPostRaw(ctx, client, "/ldap/test_diagnostics?test=filters", "{not json")
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "api.context.invalid_body_param.app_error")
	}(t, th.SystemAdminClient)
}

func TestHC_LdapDiagnosticsValidTypesReachApp(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	ctx := context.Background()
	th.App.Srv().SetLicense(model.NewTestLicense("ldap"))

	// Without the enterprise implementation the app layer answers 501
	// with its own error id, proving validation and decoding passed.
	func(t *testing.T, client *model.Client4) {
		for _, tt := range []model.LdapDiagnosticTestType{
			model.LdapDiagnosticTestTypeFilters,
			model.LdapDiagnosticTestTypeAttributes,
			model.LdapDiagnosticTestTypeGroupAttributes,
		} {
			resp, err := hcPostRaw(ctx, client, "/ldap/test_diagnostics?test="+string(tt), `{"LdapServer":"ldap.example.com"}`)
			require.Error(t, err, string(tt))
			CheckNotImplementedStatus(t, resp)
			CheckErrorID(t, err, "ent.ldap.disabled.app_error")
		}
	}(t, th.SystemAdminClient)
}

func TestHC_LdapDiagnosticsReenterPassword(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	ctx := context.Background()
	th.App.Srv().SetLicense(model.NewTestLicense("ldap"))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.LdapSettings.BindPassword = "secret"
		*cfg.LdapSettings.LdapServer = "ldap.saved.example.com"
	})

	// Changing the server without re-entering the bind password is a 400
	// returned through the handler's appErr branch.
	resp, err := hcPostRaw(ctx, th.SystemAdminClient, "/ldap/test_diagnostics?test=filters", `{"LdapServer":"other.example.com"}`)
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)
	CheckErrorID(t, err, "api.ldap.test.reenter_password")
}

func TestGetLdapGroups(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	_, resp, err := th.Client.GetLdapGroups(context.Background())
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, resp, err := client.GetLdapGroups(context.Background())
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})
}

func TestLinkLdapGroup(t *testing.T) {
	mainHelper.Parallel(t)
	const entryUUID string = "foo"

	th := Setup(t)

	_, resp, err := th.Client.LinkLdapGroup(context.Background(), entryUUID)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	_, resp, err = th.SystemAdminClient.LinkLdapGroup(context.Background(), entryUUID)
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
}

func TestUnlinkLdapGroup(t *testing.T) {
	mainHelper.Parallel(t)
	const entryUUID string = "foo"

	th := Setup(t)

	_, resp, err := th.Client.UnlinkLdapGroup(context.Background(), entryUUID)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	_, resp, err = th.SystemAdminClient.UnlinkLdapGroup(context.Background(), entryUUID)
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
}

func TestMigrateIdLdap(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	resp, err := th.Client.MigrateIdLdap(context.Background(), "objectGUID")
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		resp, err = client.MigrateIdLdap(context.Background(), "")
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		resp, err = client.MigrateIdLdap(context.Background(), "objectGUID")
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})
}

func TestUploadPublicCertificate(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	_, err := th.Client.UploadLdapPublicCertificate(context.Background(), []byte(spPublicCertificate))
	require.Error(t, err, "Should have failed. No System Admin privileges")

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, err = client.UploadLdapPublicCertificate(context.Background(), []byte(spPrivateKey))
		require.NoErrorf(t, err, "Should have passed. System Admin privileges %v", err)
	})

	_, err = th.Client.DeleteLdapPublicCertificate(context.Background())
	require.Error(t, err, "Should have failed. No System Admin privileges")

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, err := client.DeleteLdapPublicCertificate(context.Background())
		require.NoError(t, err, "Should have passed. System Admin privileges")
	})
}

func TestUploadPrivateCertificate(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	_, err := th.Client.UploadLdapPrivateCertificate(context.Background(), []byte(spPrivateKey))
	require.Error(t, err, "Should have failed. No System Admin privileges")

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, err = client.UploadLdapPrivateCertificate(context.Background(), []byte(spPrivateKey))
		require.NoErrorf(t, err, "Should have passed. System Admin privileges %v", err)
	})

	_, err = th.Client.DeleteLdapPrivateCertificate(context.Background())
	require.Error(t, err, "Should have failed. No System Admin privileges")

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, err := client.DeleteLdapPrivateCertificate(context.Background())
		require.NoErrorf(t, err, "Should have passed. System Admin privileges %v", err)
	})
}

func TestAddUserToGroupSyncables(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	resp, err := th.Client.AddUserToGroupSyncables(context.Background(), th.BasicUser.Id)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	resp, err = th.SystemAdminClient.AddUserToGroupSyncables(context.Background(), "invalid-user-id")
	require.Error(t, err)
	CheckNotFoundStatus(t, resp)

	resp, err = th.SystemAdminClient.AddUserToGroupSyncables(context.Background(), th.BasicUser.Id)
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)

	id := model.NewId()
	user := &model.User{
		Email:       "test@localhost",
		Username:    model.NewUsername(),
		AuthData:    &id,
		AuthService: model.UserAuthServiceLdap,
	}
	user, err = th.App.Srv().Store().User().Save(th.Context, user)
	require.NoError(t, err)

	resp, err = th.SystemAdminClient.AddUserToGroupSyncables(context.Background(), user.Id)
	require.NoError(t, err)
	CheckOKStatus(t, resp)

	t.Run("should sync SAML users when SamlSettings.EnableSyncWithLdap is true", func(t *testing.T) {
		id = model.NewId()
		user = &model.User{
			Email:       "test123@localhost",
			Username:    model.NewUsername(),
			AuthData:    &id,
			AuthService: model.UserAuthServiceSaml,
		}
		user, err = th.App.Srv().Store().User().Save(th.Context, user)
		require.NoError(t, err)

		resp, err = th.Client.AddUserToGroupSyncables(context.Background(), user.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.SamlSettings.EnableSyncWithLdap = true
		})

		resp, err = th.SystemAdminClient.AddUserToGroupSyncables(context.Background(), user.Id)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})
}
