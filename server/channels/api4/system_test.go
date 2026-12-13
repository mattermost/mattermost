// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/gzhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/channels/utils/fileutils"
	"github.com/mattermost/mattermost/server/v8/channels/web"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
)

func TestGetPing(t *testing.T) {
	th := Setup(t)

	th.TestForAllClients(t, func(t *testing.T, client *model.Client4) {
		t.Run("healthy", func(t *testing.T) {
			status, _, err := client.GetPing(context.Background())
			require.NoError(t, err)
			assert.Equal(t, model.StatusOk, status)
		})

		t.Run("unhealthy", func(t *testing.T) {
			goRoutineHealthThreshold := *th.App.Config().ServiceSettings.GoroutineHealthThreshold
			defer func() {
				th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.GoroutineHealthThreshold = goRoutineHealthThreshold })
			}()

			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.GoroutineHealthThreshold = 10 })
			status, resp, err := client.GetPing(context.Background())
			require.Error(t, err)
			CheckInternalErrorStatus(t, resp)
			assert.Equal(t, model.StatusUnhealthy, status)
		})
	}, "basic ping")

	th.TestForAllClients(t, func(t *testing.T, client *model.Client4) {
		t.Run("healthy", func(t *testing.T) {
			status, _, err := client.GetPingWithServerStatus(context.Background())
			require.NoError(t, err)
			assert.Equal(t, model.StatusOk, status)
		})
	}, "with server status")

	th.TestForAllClients(t, func(t *testing.T, client *model.Client4) {
		err := th.App.ReloadConfig()
		require.NoError(t, err)
		respMap, resp, err := client.GetPingWithOptions(context.Background(), model.SystemPingOptions{})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		_, ok := respMap["TestFeatureFlag"]
		assert.Equal(t, false, ok)

		// Feature flags in ping response come from env var overrides, not config.
		// Must use real env vars + ReloadConfig to test this path.
		t.Setenv("MM_FEATUREFLAGS_TESTFEATURE", "testvalueunique")
		err = th.App.ReloadConfig()
		require.NoError(t, err)

		respMap, resp, err = client.GetPingWithOptions(context.Background(), model.SystemPingOptions{})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		_, ok = respMap["TestFeatureFlag"]
		assert.Equal(t, true, ok)
	}, "ping feature flag test")

	t.Run("ping root_status test", func(t *testing.T) {
		respMap, resp, err := th.SystemAdminClient.GetPingWithOptions(context.Background(), model.SystemPingOptions{FullStatus: true})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		_, ok := respMap["root_status"]
		assert.Equal(t, true, ok)
	})

	t.Run("ping root_status test with client user", func(t *testing.T) {
		respMap, resp, err := th.Client.GetPingWithOptions(context.Background(), model.SystemPingOptions{FullStatus: true})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		_, ok := respMap["root_status"]
		assert.Equal(t, false, ok)
	})

	th.TestForAllClients(t, func(t *testing.T, client *model.Client4) {
		err := th.App.ReloadConfig()
		require.NoError(t, err)
		resp, err := client.DoAPIGet(context.Background(), "/system/ping?device_id=platform:id", "")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var respMap map[string]any
		err = json.NewDecoder(resp.Body).Decode(&respMap)
		require.NoError(t, err)
		assert.Equal(t, "unknown", respMap["CanReceiveNotifications"]) // Unrecognized platform
	}, "ping and test push notification")
}

func TestGetAudits(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	client := th.Client

	audits, _, err := th.SystemAdminClient.GetAudits(context.Background(), 0, 100, "")
	require.NoError(t, err)
	require.NotEmpty(t, audits, "should not be empty")

	audits, _, err = th.SystemAdminClient.GetAudits(context.Background(), 0, 1, "")
	require.NoError(t, err)
	require.Len(t, audits, 1, "should only be 1")

	audits, _, err = th.SystemAdminClient.GetAudits(context.Background(), 1, 1, "")
	require.NoError(t, err)
	require.Len(t, audits, 1, "should only be 1")

	_, _, err = th.SystemAdminClient.GetAudits(context.Background(), -1, -1, "")
	require.NoError(t, err)

	_, resp, err := client.GetAudits(context.Background(), 0, 100, "")
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	_, err = client.Logout(context.Background())
	require.NoError(t, err)

	_, resp, err = client.GetAudits(context.Background(), 0, 100, "")
	require.Error(t, err)
	CheckUnauthorizedStatus(t, resp)
}

// Serial: MM_EMAILSETTINGS_SMTPSERVER is set in CI and would override the saved SMTP server.
func TestEmailTest(t *testing.T) {
	unsetSMTPServerEnvOverride(t)
	th := Setup(t)
	client := th.Client

	inbucketHost := cmp.Or(os.Getenv("CI_INBUCKET_HOST"), "localhost")
	inbucketPort := cmp.Or(os.Getenv("CI_INBUCKET_SMTP_PORT"), "10025")

	// Held open so no other listener can take the port; it hangs up on every connection, so SMTP always fails.
	brokenListener, err := net.Listen("tcp", "localhost:0")
	require.NoError(t, err)
	t.Cleanup(func() { brokenListener.Close() })
	go func() {
		for {
			conn, acceptErr := brokenListener.Accept()
			if acceptErr != nil {
				return
			}
			conn.Close()
		}
	}()
	closedPort := strconv.Itoa(brokenListener.Addr().(*net.TCPAddr).Port)

	setSavedSMTP := func(server, port string) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.SMTPServer = server
			*cfg.EmailSettings.SMTPPort = port
			*cfg.EmailSettings.SMTPUsername = ""
			*cfg.EmailSettings.SMTPPassword = ""
			*cfg.EmailSettings.EnableSMTPAuth = false
			*cfg.EmailSettings.ConnectionSecurity = ""
		})
	}

	postRaw := func(body string) (*model.Response, error) {
		r, err := th.SystemAdminClient.DoAPIPost(context.Background(), "/email/test", body)
		return model.BuildResponse(r), err
	}

	t.Run("as system user", func(t *testing.T) {
		resp, err := client.TestEmail(context.Background(), newEmailTestConfig(inbucketHost, inbucketPort))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		r, err := client.DoAPIPost(context.Background(), "/email/test", "{not json")
		require.Error(t, err)
		CheckForbiddenStatus(t, model.BuildResponse(r))
	})

	t.Run("missing SMTP server", func(t *testing.T) {
		resp, err := th.SystemAdminClient.TestEmail(context.Background(), newEmailTestConfig("", ""))
		CheckErrorID(t, err, "api.admin.test_email.missing_server")
		CheckBadRequestStatus(t, resp)
	})

	t.Run("missing SMTP port", func(t *testing.T) {
		resp, err := th.SystemAdminClient.TestEmail(context.Background(), newEmailTestConfig("smtp.example.com", ""))
		CheckErrorID(t, err, "api.admin.test_email.missing_port")
		CheckBadRequestStatus(t, resp)
	})

	t.Run("tests the submitted settings when no SMTP server is saved", func(t *testing.T) {
		setSavedSMTP("", "")

		resp, err := th.SystemAdminClient.TestEmail(context.Background(), newEmailTestConfig(inbucketHost, inbucketPort))
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	t.Run("tests the submitted settings when the saved ones work", func(t *testing.T) {
		setSavedSMTP(inbucketHost, inbucketPort)

		resp, err := th.SystemAdminClient.TestEmail(context.Background(), newEmailTestConfig("localhost", closedPort))
		CheckErrorID(t, err, "app.admin.test_email.send_failure")
		CheckInternalErrorStatus(t, resp)
	})

	t.Run("accepts a body without ServiceSettings", func(t *testing.T) {
		setSavedSMTP("localhost", closedPort)

		cfg := newEmailTestConfig(inbucketHost, inbucketPort)
		body, err := json.Marshal(map[string]any{"EmailSettings": cfg.EmailSettings})
		require.NoError(t, err)

		resp, err := postRaw(string(body))
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	for name, body := range map[string]string{"empty body": "", "null body": "null"} {
		t.Run(name+" tests the saved settings", func(t *testing.T) {
			setSavedSMTP(inbucketHost, inbucketPort)
			resp, err := postRaw(body)
			require.NoError(t, err)
			CheckOKStatus(t, resp)

			setSavedSMTP("localhost", closedPort)
			resp, err = postRaw(body)
			CheckErrorID(t, err, "app.admin.test_email.send_failure")
			CheckInternalErrorStatus(t, resp)
		})
	}

	t.Run("invalid body", func(t *testing.T) {
		setSavedSMTP(inbucketHost, inbucketPort)

		resp, err := postRaw("{not json")
		CheckErrorID(t, err, "api.context.invalid_body_param.app_error")
		CheckBadRequestStatus(t, resp)
	})

	t.Run("empty email settings", func(t *testing.T) {
		cfg := newEmailTestConfig(inbucketHost, inbucketPort)
		cfg.EmailSettings = model.EmailSettings{}
		resp, err := th.SystemAdminClient.TestEmail(context.Background(), cfg)
		require.Error(t, err)
		CheckErrorID(t, err, "api.file.test_connection_email_settings_nil.app_error")
		CheckBadRequestStatus(t, resp)
	})

	t.Run("as system manager, tests the saved SMTP settings", func(t *testing.T) {
		th.LoginSystemManager(t)
		setSavedSMTP(inbucketHost, inbucketPort)

		resp, err := th.SystemManagerClient.TestEmail(context.Background(), newEmailTestConfig("localhost", closedPort))
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		setSavedSMTP("localhost", closedPort)
		resp, err = th.SystemManagerClient.TestEmail(context.Background(), newEmailTestConfig(inbucketHost, inbucketPort))
		CheckErrorID(t, err, "app.admin.test_email.send_failure")
		CheckInternalErrorStatus(t, resp)
	})

	t.Run("as restricted system admin", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })

		resp, err := th.SystemAdminClient.TestEmail(context.Background(), newEmailTestConfig(inbucketHost, inbucketPort))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})
}

func newEmailTestConfig(server, port string) *model.Config {
	es := model.EmailSettings{}
	es.SetDefaults(false)
	es.SMTPServer = new(server)
	es.SMTPPort = new(port)
	es.SMTPPassword = new("")
	es.FeedbackName = new("")
	es.FeedbackEmail = new("some-addr@test.com")
	es.ReplyToAddress = new("some-addr@test.com")
	es.ConnectionSecurity = new("")
	es.SMTPUsername = new("")
	es.EnableSMTPAuth = new(false)
	es.SkipServerCertificateVerification = new(true)
	es.SendEmailNotifications = new(false)
	es.SMTPServerTimeout = new(15)

	return &model.Config{
		ServiceSettings: model.ServiceSettings{
			SiteURL: new(""),
		},
		EmailSettings: es,
	}
}

// Serial: MM_EMAILSETTINGS_SMTPSERVER is set in CI and would override the saved SMTP server.
func TestEmailTestPasswordPlaceholder(t *testing.T) {
	unsetSMTPServerEnvOverride(t)
	th := Setup(t)

	authPort, passwords := smtpPlainAuthRecorder(t)

	newAuthConfig := func() *model.Config {
		cfg := newEmailTestConfig("127.0.0.1", authPort)
		*cfg.EmailSettings.EnableSMTPAuth = true
		*cfg.EmailSettings.ConnectionSecurity = model.ConnSecurityTLS
		*cfg.EmailSettings.SMTPUsername = "smtp-user"
		*cfg.EmailSettings.SMTPPassword = model.FakeSetting
		return cfg
	}

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.EmailSettings = newAuthConfig().EmailSettings
		*cfg.EmailSettings.SMTPPassword = "smtp-password"
	})

	t.Run("sends the saved password when server, port and username match", func(t *testing.T) {
		resp, err := th.SystemAdminClient.TestEmail(context.Background(), newAuthConfig())
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		select {
		case password := <-passwords:
			assert.Equal(t, "smtp-password", password)
		case <-time.After(5 * time.Second):
			require.Fail(t, "the SMTP server received no AUTH command")
		}
	})

	for name, modify := range map[string]func(*model.EmailSettings){
		"server":   func(es *model.EmailSettings) { *es.SMTPServer = "other.example.com" },
		"port":     func(es *model.EmailSettings) { *es.SMTPPort = "1" },
		"username": func(es *model.EmailSettings) { *es.SMTPUsername = "other-user" },
	} {
		t.Run("asks to re-enter the password when the "+name+" changed", func(t *testing.T) {
			cfg := newAuthConfig()
			modify(&cfg.EmailSettings)

			resp, err := th.SystemAdminClient.TestEmail(context.Background(), cfg)
			CheckErrorID(t, err, "api.admin.test_email.reenter_password")
			CheckBadRequestStatus(t, resp)
		})
	}

	t.Run("ignores the placeholder when SMTP authentication is off", func(t *testing.T) {
		cfg := newAuthConfig()
		*cfg.EmailSettings.EnableSMTPAuth = false
		*cfg.EmailSettings.SMTPUsername = "other-user"

		resp, err := th.SystemAdminClient.TestEmail(context.Background(), cfg)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		select {
		case password := <-passwords:
			require.Failf(t, "a password was sent", "password: %q", password)
		default:
		}
	})

	t.Run("asks to re-enter the password when certificate verification is turned off", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.SkipServerCertificateVerification = false
		})

		resp, err := th.SystemAdminClient.TestEmail(context.Background(), newAuthConfig())
		CheckErrorID(t, err, "api.admin.test_email.reenter_password")
		CheckBadRequestStatus(t, resp)

		select {
		case password := <-passwords:
			require.Failf(t, "the saved password was sent", "password: %q", password)
		default:
		}
	})
}

// smtpPlainAuthRecorder starts an SMTP server over implicit TLS that accepts AUTH PLAIN and any
// mail, and sends the password of each login to the returned channel.
func smtpPlainAuthRecorder(t *testing.T) (string, <-chan string) {
	t.Helper()

	// net/smtp only sends credentials over TLS; borrow httptest's self-signed certificate.
	certSource := httptest.NewUnstartedServer(http.NotFoundHandler())
	certSource.StartTLS()
	cert := certSource.TLS.Certificates[0]
	certSource.Close()

	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })

	passwords := make(chan string, 10)
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				tc := textproto.NewConn(conn)
				_ = tc.PrintfLine("220 localhost ESMTP")
				inData := false
				for {
					line, readErr := tc.ReadLine()
					if readErr != nil {
						return
					}
					if inData {
						if line == "." {
							inData = false
							_ = tc.PrintfLine("250 OK")
						}
						continue
					}
					switch cmd := strings.ToUpper(line); {
					case strings.HasPrefix(cmd, "EHLO"):
						_ = tc.PrintfLine("250-localhost")
						_ = tc.PrintfLine("250 AUTH PLAIN")
					case strings.HasPrefix(cmd, "AUTH PLAIN "):
						decoded, _ := base64.StdEncoding.DecodeString(line[len("AUTH PLAIN "):])
						if parts := strings.SplitN(string(decoded), "\x00", 3); len(parts) == 3 {
							passwords <- parts[2]
						}
						_ = tc.PrintfLine("235 OK")
					case cmd == "DATA":
						inData = true
						_ = tc.PrintfLine("354 Go ahead")
					case cmd == "QUIT":
						_ = tc.PrintfLine("221 Bye")
						return
					default:
						_ = tc.PrintfLine("250 OK")
					}
				}
			}()
		}
	}()

	return strconv.Itoa(listener.Addr().(*net.TCPAddr).Port), passwords
}

func TestGenerateSupportPacket(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.LoginSystemManager(t)

	t.Run("system admin and local client can generate Support Packet", func(t *testing.T) {
		l := model.NewTestLicense()
		th.App.Srv().SetLicense(l)

		th.TestForSystemAdminAndLocal(t, func(t *testing.T, c *model.Client4) {
			file, filename, resp, err := th.SystemAdminClient.GenerateSupportPacket(context.Background())
			require.NoError(t, err)

			assert.Contains(t, filename, "mm_support_packet_My_awesome_Company_")

			d, err := io.ReadAll(file)
			require.NoError(t, err)
			assert.NotZero(t, len(d))

			// Verify that the Cache-Control header is set to prevent caching
			assert.Equal(t, "no-cache, no-store, must-revalidate", resp.Header.Get("Cache-Control"))
		})
	})

	t.Run("Using system admin and local client but with RestrictSystemAdmin true", func(t *testing.T) {
		originalRestrictSystemAdminVal := *th.App.Config().ExperimentalSettings.RestrictSystemAdmin
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })
		defer func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ExperimentalSettings.RestrictSystemAdmin = originalRestrictSystemAdminVal
			})
		}()

		th.TestForSystemAdminAndLocal(t, func(t *testing.T, c *model.Client4) {
			_, _, resp, err := th.SystemAdminClient.GenerateSupportPacket(context.Background())
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
		})
	})

	t.Run("As a system role, not system admin", func(t *testing.T) {
		_, _, resp, err := th.SystemManagerClient.GenerateSupportPacket(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("As a Regular User", func(t *testing.T) {
		_, _, resp, err := th.Client.GenerateSupportPacket(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("Server with no License", func(t *testing.T) {
		_, err := th.SystemAdminClient.RemoveLicenseFile(context.Background())
		require.NoError(t, err)

		_, _, resp, err := th.SystemAdminClient.GenerateSupportPacket(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})
}

func TestSupportPacketFileName(t *testing.T) {
	mainHelper.Parallel(t)
	tests := map[string]struct {
		now          time.Time
		customerName string
		expected     string
	}{
		"standard case": {
			now:          time.Date(2023, 11, 12, 13, 14, 15, 0, time.UTC),
			customerName: "TestCustomer",
			expected:     "mm_support_packet_TestCustomer_2023-11-12T13-14.zip",
		},
		"customer name with special characters": {
			now:          time.Date(2023, 11, 12, 13, 14, 15, 0, time.UTC),
			customerName: "Test/Customer:Name",
			expected:     "mm_support_packet_Test_Customer_Name_2023-11-12T13-14.zip",
		},
		"empty customer name": {
			now:          time.Date(2023, 10, 10, 10, 10, 10, 0, time.UTC),
			customerName: "",
			expected:     "mm_support_packet__2023-10-10T10-10.zip",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			result := supportPacketFileName(tt.now, tt.customerName)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestSiteURLTest(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	client := th.Client

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/valid/api/v4/system/ping") {
			w.WriteHeader(200)
		} else {
			w.WriteHeader(400)
		}
	}))
	defer ts.Close()

	validSiteURL := ts.URL + "/valid"
	invalidSiteURL := ts.URL + "/invalid"

	t.Run("as system admin", func(t *testing.T) {
		resp, err := th.SystemAdminClient.TestSiteURL(context.Background(), "")
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		resp, err = th.SystemAdminClient.TestSiteURL(context.Background(), invalidSiteURL)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		resp, err = th.SystemAdminClient.TestSiteURL(context.Background(), validSiteURL)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	t.Run("as system user", func(t *testing.T) {
		resp, err := client.TestSiteURL(context.Background(), validSiteURL)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("as restricted system admin", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })

		resp, err := client.TestSiteURL(context.Background(), validSiteURL)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})
}

func TestDatabaseRecycle(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	client := th.Client

	t.Run("as system user", func(t *testing.T) {
		resp, err := client.DatabaseRecycle(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("as system admin", func(t *testing.T) {
		_, err := th.SystemAdminClient.DatabaseRecycle(context.Background())
		require.NoError(t, err)
	})

	t.Run("as restricted system admin", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })

		resp, err := th.SystemAdminClient.DatabaseRecycle(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})
}

func TestInvalidateCaches(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	client := th.Client

	t.Run("as system user", func(t *testing.T) {
		resp, err := client.InvalidateCaches(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("as system admin", func(t *testing.T) {
		_, err := th.SystemAdminClient.InvalidateCaches(context.Background())
		require.NoError(t, err)
	})

	t.Run("as restricted system admin", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })

		resp, err := th.SystemAdminClient.InvalidateCaches(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})
}

func TestGetLogs(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	testID := model.NewId()
	expectedMessages := make([]string, 0, 20)
	for i := range 20 {
		message := fmt.Sprintf("getlogs_verify_%s_%d", testID, i)
		expectedMessages = append(expectedMessages, message)
		th.TestLogger.Info(message)
	}

	err := th.TestLogger.Flush()
	require.NoError(t, err, "failed to flush log")

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, c *model.Client4) {
		var logs []string
		containsLogMessage := func(logs []string, expected string) bool {
			for _, logLine := range logs {
				if strings.Contains(logLine, expected) {
					return true
				}
			}
			return false
		}
		containsExpectedMessages := func(logs []string) bool {
			for _, expected := range expectedMessages {
				if !containsLogMessage(logs, expected) {
					return false
				}
			}
			return true
		}

		require.Eventually(t, func() bool {
			logs, _, err = c.GetLogs(context.Background(), 0, 200)
			if err != nil {
				return false
			}

			return containsExpectedMessages(logs)
		}, 5*time.Second, 25*time.Millisecond)

		for _, expected := range expectedMessages {
			assert.Truef(t, containsLogMessage(logs, expected), "Log lines don't contain %q", expected)
		}

		logs, _, err = c.GetLogs(context.Background(), 1, 10)
		require.NoError(t, err)
		require.Len(t, logs, 10)

		logs, _, err = c.GetLogs(context.Background(), -1, -1)
		require.NoError(t, err)
		require.NotEmpty(t, logs, "should not be empty")
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, c *model.Client4) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })
		_, resp, err2 := th.Client.GetLogs(context.Background(), 0, 10)
		require.Error(t, err2)
		CheckForbiddenStatus(t, resp)
	})

	_, resp, err := th.Client.GetLogs(context.Background(), 0, 10)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	_, err = th.Client.Logout(context.Background())
	require.NoError(t, err)

	_, resp, err = th.Client.GetLogs(context.Background(), 0, 10)
	require.Error(t, err)
	CheckUnauthorizedStatus(t, resp)
}

func TestQueryLogs(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	testID := model.NewId()
	expectedMessages := make([]string, 0, 5)
	for i := range 5 {
		message := fmt.Sprintf("querylogs_verify_%s_%d", testID, i)
		expectedMessages = append(expectedMessages, message)
		th.TestLogger.Info(message)
	}
	require.NoError(t, th.TestLogger.Flush(), "failed to flush log")

	containsAllMessages := func(combined string) bool {
		for _, expected := range expectedMessages {
			if !strings.Contains(combined, expected) {
				return false
			}
		}
		return true
	}

	// waitForFilteredLogs queries with the filter, asserting a successful response, and
	// polls until the expected messages appear (log availability after Flush is
	// asynchronous). It returns the per-node lines from the last response.
	waitForFilteredLogs := func(t *testing.T, filter *model.LogFilter) map[string][]json.RawMessage {
		t.Helper()
		var nodes map[string][]json.RawMessage
		require.Eventually(t, func() bool {
			decoded, _, err := th.SystemAdminClient.QueryLogs(context.Background(), 0, 200, filter)
			if err != nil {
				return false
			}

			var combined strings.Builder
			for _, lines := range decoded {
				for _, line := range lines {
					combined.Write(line)
				}
			}
			if !containsAllMessages(combined.String()) {
				return false
			}
			nodes = decoded
			return true
		}, 5*time.Second, 25*time.Millisecond, "expected logged messages to be returned")
		return nodes
	}

	t.Run("empty bounds return unfiltered logs", func(t *testing.T) {
		nodes := waitForFilteredLogs(t, &model.LogFilter{DateFrom: "", DateTo: ""})
		require.Contains(t, nodes, "default")
	})

	t.Run("valid bounds are accepted and still return matching logs", func(t *testing.T) {
		filter := &model.LogFilter{
			DateFrom: "2000-01-01 00:00:00.000 +00:00",
			DateTo:   "2100-01-01 00:00:00.000 +00:00",
		}
		nodes := waitForFilteredLogs(t, filter)
		require.Contains(t, nodes, "default")
	})

	t.Run("a filter matching nothing keeps the node key with an empty array", func(t *testing.T) {
		nodes, _, err := th.SystemAdminClient.QueryLogs(context.Background(), 0, 200, &model.LogFilter{DateFrom: "2100-01-01 00:00:00.000 +00:00"})
		require.NoError(t, err)
		require.Contains(t, nodes, "default")
		assert.NotNil(t, nodes["default"], "expected [] rather than null")
		assert.Empty(t, nodes["default"])
	})

	t.Run("server_names without the local node returns no entries", func(t *testing.T) {
		nodes, _, err := th.SystemAdminClient.QueryLogs(context.Background(), 0, 200, &model.LogFilter{ServerNames: []string{"unknown"}})
		require.NoError(t, err)
		assert.Empty(t, nodes)
	})

	t.Run("server_names default returns only the local node", func(t *testing.T) {
		nodes, _, err := th.SystemAdminClient.QueryLogs(context.Background(), 0, 200, &model.LogFilter{ServerNames: []string{"default", "unknown"}})
		require.NoError(t, err)
		assert.Equal(t, []string{"default"}, slices.Collect(maps.Keys(nodes)))
	})

	t.Run("malformed date_from is rejected with 400", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.QueryLogs(context.Background(), 0, 200, &model.LogFilter{DateFrom: "not-a-date", DateTo: ""})
		CheckErrorID(t, err, "model.log_filter.is_valid.date_from.app_error")
		CheckBadRequestStatus(t, resp)
	})

	t.Run("malformed date_to is rejected with 400", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.QueryLogs(context.Background(), 0, 200, &model.LogFilter{DateFrom: "", DateTo: "also-not-a-date"})
		CheckErrorID(t, err, "model.log_filter.is_valid.date_to.app_error")
		CheckBadRequestStatus(t, resp)
	})

	t.Run("null filter is rejected with 400", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.QueryLogs(context.Background(), 0, 200, nil)
		CheckErrorID(t, err, "api.system.logs.invalidFilter")
		CheckBadRequestStatus(t, resp)
	})

	t.Run("undecodable filter is rejected with 400", func(t *testing.T) {
		resp, err := th.SystemAdminClient.DoAPIPost(context.Background(), "/logs/query", "{")
		CheckErrorID(t, err, "api.system.logs.invalidFilter")
		defer resp.Body.Close()
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("search returns only matching entries, ignoring case", func(t *testing.T) {
		nodes := waitForFilteredLogs(t, &model.LogFilter{Search: strings.ToUpper("querylogs_verify_" + testID)})
		require.Len(t, nodes["default"], len(expectedMessages))
		for _, line := range nodes["default"] {
			assert.Contains(t, string(line), testID)
		}
	})

	t.Run("overlong search is rejected with 400", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.QueryLogs(context.Background(), 0, 200, &model.LogFilter{Search: strings.Repeat("a", model.LogFilterSearchMaxLength+1)})
		CheckErrorID(t, err, "model.log_filter.is_valid.search.app_error")
		CheckBadRequestStatus(t, resp)
	})

	t.Run("local mode returns matching entries", func(t *testing.T) {
		filter := &model.LogFilter{Search: "querylogs_verify_" + testID}
		require.Eventually(t, func() bool {
			nodes, _, err := th.LocalClient.QueryLogs(context.Background(), 0, 200, filter)
			return err == nil && len(nodes["default"]) == len(expectedMessages)
		}, 5*time.Second, 25*time.Millisecond, "expected the local API to return the logged messages")
	})

	t.Run("non-admin is forbidden", func(t *testing.T) {
		_, resp, err := th.Client.QueryLogs(context.Background(), 0, 200, &model.LogFilter{})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})
}

func TestLogsAudit(t *testing.T) {
	logFile, err := os.CreateTemp("", "logs_audit.log")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, logFile.Close())
		require.NoError(t, os.Remove(logFile.Name()))
	})

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.ExperimentalAuditSettings.FileEnabled = new(true)
		cfg.ExperimentalAuditSettings.FileName = new(logFile.Name())
	})

	_, _, err = th.SystemAdminClient.GetLogs(context.Background(), 0, 1)
	require.NoError(t, err)
	_, _, err = th.SystemAdminClient.QueryLogs(context.Background(), 0, 1, &model.LogFilter{})
	require.NoError(t, err)
	_, _, err = th.SystemAdminClient.DownloadFilteredLogs(context.Background(), &model.LogFilter{ServerNames: []string{"default"}, LogLevels: []string{"error"}})
	require.NoError(t, err)

	require.NoError(t, th.Server.Audit.Flush())
	require.NoError(t, logFile.Sync())
	data, err := os.ReadFile(logFile.Name())
	require.NoError(t, err)

	for _, event := range []string{model.AuditEventGetLogs, model.AuditEventQueryLogs, model.AuditEventDownloadLogs} {
		var entries []*AuditEntry
		for line := range strings.SplitSeq(string(data), "\n") {
			if entry := FindAuditEntry(line, event, th.SystemAdminUser.Id); entry != nil {
				entries = append(entries, entry)
			}
		}

		require.Len(t, entries, 1, event)
		assert.Equal(t, model.AuditStatusSuccess, entries[0].Status, event)
	}

	download := FindAuditEntry(string(data), model.AuditEventDownloadLogs, th.SystemAdminUser.Id)
	require.NotNil(t, download)
	meta, ok := download.Raw["meta"].(map[string]any)
	require.True(t, ok, "%v", download.Raw)
	assert.Equal(t, "default", meta["server_name"])
	filter, ok := meta["filter"].(map[string]any)
	require.True(t, ok, "%v", meta)
	assert.Equal(t, []any{"error"}, filter["log_levels"])
}

func TestDecodeLogLines(t *testing.T) {
	t.Run("decodes JSON lines and skips the others", func(t *testing.T) {
		entries := decodeLogLines([]string{
			`{"level":"info","msg":"first"}`,
			"2026-11-05T12:00:00.000Z info plain text",
			`{"level":"warn","msg":"second"}`,
			"another plain line",
		})
		require.Equal(t, []any{
			map[string]any{"level": "info", "msg": "first"},
			map[string]any{"level": "warn", "msg": "second"},
		}, entries)
	})

	t.Run("no lines", func(t *testing.T) {
		entries := decodeLogLines(nil)
		require.NotNil(t, entries, "a node without lines is still sent as an empty array")
		assert.Empty(t, entries)
	})
}

func TestDownloadLogs(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	for i := range 20 {
		th.TestLogger.Info(strconv.Itoa(i))
	}
	err := th.TestLogger.Flush()
	require.NoError(t, err, "failed to flush log")

	logFile := config.GetLogFileLocation(*th.App.Config().LogSettings.FileLocation)

	t.Run("Download Logs as system admin", func(t *testing.T) {
		resData, resp, err2 := th.SystemAdminClient.DownloadLogs(context.Background())
		require.NoError(t, err2)

		require.Equal(t, "text/plain", resp.Header.Get("Content-Type"))
		require.Regexp(t, `^attachment;filename="mattermost_\d{8}T\d{6}Z\.log"`, resp.Header.Get("Content-Disposition"))
		require.Equal(t, "no-cache, no-store, must-revalidate", resp.Header.Get("Cache-Control"))

		bodyString := string(resData)
		for i := range 20 {
			assert.Contains(t, bodyString, fmt.Sprintf(`"msg":"%d"`, i))
		}

		onDisk, err2 := os.ReadFile(logFile)
		require.NoError(t, err2)
		assert.True(t, bytes.HasPrefix(onDisk, resData), "the download is the log file as it is on disk")
	})

	t.Run("filtered download has every matching line as it is in the file", func(t *testing.T) {
		marker := "downloadlogs_" + model.NewId()
		for i := range 30 {
			if i%3 == 0 {
				th.TestLogger.Error(marker, mlog.Int("seq", i))
			} else {
				th.TestLogger.Info(marker, mlog.Int("seq", i))
			}
		}
		require.NoError(t, th.TestLogger.Flush())

		resData, resp, err2 := th.SystemAdminClient.DownloadFilteredLogs(context.Background(), &model.LogFilter{Search: strings.ToUpper(marker), LogLevels: []string{"error"}})
		require.NoError(t, err2)
		require.Regexp(t, `^attachment;filename="mattermost_filtered_\d{8}T\d{6}Z\.log"`, resp.Header.Get("Content-Disposition"))

		onDisk, err2 := os.ReadFile(logFile)
		require.NoError(t, err2)
		var want bytes.Buffer
		for line := range strings.SplitAfterSeq(string(onDisk), "\n") {
			if strings.Contains(line, marker) && strings.Contains(line, `"level":"error"`) {
				want.WriteString(line)
			}
		}
		assert.Equal(t, 10, strings.Count(want.String(), "\n"))
		assert.Equal(t, want.String(), string(resData))
	})

	t.Run("a filter matching nothing downloads an empty file", func(t *testing.T) {
		resData, resp, err2 := th.SystemAdminClient.DownloadFilteredLogs(context.Background(), &model.LogFilter{Search: "nothing logs this " + model.NewId()})
		require.NoError(t, err2)
		require.Regexp(t, `^attachment;filename="mattermost_filtered_`, resp.Header.Get("Content-Disposition"))
		assert.Empty(t, resData)
	})

	t.Run("the local node by name", func(t *testing.T) {
		resData, resp, err2 := th.SystemAdminClient.DownloadFilteredLogs(context.Background(), &model.LogFilter{ServerNames: []string{"default"}})
		require.NoError(t, err2)
		assert.Contains(t, string(resData), `"msg":"0"`)
		assert.Regexp(t, `^attachment;filename="mattermost_\d{8}T\d{6}Z\.log"`, resp.Header.Get("Content-Disposition"), "a server name isn't a filter")
	})

	t.Run("an unknown node is not found", func(t *testing.T) {
		_, resp, err2 := th.SystemAdminClient.DownloadFilteredLogs(context.Background(), &model.LogFilter{ServerNames: []string{"node-2"}})
		CheckErrorID(t, err2, "app.admin.log_file_node.not_found.app_error")
		CheckNotFoundStatus(t, resp)
	})

	t.Run("invalid parameters are rejected", func(t *testing.T) {
		for query, errorID := range map[string]string{
			"?server_name=a&server_name=b": "model.log_filter.download_query.server_name.app_error",
			"?fields=not-json":             "model.log_filter.download_query.fields.app_error",
			"?date_from=yesterday":         "model.log_filter.is_valid.date_from.app_error",
			"?search=" + strings.Repeat("a", model.LogFilterSearchMaxLength+1): "model.log_filter.is_valid.search.app_error",
		} {
			resp, err2 := th.SystemAdminClient.DoAPIGet(context.Background(), "/logs/download"+query, "")
			CheckErrorID(t, err2, errorID)
			CheckBadRequestStatus(t, model.BuildResponse(resp))
		}
	})

	t.Run("get_logs is enough", func(t *testing.T) {
		th.AddPermissionToRole(t, model.PermissionGetLogs.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionGetLogs.Id, model.SystemUserRoleId)

		resData, _, err2 := th.Client.DownloadFilteredLogs(context.Background(), &model.LogFilter{LogLevels: []string{"info"}})
		require.NoError(t, err2)
		assert.Contains(t, string(resData), `"msg":"0"`)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, c *model.Client4) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })
		_, resp, err2 := th.Client.DownloadLogs(context.Background())
		require.Error(t, err2)
		CheckForbiddenStatus(t, resp)
	})

	_, resp, err := th.Client.DownloadLogs(context.Background())
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	_, resp, err = th.Client.DownloadFilteredLogs(context.Background(), &model.LogFilter{Search: "a"})
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	_, err = th.Client.Logout(context.Background())
	require.NoError(t, err)

	_, resp, err = th.Client.DownloadLogs(context.Background())
	require.Error(t, err)
	CheckUnauthorizedStatus(t, resp)
}

// downloadLogsCluster stands in for the other nodes of a cluster, writing each node's log file to
// the file store as the node would.
type downloadLogsCluster struct {
	testlib.FakeClusterInterface
	fileBackend filestore.FileBackend

	// Read by the server's goroutines while the test sets them
	mut         sync.Mutex
	hostname    string
	uploadErr   *model.AppError
	uploadDelay time.Duration
	lastFilter  *model.LogFilter
}

func (c *downloadLogsCluster) set(update func(c *downloadLogsCluster)) {
	c.mut.Lock()
	defer c.mut.Unlock()
	update(c)
}

func (c *downloadLogsCluster) GetMyClusterInfo() *model.ClusterInfo {
	c.mut.Lock()
	defer c.mut.Unlock()
	return &model.ClusterInfo{Hostname: c.hostname}
}

func (c *downloadLogsCluster) UploadNodeLogFile(rctx request.CTX, nodeName, uploadID string, logFilter *model.LogFilter) *model.AppError {
	c.mut.Lock()
	c.lastFilter = logFilter
	uploadErr, uploadDelay := c.uploadErr, c.uploadDelay
	c.mut.Unlock()

	time.Sleep(uploadDelay)
	if uploadErr != nil {
		return uploadErr
	}
	if _, err := c.fileBackend.WriteFile(strings.NewReader("matching lines of "+nodeName+"\n"), platform.LogUploadPath(uploadID)); err != nil {
		return model.NewAppError("UploadNodeLogFile", "test.write_failed", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return nil
}

func TestDownloadLogsInCluster(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) { *cfg.ServiceSettings.WriteTimeout = 1 })

	cluster := &downloadLogsCluster{hostname: "node-1", fileBackend: th.App.FileBackend()}
	th.Server.Platform().SetCluster(cluster)
	th.App.Srv().SetLicense(model.NewTestLicense("cluster"))
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ClusterSettings.Enable = true })
	lastFilter := func() *model.LogFilter {
		cluster.mut.Lock()
		defer cluster.mut.Unlock()
		return cluster.lastFilter
	}

	t.Run("another node's log comes from the node", func(t *testing.T) {
		filter := &model.LogFilter{ServerNames: []string{"node-2"}, LogLevels: []string{"error"}}
		resData, resp, err := th.SystemAdminClient.DownloadFilteredLogs(context.Background(), filter)
		require.NoError(t, err)

		assert.Equal(t, "matching lines of node-2\n", string(resData))
		assert.Equal(t, filter, lastFilter())
		assert.Regexp(t, `^attachment;filename="mattermost_filtered_node-2_\d{8}T\d{6}Z\.log"`, resp.Header.Get("Content-Disposition"))

		files, err := th.App.FileBackend().ListDirectory("server_logs_tmp")
		require.NoError(t, err)
		assert.Empty(t, files, "the node's file is removed once sent")
	})

	t.Run("another node's complete log file is named after the node", func(t *testing.T) {
		resData, resp, err := th.SystemAdminClient.DownloadFilteredLogs(context.Background(), &model.LogFilter{ServerNames: []string{"node-3"}})
		require.NoError(t, err)

		assert.Equal(t, "matching lines of node-3\n", string(resData))
		assert.Regexp(t, `^attachment;filename="mattermost_node-3_\d{8}T\d{6}Z\.log"`, resp.Header.Get("Content-Disposition"))
	})

	t.Run("waiting for a node longer than the write timeout doesn't cut the download off", func(t *testing.T) {
		cluster.set(func(c *downloadLogsCluster) { c.uploadDelay = 2 * time.Second })
		t.Cleanup(func() { cluster.set(func(c *downloadLogsCluster) { c.uploadDelay = 0 }) })

		resData, _, err := th.SystemAdminClient.DownloadFilteredLogs(context.Background(), &model.LogFilter{ServerNames: []string{"node-2"}, LogLevels: []string{"error"}})
		require.NoError(t, err)
		assert.Equal(t, "matching lines of node-2\n", string(resData))
	})

	t.Run("a node that fails after the write timeout is still reported", func(t *testing.T) {
		cluster.set(func(c *downloadLogsCluster) {
			c.uploadDelay = 2 * time.Second
			c.uploadErr = model.NewAppError("UploadLogFile", "ent.cluster.upload_log_file.app_error", nil, "", http.StatusInternalServerError)
		})
		t.Cleanup(func() {
			cluster.set(func(c *downloadLogsCluster) {
				c.uploadDelay = 0
				c.uploadErr = nil
			})
		})

		_, resp, err := th.SystemAdminClient.DownloadFilteredLogs(context.Background(), &model.LogFilter{ServerNames: []string{"node-2"}})
		CheckErrorID(t, err, "ent.cluster.upload_log_file.app_error")
		CheckInternalErrorStatus(t, resp)
	})

	t.Run("a node that fails is an error, not an empty file", func(t *testing.T) {
		cluster.set(func(c *downloadLogsCluster) {
			c.uploadErr = model.NewAppError("UploadLogFile", "ent.cluster.timeout.error", nil, "", http.StatusGatewayTimeout)
		})
		t.Cleanup(func() { cluster.set(func(c *downloadLogsCluster) { c.uploadErr = nil }) })

		resp, err := th.SystemAdminClient.DoAPIGet(context.Background(), "/logs/download?server_name=node-2", "")
		CheckErrorID(t, err, "ent.cluster.timeout.error")
		require.NotNil(t, resp)
		assert.Equal(t, http.StatusGatewayTimeout, resp.StatusCode)
		assert.Empty(t, resp.Header.Get("Content-Disposition"))
	})

	t.Run("the node's name in the file name is sanitized", func(t *testing.T) {
		t.Cleanup(func() { cluster.set(func(c *downloadLogsCluster) { c.hostname = "node-1" }) })
		for _, hostname := range []string{"../../etc/passwd", `..\..\boot.ini`, "node\x00name", "node\r\nContent-Type: text/html", `node";filename="evil.exe`} {
			cluster.set(func(c *downloadLogsCluster) { c.hostname = hostname })
			_, resp, err := th.SystemAdminClient.DownloadLogs(context.Background())
			require.NoError(t, err, hostname)

			disposition := resp.Header.Get("Content-Disposition")
			assert.Regexp(t, `^attachment;filename="mattermost_[A-Za-z0-9._-]+_\d{8}T\d{6}Z\.log"; filename\*=UTF-8''mattermost_[A-Za-z0-9._-]+_\d{8}T\d{6}Z\.log$`, disposition, hostname)
			assert.NotContains(t, disposition, "..", hostname)
		}
	})
}

func TestDeadlineWriterStart(t *testing.T) {
	// The compressing writer holds headers back until it sees enough of the body, so start has to
	// get them past it for a long scan's response to show it's alive
	rec := httptest.NewRecorder()
	handler := gzhttp.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dw := &deadlineWriter{ResponseWriter: w, controller: http.NewResponseController(w), filename: "mattermost.log"}
		dw.start()
		require.True(t, rec.Flushed, "the headers are sent before any line")
		assert.Contains(t, rec.Result().Header.Get("Content-Disposition"), "mattermost.log")

		_, err := dw.Write([]byte("line\n"))
		require.NoError(t, err)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v4/logs/download", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Get("Content-Encoding"))
	assert.Equal(t, "line\n", rec.Body.String())
}

func TestLogDownloadFilename(t *testing.T) {
	now := time.Date(2026, 12, 13, 15, 48, 5, 0, time.FixedZone("CET", 3600))

	assert.Equal(t, "mattermost_20261213T144805Z.log", logDownloadFilename("", false, now))
	assert.Equal(t, "mattermost_filtered_20261213T144805Z.log", logDownloadFilename("", true, now))
	assert.Equal(t, "mattermost_app-1.example.com_20261213T144805Z.log", logDownloadFilename("app-1.example.com", false, now))
	assert.Equal(t, "mattermost_filtered_etc_passwd_20261213T144805Z.log", logDownloadFilename("../../etc/passwd", true, now))
	assert.Equal(t, "mattermost_node_name_20261213T144805Z.log", logDownloadFilename("node\x00name", false, now))
	assert.Equal(t, "mattermost_20261213T144805Z.log", logDownloadFilename("...", false, now), "nothing left of the name")
	assert.Equal(t, "mattermost_"+strings.Repeat("a", logDownloadFilenameNodeMaxLength)+"_20261213T144805Z.log", logDownloadFilename(strings.Repeat("a", 300), false, now))
}

func TestPostLog(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	client := th.Client

	enableDev := *th.App.Config().ServiceSettings.EnableDeveloper
	defer func() {
		*th.App.Config().ServiceSettings.EnableDeveloper = enableDev
	}()
	*th.App.Config().ServiceSettings.EnableDeveloper = true

	message := make(map[string]string)
	message["level"] = "ERROR"
	message["message"] = "this is a test"

	_, _, err := client.PostLog(context.Background(), message)
	require.NoError(t, err)

	*th.App.Config().ServiceSettings.EnableDeveloper = false

	_, _, err = client.PostLog(context.Background(), message)
	require.NoError(t, err)

	*th.App.Config().ServiceSettings.EnableDeveloper = true

	_, err = client.Logout(context.Background())
	require.NoError(t, err)

	_, _, err = client.PostLog(context.Background(), message)
	require.NoError(t, err)

	*th.App.Config().ServiceSettings.EnableDeveloper = false

	_, resp, err := client.PostLog(context.Background(), message)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	logMessage, _, err := th.SystemAdminClient.PostLog(context.Background(), message)
	require.NoError(t, err)
	require.NotEmpty(t, logMessage, "should return the log message")

	t.Run("system admin error is logged with request context", func(t *testing.T) {
		*th.App.Config().ServiceSettings.EnableDeveloper = false
		msg := "admin error " + model.NewId()
		_, _, err := th.SystemAdminClient.PostLog(context.Background(), map[string]string{"level": "ERROR", "message": msg})
		require.NoError(t, err)

		entry, raw := requireLogEntry(t, th, "Client Logs API Endpoint Message: "+msg)
		assert.Equal(t, "error", entry["level"])
		assert.Equal(t, "client_message", entry["type"])
		assert.NotEmpty(t, entry["session_id"])
		assertRequestContext(t, entry, http.MethodPost, "/api/v4/logs", th.SystemAdminUser.Id)
		assert.Equal(t, 1, strings.Count(raw, `"user_id":`), "user_id should be logged once")
	})

	t.Run("regular user error is downgraded to debug with request context", func(t *testing.T) {
		*th.App.Config().ServiceSettings.EnableDeveloper = false
		th.LoginBasic(t)
		msg := "user error " + model.NewId()
		_, _, err := th.Client.PostLog(context.Background(), map[string]string{"level": "ERROR", "message": msg})
		require.NoError(t, err)

		entry, _ := requireLogEntry(t, th, "Client Logs API Endpoint Message: "+msg)
		assert.Equal(t, "debug", entry["level"])
		assertRequestContext(t, entry, http.MethodPost, "/api/v4/logs", th.BasicUser.Id)
	})
}

func TestGetAnalyticsOld(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	client := th.Client

	rows, resp, err := client.GetAnalyticsOld(context.Background(), "", "")
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)
	require.Nil(t, rows, "should be nil")
	rows, _, err = th.SystemAdminClient.GetAnalyticsOld(context.Background(), "", "")
	require.NoError(t, err)

	found := false
	found2 := false
	for _, row := range rows {
		if row.Name == "unique_user_count" {
			found = true
		} else if row.Name == "inactive_user_count" {
			found2 = true
			assert.True(t, row.Value >= 0)
		}
	}

	assert.True(t, found, "should return unique user count")
	assert.True(t, found2, "should return inactive user count")

	_, _, err = th.SystemAdminClient.GetAnalyticsOld(context.Background(), "post_counts_day", "")
	require.NoError(t, err)

	_, _, err = th.SystemAdminClient.GetAnalyticsOld(context.Background(), "user_counts_with_posts_day", "")
	require.NoError(t, err)

	_, _, err = th.SystemAdminClient.GetAnalyticsOld(context.Background(), "extra_counts", "")
	require.NoError(t, err)

	rows, _, err = th.SystemAdminClient.GetAnalyticsOld(context.Background(), "", th.BasicTeam.Id)
	require.NoError(t, err)

	for _, row := range rows {
		if row.Name == "inactive_user_count" {
			assert.Equal(t, float64(-1), row.Value, "inactive user count should be -1 when team specified")
		}
	}

	rows2, _, err := th.SystemAdminClient.GetAnalyticsOld(context.Background(), "standard", "")
	require.NoError(t, err)
	assert.Equal(t, "total_websocket_connections", rows2[5].Name)
	assert.Equal(t, float64(0), rows2[5].Value)

	WebSocketClient := th.CreateConnectedWebSocketClient(t)
	rows2, _, err = th.SystemAdminClient.GetAnalyticsOld(context.Background(), "standard", "")
	require.NoError(t, err)
	assert.Equal(t, "total_websocket_connections", rows2[5].Name)
	assert.Equal(t, float64(1), rows2[5].Value)
	WebSocketClient.Close()

	// Give it a second for internal webhub counters to be updated after the client disconnects.
	// Test can be flaky otherwise.
	time.Sleep(time.Second)

	rows2, _, err = th.SystemAdminClient.GetAnalyticsOld(context.Background(), "standard", "")
	require.NoError(t, err)
	assert.Equal(t, "total_websocket_connections", rows2[5].Name)
	assert.Equal(t, float64(0), rows2[5].Value)

	_, err = client.Logout(context.Background())
	require.NoError(t, err)

	_, resp, err = client.GetAnalyticsOld(context.Background(), "", th.BasicTeam.Id)
	require.Error(t, err)
	CheckUnauthorizedStatus(t, resp)
}

func TestS3TestConnection(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	client := th.Client

	s3Host := cmp.Or(os.Getenv("CI_MINIO_HOST"), "localhost")

	s3Port := cmp.Or(os.Getenv("CI_MINIO_PORT"), "9000")

	s3Endpoint := fmt.Sprintf("%s:%s", s3Host, s3Port)

	fs := model.FileSettings{}
	fs.SetDefaults(false)

	fs.DriverName = model.NewPointer(model.ImageDriverS3)
	fs.AmazonS3AccessKeyId = model.NewPointer(model.MinioAccessKey)
	fs.AmazonS3SecretAccessKey = model.NewPointer(model.MinioSecretKey)
	fs.AmazonS3Bucket = new("")
	fs.AmazonS3Endpoint = new(s3Endpoint)
	fs.AmazonS3Region = new("")
	fs.AmazonS3PathPrefix = new("")
	fs.AmazonS3SSL = new(false)

	config := model.Config{
		FileSettings: fs,
	}

	t.Run("as system user", func(t *testing.T) {
		resp, err := client.TestS3Connection(context.Background(), &config)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("as system admin", func(t *testing.T) {
		resp, err := th.SystemAdminClient.TestS3Connection(context.Background(), &config)
		CheckBadRequestStatus(t, resp)
		CheckErrorMessage(t, err, "S3 Bucket is required")
		// If this fails, check the test configuration to ensure minio is setup with the
		// `mattermost-test` bucket defined by model.MINIO_BUCKET.
		*config.FileSettings.AmazonS3Bucket = model.MinioBucket
		config.FileSettings.AmazonS3PathPrefix = new("")
		*config.FileSettings.AmazonS3Region = "us-east-1"
		resp, err = th.SystemAdminClient.TestS3Connection(context.Background(), &config)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		config.FileSettings.AmazonS3Region = new("")
		resp, err = th.SystemAdminClient.TestS3Connection(context.Background(), &config)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		config.FileSettings.AmazonS3Bucket = new("Wrong_bucket")
		resp, err = th.SystemAdminClient.TestS3Connection(context.Background(), &config)
		CheckInternalErrorStatus(t, resp)
		CheckErrorID(t, err, "api.file.test_connection_no_bucket.app_error")

		*config.FileSettings.AmazonS3Bucket = "shouldnotcreatenewbucket"
		resp, err = th.SystemAdminClient.TestS3Connection(context.Background(), &config)
		CheckInternalErrorStatus(t, resp)
		CheckErrorID(t, err, "api.file.test_connection_no_bucket.app_error")
	})

	t.Run("with incorrect credentials", func(t *testing.T) {
		configCopy := config
		*configCopy.FileSettings.AmazonS3AccessKeyId = "invalidaccesskey"
		resp, err := th.SystemAdminClient.TestS3Connection(context.Background(), &configCopy)
		CheckInternalErrorStatus(t, resp)
		CheckErrorID(t, err, "api.file.test_connection_auth.app_error")
	})

	t.Run("empty file settings", func(t *testing.T) {
		config.FileSettings = model.FileSettings{}
		resp, err := th.SystemAdminClient.TestS3Connection(context.Background(), &config)
		require.Error(t, err)
		CheckErrorID(t, err, "api.file.test_connection_settings_nil.app_error")
		CheckBadRequestStatus(t, resp)
	})

	t.Run("desanitizes FakeSetting using running config", func(t *testing.T) {
		// Seed the running config with valid Minio credentials so the
		// running config's AmazonS3SecretAccessKey is the real secret.
		th.App.UpdateConfig(func(c *model.Config) {
			c.FileSettings.DriverName = model.NewPointer(model.ImageDriverS3)
			c.FileSettings.AmazonS3AccessKeyId = model.NewPointer(model.MinioAccessKey)
			c.FileSettings.AmazonS3SecretAccessKey = model.NewPointer(model.MinioSecretKey)
			c.FileSettings.AmazonS3Bucket = model.NewPointer(model.MinioBucket)
			c.FileSettings.AmazonS3Endpoint = model.NewPointer(s3Endpoint)
			c.FileSettings.AmazonS3Region = model.NewPointer("us-east-1")
			c.FileSettings.AmazonS3PathPrefix = model.NewPointer("")
			c.FileSettings.AmazonS3SSL = model.NewPointer(false)
		})

		// Build a request body that mirrors what the System Console sends
		// after the admin clicks Test Connection without re-entering the
		// secret: every field present, but the secret slot is the
		// FakeSetting placeholder.
		body := model.Config{FileSettings: model.FileSettings{}}
		body.FileSettings.SetDefaults(false)
		body.FileSettings.DriverName = model.NewPointer(model.ImageDriverS3)
		body.FileSettings.AmazonS3AccessKeyId = model.NewPointer(model.MinioAccessKey)
		body.FileSettings.AmazonS3SecretAccessKey = model.NewPointer(model.FakeSetting)
		body.FileSettings.AmazonS3Bucket = model.NewPointer(model.MinioBucket)
		body.FileSettings.AmazonS3Endpoint = model.NewPointer(s3Endpoint)
		body.FileSettings.AmazonS3Region = model.NewPointer("us-east-1")
		body.FileSettings.AmazonS3PathPrefix = model.NewPointer("")
		body.FileSettings.AmazonS3SSL = model.NewPointer(false)

		// If desanitize is not running, the server tests with the literal
		// "********" string as the secret and Minio returns a 403 auth
		// error. A 200 here proves the placeholder was swapped for the
		// real running-config value before the connection test.
		resp, err := th.SystemAdminClient.TestS3Connection(context.Background(), &body)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	t.Run("unsupported driver", func(t *testing.T) {
		unsupported := model.FileSettings{}
		unsupported.SetDefaults(false)
		unsupported.DriverName = model.NewPointer("bogus")
		resp, err := th.SystemAdminClient.TestS3Connection(context.Background(), &model.Config{FileSettings: unsupported})
		require.Error(t, err)
		CheckErrorID(t, err, "api.file.test_connection_unsupported_driver.app_error")
		CheckBadRequestStatus(t, resp)
	})

	t.Run("empty driver name", func(t *testing.T) {
		empty := model.FileSettings{}
		empty.SetDefaults(false)
		empty.DriverName = model.NewPointer("")
		resp, err := th.SystemAdminClient.TestS3Connection(context.Background(), &model.Config{FileSettings: empty})
		require.Error(t, err)
		CheckErrorID(t, err, "api.file.test_connection_unsupported_driver.app_error")
		CheckBadRequestStatus(t, resp)
	})

	t.Run("azure missing mandatory fields", func(t *testing.T) {
		// CheckMandatoryAzureFields rejects requests that don't carry an
		// Azure storage account, container, and access key. Each missing
		// field path must produce the same 400 with the dedicated error
		// ID so admins get a clear signal in the System Console toast.
		base := model.FileSettings{}
		base.SetDefaults(false)
		base.DriverName = model.NewPointer(model.ImageDriverAzure)

		cases := []struct {
			name string
			mut  func(*model.FileSettings)
		}{
			{"missing storage account", func(fs *model.FileSettings) {
				fs.AzureContainer = model.NewPointer("mattermost")
				fs.AzureAccessKey = model.NewPointer("secret")
			}},
			{"missing container", func(fs *model.FileSettings) {
				fs.AzureStorageAccount = model.NewPointer("acmemattermost")
				fs.AzureAccessKey = model.NewPointer("secret")
			}},
			{"missing access key", func(fs *model.FileSettings) {
				fs.AzureStorageAccount = model.NewPointer("acmemattermost")
				fs.AzureContainer = model.NewPointer("mattermost")
			}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				fs := base
				tc.mut(&fs)
				resp, err := th.SystemAdminClient.TestS3Connection(context.Background(), &model.Config{FileSettings: fs})
				require.Error(t, err)
				CheckErrorID(t, err, "api.admin.test_azure.missing_azure_field")
				CheckBadRequestStatus(t, resp)
			})
		}
	})

	t.Run("with experimental admin setting", func(t *testing.T) {
		dir := t.TempDir()

		fs := model.FileSettings{}
		fs.SetDefaults(false)
		fs.DriverName = model.NewPointer(model.ImageDriverLocal)
		fs.Directory = model.NewPointer(dir)

		th.LoginSystemManager(t)

		// User with the file-connection role, separate from the built-in admin and manager users.
		holder := th.CreateUserWithClient(t, th.SystemAdminClient)
		require.NotNil(t, holder)
		roleName := "file_store_" + strings.ToLower(model.NewId())
		role, appErr := th.App.CreateRole(&model.Role{
			Name:        roleName,
			DisplayName: "file store",
			Permissions: []string{model.PermissionTestS3.Id},
		})
		require.Nil(t, appErr)
		t.Cleanup(func() {
			_, _ = th.App.DeleteRole(role.Id)
		})
		_, appErr = th.App.UpdateUserRoles(th.Context, holder.Id, model.SystemUserRoleId+" "+role.Name, false)
		require.Nil(t, appErr)
		holderClient := th.CreateClient()
		_, _, loginErr := holderClient.Login(context.Background(), holder.Email, holder.Password)
		require.NoError(t, loginErr)

		s3Settings := model.FileSettings{}
		s3Settings.SetDefaults(false)
		s3Settings.DriverName = model.NewPointer(model.ImageDriverS3)
		s3Settings.AmazonS3AccessKeyId = model.NewPointer(model.MinioAccessKey)
		s3Settings.AmazonS3SecretAccessKey = model.NewPointer(model.MinioSecretKey)
		s3Settings.AmazonS3Bucket = model.NewPointer(model.MinioBucket)
		s3Settings.AmazonS3Endpoint = model.NewPointer(s3Endpoint)
		s3Settings.AmazonS3Region = model.NewPointer("us-east-1")
		s3Settings.AmazonS3PathPrefix = model.NewPointer("")
		s3Settings.AmazonS3SSL = model.NewPointer(false)
		s3Body := &model.Config{FileSettings: s3Settings}

		emptyBody := ""
		nullFileSettings := `{"FileSettings":null}`
		emptyFileSettings := `{"FileSettings":{}}`

		originalRestrictSystemAdminVal := *th.App.Config().ExperimentalSettings.RestrictSystemAdmin
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ExperimentalSettings.RestrictSystemAdmin = originalRestrictSystemAdminVal
			})
		})

		cases := []struct {
			name     string
			restrict bool
			client   *model.Client4
			call     func(*model.Client4, context.Context, *model.Config) (*model.Response, error)
			body     *model.Config
			rawBody  *string
			rawRoute string
			wantOK   bool
		}{
			{
				name:     "as restricted system admin",
				restrict: true,
				client:   th.SystemAdminClient,
				call:     (*model.Client4).TestS3Connection,
				wantOK:   false,
			},
			{
				name:     "as restricted system admin with file store connection",
				restrict: true,
				client:   th.SystemAdminClient,
				call:     (*model.Client4).TestFileStoreConnection,
				wantOK:   false,
			},
			{
				name:     "as restricted system manager",
				restrict: true,
				client:   th.SystemManagerClient,
				call:     (*model.Client4).TestS3Connection,
				wantOK:   false,
			},
			{
				name:     "as restricted system manager with file store connection",
				restrict: true,
				client:   th.SystemManagerClient,
				call:     (*model.Client4).TestFileStoreConnection,
				wantOK:   false,
			},
			{
				name:     "as system manager",
				restrict: false,
				client:   th.SystemManagerClient,
				call:     (*model.Client4).TestS3Connection,
				wantOK:   true,
			},
			{
				name:     "as system manager with file store connection",
				restrict: false,
				client:   th.SystemManagerClient,
				call:     (*model.Client4).TestFileStoreConnection,
				wantOK:   true,
			},
			{
				name:     "as restricted file store user",
				restrict: true,
				client:   holderClient,
				call:     (*model.Client4).TestS3Connection,
				wantOK:   false,
			},
			{
				name:     "as restricted file store user with file store connection",
				restrict: true,
				client:   holderClient,
				call:     (*model.Client4).TestFileStoreConnection,
				wantOK:   false,
			},
			{
				name:     "as file store user",
				restrict: false,
				client:   holderClient,
				call:     (*model.Client4).TestS3Connection,
				wantOK:   true,
			},
			{
				name:     "as file store user with file store connection",
				restrict: false,
				client:   holderClient,
				call:     (*model.Client4).TestFileStoreConnection,
				wantOK:   true,
			},
			{
				name:     "as restricted system admin with amazons3 settings",
				restrict: true,
				client:   th.SystemAdminClient,
				call:     (*model.Client4).TestS3Connection,
				body:     s3Body,
				wantOK:   false,
			},
			{
				name:     "as restricted system admin with file store connection and amazons3 settings",
				restrict: true,
				client:   th.SystemAdminClient,
				call:     (*model.Client4).TestFileStoreConnection,
				body:     s3Body,
				wantOK:   false,
			},
			{
				name:     "as restricted system admin with empty body",
				restrict: true,
				client:   th.SystemAdminClient,
				rawBody:  &emptyBody,
				rawRoute: "/file/s3_test",
				wantOK:   false,
			},
			{
				name:     "as restricted system admin with file store connection and empty body",
				restrict: true,
				client:   th.SystemAdminClient,
				rawBody:  &emptyBody,
				rawRoute: "/file/test",
				wantOK:   false,
			},
			{
				name:     "as restricted system admin with null file settings",
				restrict: true,
				client:   th.SystemAdminClient,
				rawBody:  &nullFileSettings,
				rawRoute: "/file/s3_test",
				wantOK:   false,
			},
			{
				name:     "as restricted system admin with file store connection and null file settings",
				restrict: true,
				client:   th.SystemAdminClient,
				rawBody:  &nullFileSettings,
				rawRoute: "/file/test",
				wantOK:   false,
			},
			{
				name:     "as restricted system admin with empty file settings",
				restrict: true,
				client:   th.SystemAdminClient,
				rawBody:  &emptyFileSettings,
				rawRoute: "/file/s3_test",
				wantOK:   false,
			},
			{
				name:     "as restricted system admin with file store connection and empty file settings",
				restrict: true,
				client:   th.SystemAdminClient,
				rawBody:  &emptyFileSettings,
				rawRoute: "/file/test",
				wantOK:   false,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				th.App.UpdateConfig(func(cfg *model.Config) {
					*cfg.ExperimentalSettings.RestrictSystemAdmin = tc.restrict
				})

				var (
					resp      *model.Response
					err       error
					absentDir string
				)
				if tc.rawBody != nil {
					httpResp, postErr := tc.client.DoAPIPost(context.Background(), tc.rawRoute, *tc.rawBody)
					resp = model.BuildResponse(httpResp)
					err = postErr
					if httpResp != nil && httpResp.Body != nil {
						httpResp.Body.Close()
					}
				} else {
					body := tc.body
					if body == nil && !tc.wantOK {
						absentDir = filepath.Join(t.TempDir(), "submitted")
						settings := model.FileSettings{}
						settings.SetDefaults(false)
						settings.DriverName = model.NewPointer(model.ImageDriverLocal)
						settings.Directory = model.NewPointer(absentDir)
						body = &model.Config{FileSettings: settings}
					} else if body == nil {
						body = &model.Config{FileSettings: fs}
					}
					resp, err = tc.call(tc.client, context.Background(), body)
				}
				if tc.wantOK {
					require.NoError(t, err)
					CheckOKStatus(t, resp)
					return
				}

				// Status for a non-local session while the experimental admin setting is on.
				CheckForbiddenStatus(t, resp)
				require.Error(t, err)
				if absentDir != "" {
					// A local connection attempt creates the submitted directory.
					_, statErr := os.Stat(absentDir)
					require.ErrorIs(t, statErr, os.ErrNotExist)
				}
			})
		}

		localHandler := &web.Handler{
			Srv:         th.App.Srv(),
			HandleFunc:  testFileStore,
			HandlerName: "testFileStore",
			IsLocal:     true,
		}
		localCases := []struct {
			name string
			path string
		}{
			{name: "as local session", path: "/api/v4/file/s3_test"},
			{name: "as local session with file store connection", path: "/api/v4/file/test"},
		}
		for _, lc := range localCases {
			t.Run(lc.name, func(t *testing.T) {
				th.App.UpdateConfig(func(cfg *model.Config) {
					*cfg.ExperimentalSettings.RestrictSystemAdmin = true
				})

				payload, err := json.Marshal(&model.Config{FileSettings: fs})
				require.NoError(t, err)

				req := httptest.NewRequest(http.MethodPost, lc.path, bytes.NewReader(payload))
				req.Header.Set("Content-Type", "application/json")
				req.RemoteAddr = "@"
				rr := httptest.NewRecorder()
				localHandler.ServeHTTP(rr, req)

				// Status for a local session while the experimental admin setting is on.
				require.Equal(t, http.StatusOK, rr.Code)
			})
		}
	})
}

func TestSupportedTimezones(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	client := th.Client

	supportedTimezonesFromConfig := th.App.Timezones().GetSupported()
	supportedTimezones, _, err := client.GetSupportedTimezone(context.Background())

	require.NoError(t, err)
	assert.Equal(t, supportedTimezonesFromConfig, supportedTimezones)
}

func TestRedirectLocation(t *testing.T) {
	mainHelper.Parallel(t)
	expected := "https://mattermost.com/wp-content/themes/mattermostv2/img/logo-light.svg"

	testServer := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		res.Header().Set("Location", expected)
		res.WriteHeader(http.StatusFound)
		_, err := res.Write([]byte("body"))
		require.NoError(t, err)
	}))
	defer func() { testServer.Close() }()

	mockBitlyLink := testServer.URL

	th := Setup(t)
	client := th.Client
	enableLinkPreviews := *th.App.Config().ServiceSettings.EnableLinkPreviews
	defer func() {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableLinkPreviews = enableLinkPreviews })
	}()

	*th.App.Config().ServiceSettings.EnableLinkPreviews = true
	*th.App.Config().ServiceSettings.AllowedUntrustedInternalConnections = "127.0.0.1"

	_, _, err := th.SystemAdminClient.GetRedirectLocation(context.Background(), "https://mattermost.com/", "")
	require.NoError(t, err)

	_, resp, err := th.SystemAdminClient.GetRedirectLocation(context.Background(), "", "")
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)

	actual, _, err := th.SystemAdminClient.GetRedirectLocation(context.Background(), mockBitlyLink, "")
	require.NoError(t, err)
	assert.Equal(t, expected, actual)

	// Check cached value
	actual, _, err = th.SystemAdminClient.GetRedirectLocation(context.Background(), mockBitlyLink, "")
	require.NoError(t, err)
	assert.Equal(t, expected, actual)

	*th.App.Config().ServiceSettings.EnableLinkPreviews = false
	actual, _, err = th.SystemAdminClient.GetRedirectLocation(context.Background(), "https://mattermost.com/", "")
	require.NoError(t, err)
	assert.Equal(t, actual, "")

	actual, _, err = th.SystemAdminClient.GetRedirectLocation(context.Background(), "", "")
	require.NoError(t, err)
	assert.Equal(t, actual, "")

	actual, _, err = th.SystemAdminClient.GetRedirectLocation(context.Background(), mockBitlyLink, "")
	require.NoError(t, err)
	assert.Equal(t, actual, "")

	_, err = client.Logout(context.Background())
	require.NoError(t, err)

	_, resp, err = client.GetRedirectLocation(context.Background(), "", "")
	require.Error(t, err)
	CheckUnauthorizedStatus(t, resp)

	// Check that too-long redirect locations are ignored
	*th.App.Config().ServiceSettings.EnableLinkPreviews = true
	urlPrefix := "https://example.co"
	almostTooLongUrl := urlPrefix + strings.Repeat("a", 2100-len(urlPrefix))
	testServer2 := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		res.Header().Set("Location", almostTooLongUrl)
		res.WriteHeader(http.StatusFound)
		_, err = res.Write([]byte("body"))
		require.NoError(t, err)
	}))
	defer func() { testServer2.Close() }()

	actual, _, err = th.SystemAdminClient.GetRedirectLocation(context.Background(), testServer2.URL, "")
	require.NoError(t, err)
	assert.Equal(t, almostTooLongUrl, actual)

	tooLongUrl := urlPrefix + strings.Repeat("a", 2101-len(urlPrefix))
	testServer3 := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		res.Header().Set("Location", tooLongUrl)
		res.WriteHeader(http.StatusFound)
		_, err = res.Write([]byte("body"))
		require.NoError(t, err)
	}))
	defer func() { testServer3.Close() }()

	actual, _, err = th.SystemAdminClient.GetRedirectLocation(context.Background(), testServer3.URL, "")
	require.NoError(t, err)
	assert.Equal(t, "", actual)
}

func TestSetServerBusy(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	const secs = 30

	t.Run("as system user", func(t *testing.T) {
		resp, err := th.Client.SetServerBusy(context.Background(), secs)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		require.False(t, th.App.Srv().Platform().Busy.IsBusy(), "server should not be marked busy")
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, c *model.Client4) {
		_, err := c.SetServerBusy(context.Background(), secs)
		require.NoError(t, err)
		require.True(t, th.App.Srv().Platform().Busy.IsBusy(), "server should be marked busy")
	}, "as system admin")
}

func TestSetServerBusyInvalidParam(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, c *model.Client4) {
		params := []int{-1, 0, MaxServerBusySeconds + 1}
		for _, p := range params {
			resp, err := c.SetServerBusy(context.Background(), p)
			require.Error(t, err)
			CheckBadRequestStatus(t, resp)
			require.False(t, th.App.Srv().Platform().Busy.IsBusy(), "server should not be marked busy due to invalid param ", p)
		}
	}, "as system admin, invalid param")
}

func TestClearServerBusy(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.Srv().Platform().Busy.Set(time.Second * 30)
	t.Run("as system user", func(t *testing.T) {
		resp, err := th.Client.ClearServerBusy(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		require.True(t, th.App.Srv().Platform().Busy.IsBusy(), "server should be marked busy")
	})

	th.App.Srv().Platform().Busy.Set(time.Second * 30)
	th.TestForSystemAdminAndLocal(t, func(t *testing.T, c *model.Client4) {
		_, err := c.ClearServerBusy(context.Background())
		require.NoError(t, err)
		require.False(t, th.App.Srv().Platform().Busy.IsBusy(), "server should not be marked busy")
	}, "as system admin")
}

func TestGetServerBusy(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.Srv().Platform().Busy.Set(time.Second * 30)

	t.Run("as system user", func(t *testing.T) {
		_, resp, err := th.Client.GetServerBusy(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, c *model.Client4) {
		sbs, _, err := c.GetServerBusy(context.Background())
		expires := time.Unix(sbs.Expires, 0)
		require.NoError(t, err)
		require.Greater(t, expires.Unix(), time.Now().Unix())
	}, "as system admin")
}

func TestServerBusy503(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.Srv().Platform().Busy.Set(time.Second * 30)

	t.Run("search users while busy", func(t *testing.T) {
		us := &model.UserSearch{Term: "test"}
		_, resp, err := th.SystemAdminClient.SearchUsers(context.Background(), us)
		require.Error(t, err)
		CheckServiceUnavailableStatus(t, resp)
	})

	t.Run("search teams while busy", func(t *testing.T) {
		ts := &model.TeamSearch{}
		_, resp, err := th.SystemAdminClient.SearchTeams(context.Background(), ts)
		require.Error(t, err)
		CheckServiceUnavailableStatus(t, resp)
	})

	t.Run("search channels while busy", func(t *testing.T) {
		cs := &model.ChannelSearch{}
		_, resp, err := th.SystemAdminClient.SearchChannels(context.Background(), "foo", cs)
		require.Error(t, err)
		CheckServiceUnavailableStatus(t, resp)
	})

	th.App.Srv().Platform().Busy.Clear()

	t.Run("search users while not busy", func(t *testing.T) {
		us := &model.UserSearch{Term: "test"}
		_, _, err := th.SystemAdminClient.SearchUsers(context.Background(), us)
		require.NoError(t, err)
	})
}

func TestPushNotificationAck(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api, err := Init(th.Server)
	require.NoError(t, err)
	session, appErr := th.App.GetSession(th.Client.AuthToken)
	require.Nil(t, appErr)

	t.Run("should return error when the ack body is not passed", func(t *testing.T) {
		handler := api.APIHandler(pushNotificationAck)
		resp := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v4/notifications/ack", nil)
		req.Header.Set(model.HeaderAuth, "Bearer "+session.Token)

		handler.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusBadRequest, resp.Code)
		assert.NotNil(t, resp.Body)
	})

	t.Run("should return error when the ack post is not authorized for the user", func(t *testing.T) {
		privateChannel := th.CreateChannelWithClient(t, th.SystemAdminClient, model.ChannelTypePrivate)
		privatePost := th.CreatePostWithClient(t, th.SystemAdminClient, privateChannel)

		handler := api.APIHandler(pushNotificationAck)
		resp := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v4/notifications/ack", nil)
		req.Header.Set(model.HeaderAuth, "Bearer "+session.Token)
		req.Body = io.NopCloser(bytes.NewBufferString(fmt.Sprintf(`{"id":"123", "is_id_loaded":true, "post_id":"%s", "type": "%s"}`, privatePost.Id, model.PushTypeMessage)))

		handler.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusForbidden, resp.Code)
		assert.NotNil(t, resp.Body)
	})

	ttcc := []struct {
		name          string
		propValue     string
		platform      string
		expectedValue string
	}{
		{
			name:          "should set session prop device notification disabled to false if an ack is sent from iOS",
			propValue:     "true",
			platform:      "ios",
			expectedValue: "false",
		},
		{
			name:          "no change if empty",
			propValue:     "",
			platform:      "ios",
			expectedValue: "",
		},
		{
			name:          "no change if false",
			propValue:     "false",
			platform:      "ios",
			expectedValue: "false",
		},
		{
			name:          "no change on Android",
			propValue:     "true",
			platform:      "android",
			expectedValue: "true",
		},
	}
	for _, tc := range ttcc {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				session.AddProp(model.SessionPropDeviceNotificationDisabled, "")
				err = th.Server.Store().Session().UpdateProps(session)
				require.NoError(t, err)
				th.App.ClearSessionCacheForUser(session.UserId)
			}()

			session.AddProp(model.SessionPropDeviceNotificationDisabled, tc.propValue)
			err := th.Server.Store().Session().UpdateProps(session)
			th.App.ClearSessionCacheForUser(session.UserId)
			assert.NoError(t, err)

			handler := api.APIHandler(pushNotificationAck)
			resp := httptest.NewRecorder()
			req := httptest.NewRequest("POST", "/api/v4/notifications/ack", nil)
			req.Header.Set(model.HeaderAuth, "Bearer "+session.Token)
			req.Body = io.NopCloser(bytes.NewBufferString(fmt.Sprintf(`{"id":"123", "is_id_loaded":true, "platform": "%s", "post_id":"%s", "type": "%s"}`, tc.platform, th.BasicPost.Id, model.PushTypeMessage)))

			handler.ServeHTTP(resp, req)
			updatedSession, _ := th.App.GetSession(th.Client.AuthToken)
			assert.Equal(t, tc.expectedValue, updatedSession.Props[model.SessionPropDeviceNotificationDisabled])
			storeSession, _ := th.Server.Store().Session().Get(th.Context, session.Id)
			assert.Equal(t, tc.expectedValue, storeSession.Props[model.SessionPropDeviceNotificationDisabled])
		})
	}
}

func TestCompleteOnboarding(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	path, _ := fileutils.FindDir("tests")
	signatureFilename := "testplugin2.tar.gz.sig"
	signatureFileReader, err := os.Open(filepath.Join(path, signatureFilename))
	require.NoError(t, err)
	sigFile, err := io.ReadAll(signatureFileReader)
	require.NoError(t, err)
	pluginSignature := base64.StdEncoding.EncodeToString(sigFile)

	tarData, err := os.ReadFile(filepath.Join(path, "testplugin2.tar.gz"))
	require.NoError(t, err)
	pluginServer := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		res.WriteHeader(http.StatusOK)
		_, err = res.Write(tarData)
		require.NoError(t, err)
	}))
	defer pluginServer.Close()

	samplePlugins := []*model.MarketplacePlugin{{
		BaseMarketplacePlugin: &model.BaseMarketplacePlugin{
			HomepageURL: "https://example.com/mattermost/mattermost-plugin-nps",
			IconData:    "https://example.com/icon.svg",
			DownloadURL: pluginServer.URL,
			Manifest: &model.Manifest{
				Id:               "testplugin2",
				Name:             "testplugin2",
				Description:      "a second plugin",
				Version:          "1.2.3",
				MinServerVersion: "",
			},
			Signature: pluginSignature,
		},
		InstalledVersion: "",
	}}

	marketplaceServer := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		res.WriteHeader(http.StatusOK)
		var data []byte
		data, err = json.Marshal(samplePlugins)
		require.NoError(t, err)
		_, err = res.Write(data)
		require.NoError(t, err)
	}))
	defer marketplaceServer.Close()

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.PluginSettings.Enable = true
		*cfg.PluginSettings.EnableMarketplace = false
		*cfg.PluginSettings.EnableRemoteMarketplace = true
		*cfg.PluginSettings.MarketplaceURL = marketplaceServer.URL
		*cfg.PluginSettings.AllowInsecureDownloadURL = true
	})

	key, err := os.Open(filepath.Join(path, "development-public-key.asc"))
	require.NoError(t, err)
	err = th.App.AddPublicKey("pub_key", key)
	require.NoError(t, err)

	t.Cleanup(func() {
		err := th.App.DeletePublicKey("pub_key")
		require.NoError(t, err)
	})

	req := &model.CompleteOnboardingRequest{
		InstallPlugins: []string{"testplugin2"},
		Organization:   "my-org",
	}

	t.Run("as a regular user", func(t *testing.T) {
		resp, err := th.Client.CompleteOnboarding(context.Background(), req)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("as a system admin", func(t *testing.T) {
		resp, err := th.SystemAdminClient.CompleteOnboarding(context.Background(), req)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		t.Cleanup(func() {
			resp, err = th.SystemAdminClient.RemovePlugin(context.Background(), "testplugin2")
			require.NoError(t, err)
			CheckOKStatus(t, resp)
		})

		received := make(chan struct{})

		go func() {
			for {
				installedPlugins, resp, err := th.SystemAdminClient.GetPlugins(context.Background())
				if err != nil || resp.StatusCode != http.StatusOK {
					time.Sleep(500 * time.Millisecond)
					continue
				}

				for _, p := range installedPlugins.Active {
					if p.Id == "testplugin2" {
						received <- struct{}{}
						return
					}
				}
				time.Sleep(500 * time.Millisecond)
			}
		}()

		select {
		case <-received:
			break
		case <-time.After(15 * time.Second):
			require.Fail(t, "timed out waiting testplugin2 to be installed and enabled ")
		}
	})

	t.Run("as a system admin with an invalid site URL", func(t *testing.T) {
		resp, err := th.SystemAdminClient.CompleteOnboarding(context.Background(), &model.CompleteOnboardingRequest{
			Organization: "my-org",
			SiteURL:      "ftp://mattermost.example.com",
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "api.error_invalid_site_url_provided_for_onboarding")
	})

	t.Run("as a system admin when plugins are disabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.Enable = false
		})

		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.PluginSettings.Enable = true
			})
		})

		resp, err := th.SystemAdminClient.CompleteOnboarding(context.Background(), req)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})
}

func TestGetAppliedSchemaMigrations(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	t.Run("as a regular user", func(t *testing.T) {
		_, resp, err := th.Client.GetAppliedSchemaMigrations(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("as a system manager role", func(t *testing.T) {
		_, appErr := th.App.UpdateUserRoles(th.Context, th.BasicUser2.Id, model.SystemManagerRoleId, false)
		require.Nil(t, appErr)
		th.LoginBasic2(t)

		_, resp, err := th.Client.GetAppliedSchemaMigrations(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, c *model.Client4) {
		_, resp, err := c.GetAppliedSchemaMigrations(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})
}

func TestCheckHasNilFields(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("check if the empty struct has nil fields", func(t *testing.T) {
		var s model.FileSettings
		res := checkHasNilFields(&s)
		require.True(t, res)
	})

	t.Run("check if the struct has any nil fields", func(t *testing.T) {
		s := model.FileSettings{
			DriverName: model.NewPointer(model.ImageDriverLocal),
		}
		res := checkHasNilFields(&s)
		require.True(t, res)
	})

	t.Run("struct has all fields set", func(t *testing.T) {
		var s model.FileSettings
		s.SetDefaults(false)
		res := checkHasNilFields(&s)
		require.False(t, res)
	})

	t.Run("embedded struct, with nil fields", func(t *testing.T) {
		type myStr struct {
			Name    string
			Surname *string
		}
		s := myStr{}
		res := checkHasNilFields(&s)
		require.True(t, res)
	})
}

// requireLogEntry returns the first JSON entry in th.LogBuffer with the given message, parsed and raw.
func requireLogEntry(t *testing.T, th *TestHelper, msg string) (map[string]any, string) {
	t.Helper()
	require.NoError(t, th.TestLogger.Flush())
	for line := range strings.SplitSeq(th.LogBuffer.String(), "\n") {
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) == nil && entry["msg"] == msg {
			return entry, line
		}
	}
	require.FailNowf(t, "log entry not found", "msg: %q", msg)
	return nil, ""
}

func assertRequestContext(t *testing.T, entry map[string]any, method, path, userID string) {
	t.Helper()
	assert.NotEmpty(t, entry["request_id"])
	assert.NotEmpty(t, entry["ip_addr"])
	assert.Equal(t, method, entry["method"])
	assert.Equal(t, path, entry["path"])
	assert.Equal(t, userID, entry["user_id"])
}
