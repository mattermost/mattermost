// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"errors"
	"mime/multipart"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/config"
	einterfacesmocks "github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func newTestMultipartFileHeader(t *testing.T, filename string, content []byte) *multipart.FileHeader {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("certificate", filename)
	require.NoError(t, err)
	_, err = part.Write(content)
	require.NoError(t, err)
	require.NoError(t, w.Close())

	form, err := multipart.NewReader(&buf, w.Boundary()).ReadForm(1024 * 1024)
	require.NoError(t, err)
	t.Cleanup(func() { _ = form.RemoveAll() })
	return form.File["certificate"][0]
}

func TestConfigMutatorsBroadcastAndErrorPropagation(t *testing.T) {
	mainHelper.Parallel(t)

	const testKeyName = "test-pub.asc"

	tests := []struct {
		name  string
		setup func(*testing.T, *App)
		call  func(*testing.T, request.CTX, *App) error
	}{
		{
			name: "AddAuditLogCertificate",
			call: func(t *testing.T, rctx request.CTX, a *App) error {
				fh := newTestMultipartFileHeader(t, AuditCertificateFilename, []byte("audit-cert"))
				if appErr := a.AddAuditLogCertificate(rctx, fh); appErr != nil {
					return appErr
				}
				return nil
			},
		},
		{
			name: "RemoveAuditLogCertificate",
			setup: func(t *testing.T, a *App) {
				require.NoError(t, a.Srv().platform.SetConfigFile(AuditCertificateFilename, []byte("audit-cert")))
			},
			call: func(_ *testing.T, rctx request.CTX, a *App) error {
				if appErr := a.RemoveAuditLogCertificate(rctx); appErr != nil {
					return appErr
				}
				return nil
			},
		},
		{
			name: "AddLdapPublicCertificate",
			call: func(t *testing.T, _ request.CTX, a *App) error {
				fh := newTestMultipartFileHeader(t, model.LdapPublicCertificateName, []byte("ldap-pub"))
				if appErr := a.AddLdapPublicCertificate(fh); appErr != nil {
					return appErr
				}
				return nil
			},
		},
		{
			name: "AddLdapPrivateCertificate",
			call: func(t *testing.T, _ request.CTX, a *App) error {
				fh := newTestMultipartFileHeader(t, model.LdapPrivateKeyName, []byte("ldap-priv"))
				if appErr := a.AddLdapPrivateCertificate(fh); appErr != nil {
					return appErr
				}
				return nil
			},
		},
		{
			name: "RemoveLdapPublicCertificate",
			setup: func(t *testing.T, a *App) {
				require.NoError(t, a.Srv().platform.SetConfigFile(model.LdapPublicCertificateName, []byte("ldap-pub")))
			},
			call: func(_ *testing.T, _ request.CTX, a *App) error {
				if appErr := a.RemoveLdapPublicCertificate(); appErr != nil {
					return appErr
				}
				return nil
			},
		},
		{
			name: "RemoveLdapPrivateCertificate",
			setup: func(t *testing.T, a *App) {
				require.NoError(t, a.Srv().platform.SetConfigFile(model.LdapPrivateKeyName, []byte("ldap-priv")))
			},
			call: func(_ *testing.T, _ request.CTX, a *App) error {
				if appErr := a.RemoveLdapPrivateCertificate(); appErr != nil {
					return appErr
				}
				return nil
			},
		},
		{
			name: "AddPublicKey",
			call: func(_ *testing.T, _ request.CTX, a *App) error {
				return a.AddPublicKey(testKeyName, bytes.NewReader(mattermostPluginPublicKey))
			},
		},
		{
			name: "DeletePublicKey",
			setup: func(t *testing.T, a *App) {
				require.NoError(t, a.Srv().platform.SetConfigFile(testKeyName, mattermostPluginPublicKey))
			},
			call: func(_ *testing.T, _ request.CTX, a *App) error {
				return a.DeletePublicKey(testKeyName)
			},
		},
	}

	newApp := func(t *testing.T, th *TestHelper, failSave bool) (*App, *einterfacesmocks.ClusterInterface) {
		t.Helper()
		baseCfg := th.App.Config().Clone()
		*baseCfg.LdapSettings.PublicCertificateFile = model.LdapPublicCertificateName
		*baseCfg.LdapSettings.PrivateKeyFile = model.LdapPrivateKeyName
		*baseCfg.ExperimentalAuditSettings.Certificate = AuditCertificateFilename
		baseCfg.PluginSettings.SignaturePublicKeyFiles = []string{testKeyName}
		*baseCfg.EmailSettings.PushNotificationServer = "https://global.push.mattermost.com"

		memStore, err := config.NewMemoryStoreWithOptions(&config.MemoryStoreOptions{InitialConfig: baseCfg})
		require.NoError(t, err)
		var backing config.BackingStore = memStore
		if failSave {
			backing = &failingSetBackingStore{
				BackingStore: memStore,
				setErr:       errors.New("simulated save config failure"),
			}
		}
		cfgStore, err := config.NewStoreFromBacking(backing, nil, false)
		require.NoError(t, err)

		srv, err := NewServer(
			ConfigStore(cfgStore),
			StoreOverride(th.Store),
			SkipPostInitialization(),
			DisableGlobalLogger(),
		)
		require.NoError(t, err)
		t.Cleanup(srv.Shutdown)
		clusterSpy := &einterfacesmocks.ClusterInterface{}
		if !failSave {
			clusterSpy.On("ConfigChanged", mock.Anything, mock.Anything, true).Return(nil).Once()
		}
		clusterSpy.On("SendClusterMessage", mock.Anything).Return().Maybe()
		clusterSpy.On("StopInterNodeCommunication").Return().Maybe()
		clusterSpy.On("Shutdown").Return().Maybe()
		clusterSpy.On("IsLeader").Return(true).Maybe()
		srv.Platform().SetCluster(clusterSpy)
		srv.SetLicense(model.NewTestLicense())

		return New(ServerConnector(srv.Channels())), clusterSpy
	}

	for _, tc := range tests {
		t.Run(tc.name+"/broadcasts to cluster", func(t *testing.T) {
			th := Setup(t)
			a, clusterSpy := newApp(t, th, false)
			if tc.setup != nil {
				tc.setup(t, a)
			}
			require.NoError(t, tc.call(t, th.Context, a))
			clusterSpy.AssertExpectations(t)
		})

		t.Run(tc.name+"/propagates SaveConfig error", func(t *testing.T) {
			th := Setup(t)
			a, clusterSpy := newApp(t, th, true)
			if tc.setup != nil {
				tc.setup(t, a)
			}
			require.Error(t, tc.call(t, th.Context, a))
			clusterSpy.AssertNotCalled(t, "ConfigChanged", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}
