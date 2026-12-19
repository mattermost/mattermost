// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bufio"
	"cmp"
	"crypto/tls"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/acme"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/channels/utils/fileutils"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
)

func newServerWithConfig(t *testing.T, f func(cfg *model.Config)) (*Server, error) {
	configStore, err := config.NewMemoryStore()
	require.NoError(t, err)
	store, err := config.NewStoreFromBacking(configStore, nil, false)
	require.NoError(t, err)
	cfg := store.Get()
	*cfg.AnnouncementSettings.AdminNoticesEnabled = false
	*cfg.AnnouncementSettings.UserNoticesEnabled = false
	*cfg.ServiceSettings.ShutdownDelaySeconds = 0
	*cfg.ServiceSettings.WebSocketDrainSeconds = 0
	cfg.SqlSettings = *mainHelper.GetSQLSettings()
	f(cfg)

	_, _, err = store.Set(cfg)
	require.NoError(t, err)

	return NewServer(ConfigStore(store), DisableGlobalLogger())
}

func TestStartServerSuccess(t *testing.T) {
	mainHelper.Parallel(t)
	s, err := newServerWithConfig(t, func(cfg *model.Config) {
		*cfg.ServiceSettings.ListenAddress = "localhost:0"
	})
	require.NoError(t, err)

	serverErr := s.Start()

	client := &http.Client{}
	err = checkEndpoint(t, client, "http://localhost:"+strconv.Itoa(s.ListenAddr.Port)+"/")
	require.NoError(t, err)

	s.Shutdown()
	require.NoError(t, serverErr)
}

func TestStartServerPortUnavailable(t *testing.T) {
	mainHelper.Parallel(t)
	// Pin to IPv4 so the blocked port exactly matches the address Start() will bind.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	_, port, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)

	blockedAddr := net.JoinHostPort("127.0.0.1", port)

	s, err := newServerWithConfig(t, func(cfg *model.Config) {
		*cfg.ServiceSettings.ListenAddress = blockedAddr
	})
	require.NoError(t, err)

	serverErr := s.Start()
	s.Shutdown()
	require.Error(t, serverErr)
}

func TestStartServerNoS3Bucket(t *testing.T) {
	mainHelper.Parallel(t)
	s3Host := cmp.Or(os.Getenv("CI_MINIO_HOST"), "localhost")

	s3Port := cmp.Or(os.Getenv("CI_MINIO_PORT"), "9000")

	s3Endpoint := fmt.Sprintf("%s:%s", s3Host, s3Port)
	configStore, _ := config.NewFileStore("config.json", true)
	store, _ := config.NewStoreFromBacking(configStore, nil, false)

	cfg := store.Get()
	cfg.FileSettings = model.FileSettings{
		DriverName:              model.NewPointer(model.ImageDriverS3),
		AmazonS3AccessKeyId:     model.NewPointer(model.MinioAccessKey),
		AmazonS3SecretAccessKey: model.NewPointer(model.MinioSecretKey),
		AmazonS3Bucket:          new("nosuchbucket"),
		AmazonS3Endpoint:        new(s3Endpoint),
		AmazonS3Region:          new(""),
		AmazonS3PathPrefix:      new(""),
		AmazonS3SSL:             new(false),
	}
	*cfg.ServiceSettings.ListenAddress = "localhost:0"
	*cfg.AnnouncementSettings.AdminNoticesEnabled = false
	*cfg.AnnouncementSettings.UserNoticesEnabled = false
	*cfg.ServiceSettings.ShutdownDelaySeconds = 0
	*cfg.ServiceSettings.WebSocketDrainSeconds = 0
	cfg.SqlSettings = *mainHelper.GetSQLSettings()
	_, _, err := store.Set(cfg)
	require.NoError(t, err)

	s, err := NewServer(func(server *Server) error {
		var err2 error
		server.platform, err2 = platform.New(platform.ServiceConfig{}, platform.ConfigStore(store), platform.DisableGlobalLogger())
		require.NoError(t, err2)

		return nil
	})
	require.NoError(t, err)

	require.NoError(t, s.Start())
	defer s.Shutdown()

	// ensure that a new bucket was created
	require.IsType(t, &filestore.S3FileBackend{}, s.FileBackend())

	err = s.FileBackend().(*filestore.S3FileBackend).TestConnection()
	require.NoError(t, err)
}

func TestStartServerTLSSuccess(t *testing.T) {
	mainHelper.Parallel(t)
	s, err := newServerWithConfig(t, func(cfg *model.Config) {
		testDir, _ := fileutils.FindDir("tests")

		*cfg.ServiceSettings.ListenAddress = "localhost:0"
		*cfg.ServiceSettings.ConnectionSecurity = "TLS"
		*cfg.ServiceSettings.TLSKeyFile = path.Join(testDir, "tls_test_key.pem")
		*cfg.ServiceSettings.TLSCertFile = path.Join(testDir, "tls_test_cert.pem")
	})
	require.NoError(t, err)

	serverErr := s.Start()

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}

	client := &http.Client{Transport: tr}
	err = checkEndpoint(t, client, "https://localhost:"+strconv.Itoa(s.ListenAddr.Port)+"/")
	require.NoError(t, err)

	nodeDiagnostics, _ := s.platform.GetSupportPacketDiagnostics(request.TestContext(t))
	require.NotNil(t, nodeDiagnostics)
	assert.Equal(t, &model.SupportPacketCertificate{
		CommonName: "O=Default Company Ltd,L=Default City,C=XX",
		Issuer:     "O=Default Company Ltd,L=Default City,C=XX",
		NotAfter:   time.Date(2019, time.October, 6, 20, 3, 45, 0, time.UTC),
	}, nodeDiagnostics.Diagnostics.TLS.Certificate)

	s.Shutdown()
	require.NoError(t, serverErr)
}

func TestStartServerTLSVersion(t *testing.T) {
	mainHelper.Parallel(t)
	configStore, _ := config.NewMemoryStore()
	store, _ := config.NewStoreFromBacking(configStore, nil, false)
	cfg := store.Get()
	testDir, _ := fileutils.FindDir("tests")

	*cfg.AnnouncementSettings.AdminNoticesEnabled = false
	*cfg.AnnouncementSettings.UserNoticesEnabled = false
	*cfg.ServiceSettings.ShutdownDelaySeconds = 0
	*cfg.ServiceSettings.WebSocketDrainSeconds = 0
	*cfg.ServiceSettings.ListenAddress = "localhost:0"
	*cfg.ServiceSettings.ConnectionSecurity = "TLS"
	*cfg.ServiceSettings.TLSMinVer = "1.2"
	*cfg.ServiceSettings.TLSKeyFile = path.Join(testDir, "tls_test_key.pem")
	*cfg.ServiceSettings.TLSCertFile = path.Join(testDir, "tls_test_cert.pem")
	cfg.SqlSettings = *mainHelper.GetSQLSettings()

	_, _, err := store.Set(cfg)
	require.NoError(t, err)

	s, err := NewServer(ConfigStore(store), DisableGlobalLogger())
	require.NoError(t, err)

	serverErr := s.Start()

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
			MaxVersion:         tls.VersionTLS11,
		},
	}

	client := &http.Client{Transport: tr}
	err = checkEndpoint(t, client, "https://localhost:"+strconv.Itoa(s.ListenAddr.Port)+"/")
	require.Error(t, err)

	client.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
	}

	err = checkEndpoint(t, client, "https://localhost:"+strconv.Itoa(s.ListenAddr.Port)+"/")
	if err != nil {
		t.Errorf("Expected nil, got %s", err)
	}

	s.Shutdown()
	require.NoError(t, serverErr)
}

func TestStartServerTLSOverwriteCipher(t *testing.T) {
	mainHelper.Parallel(t)
	s, err := newServerWithConfig(t, func(cfg *model.Config) {
		testDir, _ := fileutils.FindDir("tests")

		*cfg.ServiceSettings.ListenAddress = "localhost:0"
		*cfg.ServiceSettings.ConnectionSecurity = "TLS"
		cfg.ServiceSettings.TLSOverwriteCiphers = []string{
			"TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256",
			"TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256",
		}
		*cfg.ServiceSettings.TLSKeyFile = path.Join(testDir, "tls_test_key.pem")
		*cfg.ServiceSettings.TLSCertFile = path.Join(testDir, "tls_test_cert.pem")
	})
	require.NoError(t, err)

	err = s.Start()
	require.NoError(t, err)

	defer s.Shutdown()

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
			CipherSuites: []uint16{
				tls.TLS_RSA_WITH_AES_128_GCM_SHA256,
			},
			MaxVersion: tls.VersionTLS12,
		},
	}

	client := &http.Client{Transport: tr}
	err = checkEndpoint(t, client, "https://localhost:"+strconv.Itoa(s.ListenAddr.Port)+"/")
	require.Error(t, err, "Expected error due to Cipher mismatch")
	require.Contains(t, err.Error(), "remote error: tls: handshake failure", "Expected protocol version error")

	client.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
			CipherSuites: []uint16{
				tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
				tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			},
			MaxVersion: tls.VersionTLS12,
		},
	}

	err = checkEndpoint(t, client, "https://localhost:"+strconv.Itoa(s.ListenAddr.Port)+"/")
	require.NoError(t, err)
}

func checkEndpoint(t *testing.T, client *http.Client, url string) error {
	res, err := client.Get(url)
	if err != nil {
		return err
	}

	defer res.Body.Close()

	if res.StatusCode != http.StatusNotFound {
		t.Errorf("Response code was %d; want %d", res.StatusCode, http.StatusNotFound)
	}

	return nil
}

func TestPanicLog(t *testing.T) {
	mainHelper.Parallel(t)
	// Creating a temp dir for log
	tmpDir, err := os.MkdirTemp("", "mlog-test")
	require.NoError(t, err, "cannot create tmp dir for log file")
	defer func() {
		err2 := os.RemoveAll(tmpDir)
		assert.NoError(t, err2)
	}()

	// Creating logger to log to console and temp file
	logger, _ := mlog.NewLogger()

	logSettings := model.NewLogSettings()
	logSettings.EnableConsole = new(true)
	logSettings.ConsoleJson = new(true)
	logSettings.EnableFile = new(true)
	logSettings.FileLocation = &tmpDir
	logSettings.FileLevel = &mlog.LvlInfo.Name

	logCfg, err := config.MloggerConfigFromLoggerConfig(logSettings, nil, config.GetLogFileLocation)
	require.NoError(t, err)
	err = logger.ConfigureTargets(logCfg, nil)
	require.NoError(t, err)
	logger.LockConfiguration()

	configStore, err := config.NewMemoryStore()
	require.NoError(t, err)
	store, err := config.NewStoreFromBacking(configStore, nil, false)
	require.NoError(t, err)
	cfg := store.Get()
	cfg.SqlSettings = *mainHelper.GetSQLSettings()
	_, _, err = store.Set(cfg)
	require.NoError(t, err)

	// Creating a server with logger
	s, err := NewServer(ConfigStore(store), SetLogger(logger), DisableGlobalLogger())
	require.NoError(t, err)

	// Route for just panicking
	s.Router.HandleFunc("/panic", func(writer http.ResponseWriter, request *http.Request) {
		s.Log().Info("inside panic handler")
		panic("log this panic")
	})

	testDir, _ := fileutils.FindDir("tests")
	s.platform.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ListenAddress = "localhost:0"
		*cfg.ServiceSettings.ConnectionSecurity = "TLS"
		*cfg.ServiceSettings.TLSKeyFile = path.Join(testDir, "tls_test_key.pem")
		*cfg.ServiceSettings.TLSCertFile = path.Join(testDir, "tls_test_cert.pem")
	})
	serverErr := s.Start()
	require.NoError(t, serverErr)

	// Calling panic route
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}

	client := &http.Client{Transport: tr}
	_, err = client.Get("https://localhost:" + strconv.Itoa(s.ListenAddr.Port) + "/panic")
	require.Error(t, err)

	err = logger.Flush()
	assert.NoError(t, err, "flush should succeed")
	s.Shutdown()

	// Checking whether panic was logged
	panicLogged := false
	infoLogged := false

	logFile, err := os.Open(config.GetLogFileLocation(tmpDir))
	require.NoError(t, err, "cannot open log file")

	_, err = logFile.Seek(0, 0)
	require.NoError(t, err)

	scanner := bufio.NewScanner(logFile)
	for scanner.Scan() {
		if !infoLogged && strings.Contains(scanner.Text(), "inside panic handler") {
			infoLogged = true
		}
		if strings.Contains(scanner.Text(), "log this panic") {
			panicLogged = true
			break
		}
	}

	if !infoLogged {
		t.Error("Info log line was supposed to be logged")
	}

	if !panicLogged {
		t.Error("Panic was supposed to be logged")
	}
}

func TestSentry(t *testing.T) {
	if testing.Short() {
		t.SkipNow()
	}

	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
	testDir, _ := fileutils.FindDir("tests")

	setSentryDSN := func(t *testing.T, dsn *sentry.Dsn) {
		// t.Setenv prevents t.Parallel — env var has no config equivalent
		t.Setenv("MM_SERVICEENVIRONMENT", model.ServiceEnvironmentTest)

		// Allow Playbooks to startup
		oldBuildHash := model.BuildHash
		model.BuildHash = "dev"

		oldSentryDSN := SentryDSN
		SentryDSN = dsn.String()
		t.Cleanup(func() {
			model.BuildHash = oldBuildHash
			SentryDSN = oldSentryDSN
		})
	}

	t.Run("sentry is disabled, should not receive a report", func(t *testing.T) {
		data := make(chan bool, 1)

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Log("Received sentry request for some reason")
			data <- true
		}))
		defer server.Close()

		// make sure we don't report anything when sentry is disabled
		_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
		dsn, err := sentry.NewDsn(fmt.Sprintf("http://test:test@localhost:%s/123", port))
		require.NoError(t, err)
		setSentryDSN(t, dsn)

		s, err := newServerWithConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.ListenAddress = "localhost:0"
			*cfg.LogSettings.EnableSentry = false
			*cfg.ServiceSettings.ConnectionSecurity = "TLS"
			*cfg.ServiceSettings.TLSKeyFile = path.Join(testDir, "tls_test_key.pem")
			*cfg.ServiceSettings.TLSCertFile = path.Join(testDir, "tls_test_cert.pem")
			*cfg.LogSettings.EnableDiagnostics = true
		})
		require.NoError(t, err)

		s.Router.HandleFunc("/panic", func(writer http.ResponseWriter, request *http.Request) {
			panic("log this panic")
		})

		require.NoError(t, s.Start())
		defer s.Shutdown()

		resp, err := client.Get("https://localhost:" + strconv.Itoa(s.ListenAddr.Port) + "/panic")
		require.Nil(t, resp)
		require.True(t, errors.Is(err, io.EOF), fmt.Sprintf("unexpected error: %s", err))

		sentry.Flush(time.Second)
		select {
		case <-data:
			require.Fail(t, "Sentry received a message, even though it's disabled!")
		case <-time.After(2 * time.Second):
			t.Log("Sentry request didn't arrive. Good!")
		}
	})

	t.Run("sentry is enabled, report should be received", func(t *testing.T) {
		data := make(chan bool, 1)

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Log("Received sentry request!")
			data <- true
		}))
		defer server.Close()

		_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
		dsn, err := sentry.NewDsn(fmt.Sprintf("http://test:test@localhost:%s/123", port))
		require.NoError(t, err)
		setSentryDSN(t, dsn)

		s, err := newServerWithConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.ListenAddress = "localhost:0"
			*cfg.ServiceSettings.ConnectionSecurity = "TLS"
			*cfg.ServiceSettings.TLSKeyFile = path.Join(testDir, "tls_test_key.pem")
			*cfg.ServiceSettings.TLSCertFile = path.Join(testDir, "tls_test_cert.pem")
			*cfg.LogSettings.EnableSentry = true
			*cfg.LogSettings.EnableDiagnostics = true
		})
		require.NoError(t, err)

		// Route for just panicking
		s.Router.HandleFunc("/panic", func(writer http.ResponseWriter, request *http.Request) {
			panic("log this panic")
		})

		require.NoError(t, s.Start())
		defer s.Shutdown()

		resp, err := client.Get("https://localhost:" + strconv.Itoa(s.ListenAddr.Port) + "/panic")
		require.Nil(t, resp)
		require.True(t, errors.Is(err, io.EOF), fmt.Sprintf("unexpected error: %s", err))

		sentry.Flush(time.Second)
		select {
		case <-data:
			t.Log("Sentry request arrived. Good!")
		case <-time.After(time.Second * 10):
			require.Fail(t, "Sentry report didn't arrive")
		}
	})
}

func TestOriginChecker(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowCorsFrom = ""
	})

	tcs := []struct {
		SiteURL      string
		HeaderScheme string
		HeaderHost   string
		Pass         bool
	}{
		{
			HeaderHost:   "test.com",
			HeaderScheme: "https://",
			SiteURL:      "https://test.com",
			Pass:         true,
		},
		{
			HeaderHost:   "test.com",
			HeaderScheme: "http://",
			SiteURL:      "https://test.com",
			Pass:         false,
		},
		{
			HeaderHost:   "test.com",
			HeaderScheme: "https://",
			SiteURL:      "https://www.test.com",
			Pass:         false,
		},
		{
			HeaderHost:   "example.com",
			HeaderScheme: "http://",
			SiteURL:      "http://test.com",
			Pass:         false,
		},
		{
			HeaderHost:   "null",
			HeaderScheme: "",
			SiteURL:      "http://test.com",
			Pass:         false,
		},
	}

	for i, tc := range tcs {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = tc.SiteURL
		})

		r := &http.Request{
			Header: http.Header{"Origin": []string{fmt.Sprintf("%s%s", tc.HeaderScheme, tc.HeaderHost)}},
		}
		res := th.App.OriginChecker()(r)
		require.Equalf(t, tc.Pass, res, "Test case (%d)", i)
	}
}

func TestLetsEncryptManagerHostPolicy(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	var acmeRequests atomic.Int32
	fakeCA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		acmeRequests.Add(1)
		http.Error(w, "fake CA", http.StatusBadRequest)
	}))
	t.Cleanup(fakeCA.Close)

	const previousHost = "previous.example.com"

	tcs := []struct {
		name         string
		siteURL      string
		allowedHosts []string
		deniedHosts  []string
	}{
		{
			name:         "only the Site URL hostname is allowed",
			siteURL:      "https://chat.example.com",
			allowedHosts: []string{"chat.example.com"},
			deniedHosts:  []string{"scanner.example.net", "www.chat.example.com", "example.com", "127.0.0.1"},
		},
		{
			name:         "Site URL port and path are ignored",
			siteURL:      "https://chat.example.com:8443/mattermost",
			allowedHosts: []string{"chat.example.com"},
			deniedHosts:  []string{"scanner.example.net"},
		},
		{
			name:         "Site URL hostname is matched case-insensitively",
			siteURL:      "https://Chat.Example.COM",
			allowedHosts: []string{"chat.example.com"},
			deniedHosts:  []string{"scanner.example.net"},
		},
		{
			name:        "every hostname is denied without a Site URL",
			siteURL:     "",
			deniedHosts: []string{"chat.example.com", "mm.internal.example"},
		},
		{
			name:        "every hostname is denied when the Site URL has no host",
			siteURL:     "/mattermost",
			deniedHosts: []string{"chat.example.com"},
		},
	}

	for _, tc := range tcs {
		t.Run(tc.name, func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.SiteURL = "https://" + previousHost
				*cfg.ServiceSettings.LetsEncryptCertificateCacheFile = t.TempDir()
			})
			// autocert remembers failed issuance per host, so each case needs its own manager.
			m := th.Server.newLetsEncryptManager()
			m.Client = &acme.Client{DirectoryURL: fakeCA.URL}
			challengeHandler := m.HTTPHandler(nil)

			// The Site URL changes after the manager is created, as it can at runtime.
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.SiteURL = tc.siteURL
			})

			issuanceAttempted := func(host string) bool {
				before := acmeRequests.Load()
				cert, err := m.GetCertificate(&tls.ClientHelloInfo{ServerName: host})
				require.Error(t, err)
				require.Nil(t, cert)
				return acmeRequests.Load() > before
			}

			challengeStatus := func(host string) int {
				req := httptest.NewRequest(http.MethodGet, "http://"+host+"/.well-known/acme-challenge/token", nil)
				req.Host = host
				rec := httptest.NewRecorder()
				challengeHandler.ServeHTTP(rec, req)
				return rec.Code
			}

			for _, host := range tc.allowedHosts {
				assert.Truef(t, issuanceAttempted(host), "certificate for %q should be requested from the CA", host)
				// A cache miss (404) means the request passed the host policy.
				assert.Equalf(t, http.StatusNotFound, challengeStatus(host), "challenge for %q", host)
				assert.Equalf(t, http.StatusNotFound, challengeStatus(strings.ToUpper(host)), "challenge for uppercase %q", host)
			}

			for _, host := range append(tc.deniedHosts, previousHost) {
				assert.Falsef(t, issuanceAttempted(host), "certificate for %q should not be requested from the CA", host)
				assert.Equalf(t, http.StatusForbidden, challengeStatus(host), "challenge for %q", host)
			}

			if len(tc.allowedHosts) == 0 {
				assert.Equal(t, http.StatusForbidden, challengeStatus(""), "challenge without a Host header")
			}
		})
	}
}

func TestBuiltinAccessControlPropertyGroupVersion(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	require.NotNil(t, group)
	assert.True(t, group.IsPSAv3())
	assert.Equal(t, model.PropertyGroupVersionV3, group.Version)
}

func TestEmailBatchingSettingChanged(t *testing.T) {
	t.Parallel()

	cfg := func(enabled bool, interval int) *model.Config {
		c := &model.Config{}
		c.EmailSettings.EnableEmailBatching = model.NewPointer(enabled)
		c.EmailSettings.EmailBatchingInterval = model.NewPointer(interval)
		return c
	}

	tests := []struct {
		name     string
		oldCfg   *model.Config
		newCfg   *model.Config
		expected bool
	}{
		{name: "nil old config", oldCfg: nil, newCfg: cfg(true, 30), expected: true},
		{name: "nil new config", oldCfg: cfg(true, 30), newCfg: nil, expected: true},
		{name: "unchanged disabled", oldCfg: cfg(false, 30), newCfg: cfg(false, 30), expected: false},
		{name: "unchanged enabled", oldCfg: cfg(true, 30), newCfg: cfg(true, 30), expected: false},
		{name: "enabled", oldCfg: cfg(false, 30), newCfg: cfg(true, 30), expected: true},
		{name: "disabled", oldCfg: cfg(true, 30), newCfg: cfg(false, 30), expected: true},
		{name: "interval changed", oldCfg: cfg(true, 30), newCfg: cfg(true, 300), expected: true},
		{
			name: "push notification server change is ignored",
			oldCfg: func() *model.Config {
				c := cfg(false, 30)
				c.EmailSettings.PushNotificationServer = model.NewPointer(model.MHPNSGlobal)
				return c
			}(),
			newCfg: func() *model.Config {
				c := cfg(false, 30)
				c.EmailSettings.PushNotificationServer = model.NewPointer(model.GenericNotificationServer)
				return c
			}(),
			expected: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, emailBatchingSettingChanged(tc.oldCfg, tc.newCfg))
		})
	}
}

func TestHTTPRedirectURLLength(t *testing.T) {
	longQuery := strings.Repeat("%3C", 1000)
	longHost := strings.Repeat("a", 3000) + ".example.com"
	handler := limitURLLength(func() int { return 2048 }, renderURLTooLongText, http.HandlerFunc(handleHTTPRedirect))

	testCases := []struct {
		name             string
		target           string
		host             string
		expectedStatus   int
		expectedLocation string
	}{
		{
			name:             "normal length request redirects to https",
			target:           "http://example.com/login?q=abc",
			expectedStatus:   http.StatusFound,
			expectedLocation: "https://example.com/login?q=abc",
		},
		{
			name:           "over-length request returns 414",
			target:         "http://example.com/login?q=" + longQuery,
			expectedStatus: http.StatusRequestURITooLong,
		},
		{
			name:           "over-length host returns 414",
			target:         "/login",
			host:           longHost,
			expectedStatus: http.StatusRequestURITooLong,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			if tc.host != "" {
				req.Host = tc.host
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			assert.Equal(t, tc.expectedStatus, rec.Code)
			assert.Equal(t, tc.expectedLocation, rec.Header().Get("Location"))
			assert.NotContains(t, rec.Body.String(), longQuery)
			assert.NotContains(t, rec.Body.String(), longHost)
		})
	}
}

func TestLimitContentTypeLength(t *testing.T) {
	testCases := []struct {
		name           string
		disabled       bool
		contentType    string
		expectedStatus int
		expectNext     bool
	}{
		{
			name:           "no content type passes through",
			contentType:    "",
			expectedStatus: http.StatusOK,
			expectNext:     true,
		},
		{
			name:           "normal content type passes through",
			contentType:    "application/x-www-form-urlencoded",
			expectedStatus: http.StatusOK,
			expectNext:     true,
		},
		{
			name:           "content type at the limit passes through",
			contentType:    "text/plain;x=" + strings.Repeat("a", maxContentTypeHeaderBytes-len("text/plain;x=")),
			expectedStatus: http.StatusOK,
			expectNext:     true,
		},
		{
			name:           "over-length content type is rejected before next runs",
			contentType:    "application/x-www-form-urlencoded" + strings.Repeat(";a*=1", maxContentTypeHeaderBytes),
			expectedStatus: http.StatusRequestHeaderFieldsTooLarge,
			expectNext:     false,
		},
		{
			name:           "over-length content type passes through when the feature flag is off",
			disabled:       true,
			contentType:    "application/x-www-form-urlencoded" + strings.Repeat(";a*=1", maxContentTypeHeaderBytes),
			expectedStatus: http.StatusOK,
			expectNext:     true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var nextCalled bool
			enabled := func() bool { return !tc.disabled }
			handler := limitContentTypeLength(enabled, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				nextCalled = true
				w.WriteHeader(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodPost, "/oauth/access_token", nil)
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			assert.Equal(t, tc.expectedStatus, rec.Code)
			assert.Equal(t, tc.expectNext, nextCalled)
		})
	}
}

func TestURLTooLongErrorPageDoesNotRedirectLoop(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		*cfg.ServiceSettings.MaximumURLLength = 30
	})
	handler := limitURLLength(th.Server.maximumURLLength, th.Server.renderURLTooLong, http.NotFoundHandler())

	// Follow the error page the way a browser would, until it settles on a page that no
	// longer sends us anywhere else.
	nextURL := "/thisurlismorethan30characterslong"
	var visited []string
	for range 5 {
		visited = append(visited, nextURL)

		req := httptest.NewRequest(http.MethodGet, nextURL, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusRequestURITooLong, rec.Code)

		nextURL = nextBrowserLocation(rec)
		if nextURL == "" {
			body := rec.Body.String()
			assert.Contains(t, body, "<h2>Error</h2>")
			assert.Contains(t, body, "URL is too long")
			assert.NotContains(t, body, "/error?")
			return
		}
	}

	require.Fail(t, "the URL too long error page kept redirecting the browser", "visited: %v", visited)
}

// nextBrowserLocation returns the URL the response sends the browser to through any of the
// mechanisms the error page uses, or an empty string if the browser stays on the page.
func nextBrowserLocation(rec *httptest.ResponseRecorder) string {
	if location := rec.Header().Get("Location"); location != "" {
		return location
	}

	body := rec.Body.String()
	for _, pattern := range []*regexp.Regexp{
		regexp.MustCompile(`window\.location = '([^']+)'`),
		regexp.MustCompile(`http-equiv="refresh" content="0; url=([^"]+)"`),
		regexp.MustCompile(`href="([^"]+)"`),
	} {
		if matches := pattern.FindStringSubmatch(body); len(matches) == 2 {
			return html.UnescapeString(strings.NewReplacer(`\u0026`, "&", `\u003D`, "=").Replace(matches[1]))
		}
	}

	return ""
}

type shutdownTimingCluster struct {
	testlib.FakeClusterInterface
	id            string
	infos         []*model.ClusterInfo
	stoppedAt     atomic.Int64
	reconcileAt   atomic.Int64
	reconcileFunc func(userID string) (int, *model.AppError)
}

func (c *shutdownTimingCluster) GetClusterId() string {
	return c.id
}

func (c *shutdownTimingCluster) GetClusterInfos() ([]*model.ClusterInfo, error) {
	return c.infos, nil
}

func (c *shutdownTimingCluster) WebConnCountForUser(userID string) (int, *model.AppError) {
	c.reconcileAt.CompareAndSwap(0, time.Now().UnixNano())
	if c.reconcileFunc != nil {
		return c.reconcileFunc(userID)
	}
	return 0, nil
}

func (c *shutdownTimingCluster) StopInterNodeCommunication() {
	c.stoppedAt.Store(time.Now().UnixNano())
}

func newMultiNodeShutdownCluster() *shutdownTimingCluster {
	return &shutdownTimingCluster{
		id: "node-1",
		infos: []*model.ClusterInfo{
			{Id: "node-1", IPAddress: "10.0.0.1"},
			{Id: "node-2", IPAddress: "10.0.0.2"},
		},
	}
}

func registerShutdownTestWebConn(t *testing.T, s *Server, wsAddr net.Addr) *platform.WebConn {
	t.Helper()
	ws, _, err := (&websocket.Dialer{}).Dial("ws://"+wsAddr.String(), nil)
	require.NoError(t, err)

	sess := model.Session{
		Id:        model.NewId(),
		Token:     model.NewId(),
		UserId:    model.NewId(),
		ExpiresAt: model.GetMillis() + time.Hour.Milliseconds(),
	}
	wc := s.platform.NewWebConn(&platform.WebConnConfig{
		WebSocket:    ws,
		Session:      sess,
		TFunc:        i18n.IdentityTfunc(),
		Locale:       "en",
		ConnectionID: model.NewId(),
	}, New(ServerConnector(s.Channels())), s.Channels())
	require.NoError(t, s.platform.HubRegister(wc))
	go wc.Pump()
	require.Eventually(t, func() bool {
		return s.platform.WebConnCountForUser(sess.UserId) == 1
	}, 5*time.Second, 10*time.Millisecond)
	return wc
}

func TestShutdownPostDrainHandoffWindow(t *testing.T) {
	mainHelper.Parallel(t)

	wsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := &websocket.Upgrader{}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			if _, _, readErr := conn.ReadMessage(); readErr != nil {
				return
			}
		}
	}))
	defer wsServer.Close()

	t.Run("multi-node server with drained connections waits for handoff then stops hubs and reconciles before stopping cluster", func(t *testing.T) {
		cluster := newMultiNodeShutdownCluster()
		s, err := newServerWithConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.ListenAddress = "localhost:0"
			*cfg.ServiceSettings.ShutdownDelaySeconds = 0
			*cfg.ServiceSettings.WebSocketDrainSeconds = 1
			*cfg.ClusterSettings.Enable = true
		})
		require.NoError(t, err)
		s.platform.SetCluster(cluster)
		s.wsPostDrainHandoffWindow = 1500 * time.Millisecond

		require.NoError(t, s.Start())

		wc := registerShutdownTestWebConn(t, s, wsServer.Listener.Addr())
		userID := wc.UserId
		connID := wc.GetConnectionID()

		hubAliveDuringHandoff := make(chan bool, 1)
		s.onPostDrainWaitStart = func() {
			// Hubs must remain up during the post-drain handoff wait so peers can still query them.
			hub := s.platform.GetHubForUserId(userID)
			hubAliveDuringHandoff <- hub != nil && hub.HasUser(userID)
		}

		start := time.Now()
		s.Shutdown()

		select {
		case alive := <-hubAliveDuringHandoff:
			assert.True(t, alive, "hub must remain running with inactive connection %s during handoff window", connID)
		default:
			require.FailNow(t, "expected Shutdown to enter post-drain handoff wait")
		}

		reconcileNano := cluster.reconcileAt.Load()
		stoppedNano := cluster.stoppedAt.Load()
		require.NotZero(t, reconcileNano, "expected residual status reconciliation to run after handoff deadline")
		require.NotZero(t, stoppedNano, "expected StopInterNodeCommunication to be called")
		assert.GreaterOrEqual(t, time.Unix(0, reconcileNano).Sub(start), 1000*time.Millisecond, "reconcile ran before post-drain handoff window elapsed")
		assert.LessOrEqual(t, reconcileNano, stoppedNano, "reconcile must run before StopInterNodeCommunication")
		assert.True(t, s.platform.IsDraining(), "platform should be marked draining during shutdown")
	})

	t.Run("multi-node server with zero drained connections skips post-drain handoff wait", func(t *testing.T) {
		cluster := newMultiNodeShutdownCluster()
		s, err := newServerWithConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.ListenAddress = "localhost:0"
			*cfg.ServiceSettings.ShutdownDelaySeconds = 0
			*cfg.ServiceSettings.WebSocketDrainSeconds = 1
			*cfg.ClusterSettings.Enable = true
		})
		require.NoError(t, err)
		s.platform.SetCluster(cluster)
		s.wsPostDrainHandoffWindow = 5 * time.Second

		require.NoError(t, s.Start())

		start := time.Now()
		s.Shutdown()

		assert.Less(t, time.Since(start), 2*time.Second, "idle pod with zero drained connections must skip post-drain handoff wait")
	})

	t.Run("post-drain handoff window overlaps with HTTP shutdown", func(t *testing.T) {
		cluster := newMultiNodeShutdownCluster()
		s, err := newServerWithConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.ListenAddress = "localhost:0"
			*cfg.ServiceSettings.ShutdownDelaySeconds = 0
			*cfg.ServiceSettings.WebSocketDrainSeconds = 1
			*cfg.ServiceSettings.ShutdownTimeoutSeconds = 5
			*cfg.ClusterSettings.Enable = true
		})
		require.NoError(t, err)
		s.platform.SetCluster(cluster)
		s.wsPostDrainHandoffWindow = 500 * time.Millisecond

		reqStarted := make(chan struct{})
		releaseReq := make(chan struct{})
		s.RootRouter.HandleFunc("/test-slow-shutdown", func(w http.ResponseWriter, _ *http.Request) {
			close(reqStarted)
			<-releaseReq
			w.WriteHeader(http.StatusOK)
		})

		require.NoError(t, s.Start())
		registerShutdownTestWebConn(t, s, wsServer.Listener.Addr())

		reqDone := make(chan error, 1)
		go func() {
			resp, reqErr := http.Get("http://localhost:" + strconv.Itoa(s.ListenAddr.Port) + "/test-slow-shutdown")
			if resp != nil {
				resp.Body.Close()
			}
			reqDone <- reqErr
		}()
		<-reqStarted

		shutdownDone := make(chan struct{})
		go func() {
			defer close(shutdownDone)
			s.Shutdown()
		}()

		// Hold the HTTP request longer than the 500ms handoff window.
		time.Sleep(700 * time.Millisecond)
		httpReleasedAt := time.Now()
		close(releaseReq)

		require.NoError(t, <-reqDone)
		<-shutdownDone

		stoppedNano := cluster.stoppedAt.Load()
		require.NotZero(t, stoppedNano)
		// Because the 500ms window already elapsed during StopHTTPServer,
		// StopInterNodeCommunication should run promptly after HTTP completes.
		afterHTTP := time.Unix(0, stoppedNano).Sub(httpReleasedAt)
		assert.Less(t, afterHTTP, 450*time.Millisecond, "post-drain wait should overlap with HTTP shutdown, not stack after it")
	})

	t.Run("CancelShutdownDrain cancels active post-drain handoff wait", func(t *testing.T) {
		cluster := newMultiNodeShutdownCluster()
		s, err := newServerWithConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.ListenAddress = "localhost:0"
			*cfg.ServiceSettings.ShutdownDelaySeconds = 0
			*cfg.ServiceSettings.WebSocketDrainSeconds = 1
			*cfg.ClusterSettings.Enable = true
		})
		require.NoError(t, err)
		s.platform.SetCluster(cluster)
		s.wsPostDrainHandoffWindow = 5 * time.Second

		waitStarted := make(chan struct{})
		s.onPostDrainWaitStart = func() {
			close(waitStarted)
		}

		require.NoError(t, s.Start())
		registerShutdownTestWebConn(t, s, wsServer.Listener.Addr())

		start := time.Now()
		shutdownDone := make(chan struct{})
		go func() {
			defer close(shutdownDone)
			s.Shutdown()
		}()

		select {
		case <-waitStarted:
		case <-time.After(5 * time.Second):
			require.FailNow(t, "Shutdown never entered post-drain handoff wait")
		}

		s.CancelShutdownDrain()
		<-shutdownDone

		assert.Less(t, time.Since(start), 2*time.Second, "CancelShutdownDrain should abort the post-drain wait immediately")
	})

	t.Run("single-node server skips post-drain handoff wait", func(t *testing.T) {
		cluster := &shutdownTimingCluster{
			id:    "node-1",
			infos: []*model.ClusterInfo{{Id: "node-1", IPAddress: "10.0.0.1"}},
		}
		s, err := newServerWithConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.ListenAddress = "localhost:0"
			*cfg.ServiceSettings.ShutdownDelaySeconds = 0
			*cfg.ServiceSettings.WebSocketDrainSeconds = 1
			*cfg.ClusterSettings.Enable = true
		})
		require.NoError(t, err)
		s.platform.SetCluster(cluster)
		s.wsPostDrainHandoffWindow = 5 * time.Second

		require.NoError(t, s.Start())
		registerShutdownTestWebConn(t, s, wsServer.Listener.Addr())

		start := time.Now()
		s.Shutdown()

		assert.Less(t, time.Since(start), 2*time.Second, "single-node shutdown must not wait for cluster handoff")
	})
}
