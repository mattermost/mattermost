// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package mail

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const embeddedFileMinSize = 1500

func getConfig() *SMTPConfig {
	server := cmp.Or(os.Getenv("MM_EMAILSETTINGS_SMTPSERVER"), "localhost")
	port := cmp.Or(os.Getenv("MM_EMAILSETTINGS_SMTPPORT"), "10025")

	return &SMTPConfig{
		ConnectionSecurity:                "",
		SkipServerCertificateVerification: false,
		Hostname:                          "localhost",
		ServerName:                        server,
		Server:                            server,
		Port:                              port,
		ServerTimeout:                     10,
		Username:                          "",
		Password:                          "",
		EnableSMTPAuth:                    false,
		SendEmailNotifications:            true,
		FeedbackName:                      "",
		FeedbackEmail:                     "test@example.com",
		ReplyToAddress:                    "test@example.com",
	}
}

func TestMailConnectionFromConfig(t *testing.T) {
	cfg := getConfig()

	conn, err := ConnectToSMTPServer(cfg)
	require.NoError(t, err, "Should connect to the SMTP Server %v", err)

	_, err = NewSMTPClient(context.Background(), conn, cfg)

	require.NoError(t, err, "Should get new SMTP client")

	cfg.Server = "wrongServer"
	cfg.Port = "553"

	_, err = ConnectToSMTPServer(cfg)

	require.Error(t, err, "Should not connect to the SMTP Server")
}

func TestMailConnectionAdvanced(t *testing.T) {
	cfg := getConfig()

	conn, err := ConnectToSMTPServerAdvanced(cfg)
	require.NoError(t, err, "Should connect to the SMTP Server")
	defer conn.Close()

	_, err2 := NewSMTPClientAdvanced(context.Background(), conn, cfg)
	require.NoError(t, err2, "Should get new SMTP client")

	l, err3 := net.Listen("tcp", "localhost:") // emulate nc -l <random-port>
	require.NoError(t, err3, "Should've open a network socket and listen")
	defer l.Close()

	cfg = getConfig()
	cfg.Server = strings.Split(l.Addr().String(), ":")[0]
	cfg.Port = strings.Split(l.Addr().String(), ":")[1]
	cfg.ServerTimeout = 1

	conn2, err := ConnectToSMTPServerAdvanced(cfg)
	require.NoError(t, err, "Should connect to the SMTP Server")
	defer conn2.Close()

	ctx := context.Background()
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	cfg = getConfig()
	cfg.Server = strings.Split(l.Addr().String(), ":")[0]
	cfg.Port = strings.Split(l.Addr().String(), ":")[1]
	cfg.ServerTimeout = 1
	_, err4 := NewSMTPClientAdvanced(
		ctx,
		conn2,
		cfg,
	)
	require.Error(t, err4, "Should get a timeout get while creating a new SMTP client")
	assert.Contains(t, err4.Error(), "unable to connect to the SMTP server")

	cfg = getConfig()
	cfg.Server = "wrongServer"
	cfg.Port = "553"
	cfg.ServerTimeout = 1

	_, err5 := ConnectToSMTPServerAdvanced(cfg)
	require.Error(t, err5, "Should not connect to the SMTP Server")
}

func TestSendMailUsingConfig(t *testing.T) {
	cfg := getConfig()

	emailTo := model.NewTestEmail()
	emailSubject := "Testing this email"
	emailBody := "This is a test from autobot"
	emailCC := emailTo

	err2 := SendMailUsingConfig(emailTo, emailSubject, emailBody, cfg, true, "", "", "", emailCC, "")
	require.NoError(t, err2, "Should connect to the SMTP Server")

	resultsMailbox, err := WaitForMailbox(emailTo, 20*time.Second)
	require.NoError(t, err)

	assert.Contains(t, resultsMailbox[0].To[0], emailTo, "Wrong To: recipient")
	resultsEmail, err := GetMessageFromMailbox(emailTo, resultsMailbox[0].ID)
	require.NoError(t, err, "Could not get message from mailbox")
	assert.Equal(t, emailSubject, resultsEmail.Subject)
	assert.Contains(t, resultsEmail.Body.Text, emailBody, "Wrong received message %s", resultsEmail.Body.Text)
}

func TestSendMailPlainText(t *testing.T) {
	cfg := getConfig()
	emailSubject := "Testing this email"

	tests := []struct {
		name             string
		emailBodyHTML    string
		expectedBodyText string
	}{
		{
			name:             "Heading",
			emailBodyHTML:    "<h1>This is a test from autobot</h1><h2>This is a subheading</h2>",
			expectedBodyText: "***************************\nThis is a test from autobot\n***************************\n\n--------------------\nThis is a subheading\n--------------------",
		},
		{
			name:             "List",
			emailBodyHTML:    "<ul><li>Item 1</li><li>Item 2</li></ul>",
			expectedBodyText: "* Item 1\n* Item 2",
		},
		{
			name:             "Inline formatting",
			emailBodyHTML:    "<p><strong>Strong</strong> and <a href='https://example.com'>link</a>",
			expectedBodyText: "*Strong* and link ( https://example.com )",
		},
		{
			// Regression for MM-69721: a link-only body previously yielded an
			// empty text/plain part (docconv readability returned "MAIN: P is nil").
			name:             "Link-only body",
			emailBodyHTML:    "<a href='https://example.com/reset'>Reset your password</a>",
			expectedBodyText: "Reset your password ( https://example.com/reset )",
		},
		{
			// Regression for MM-69721: templated transactional emails previously
			// yielded an empty text/plain part (docconv readability extracted no paragraphs).
			name:             "Templated email",
			emailBodyHTML:    "<h1>Reset Your Password</h1><p>Click the link below to reset your password.</p><p><a href='https://example.com/reset?token=abc'>Reset Password</a></p>",
			expectedBodyText: "Reset Password ( https://example.com/reset?token=abc )",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			emailTo := model.NewTestEmail()
			emailCC := emailTo

			err := SendMailUsingConfig(emailTo, emailSubject, test.emailBodyHTML, cfg, true, "", "", "", emailCC, "")
			require.NoError(t, err, "Should connect to the SMTP Server")

			resultsMailbox, err := WaitForMailbox(emailTo, 20*time.Second)
			require.NoError(t, err)

			assert.Contains(t, resultsMailbox[0].To[0], emailTo, "Wrong To: recipient")
			resultsEmail, err := GetMessageFromMailbox(emailTo, resultsMailbox[0].ID)
			require.NoError(t, err, "Could not get message from mailbox")
			assert.Contains(t, test.emailBodyHTML, resultsEmail.Body.HTML, "Wrong received message %s", resultsEmail.Body.Text)
			assert.NotEmpty(t, resultsEmail.Body.Text, "text/plain part should not be empty (MM-69721)")
			assert.Contains(t, resultsEmail.Body.Text, test.expectedBodyText, "Wrong message plain text conversion %s", resultsEmail.Body.Text)
		})
	}
}

func TestSendMailWithEmbeddedFilesUsingConfig(t *testing.T) {
	cfg := getConfig()

	emailTo := model.NewTestEmail()
	emailSubject := "Testing this email"
	emailBody := "This is a test from autobot"
	emailCC := emailTo

	embeddedFiles := map[string]io.Reader{
		"test1.png": bytes.NewReader([]byte("xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx")),
		"test2.png": bytes.NewReader([]byte("xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx")),
	}
	err2 := SendMailWithEmbeddedFilesUsingConfig(emailTo, emailSubject, emailBody, embeddedFiles, cfg, true, "", "", "", emailCC, "")
	require.NoError(t, err2, "Should connect to the SMTP Server")

	var resultsMailbox JSONMessageHeaderInbucket
	require.Eventually(t, func() bool {
		var err error
		resultsMailbox, err = GetMailBox(emailTo)
		// The message size only reflects the embedded attachments once Inbucket has stored all of it.
		return err == nil && resultsMailbox[0].Size > embeddedFileMinSize
	}, 45*time.Second, 200*time.Millisecond, "No email with embedded files was received for %s", emailTo)

	assert.Contains(t, resultsMailbox[0].To[0], emailTo, "Wrong To: recipient")
	resultsEmail, err := GetMessageFromMailbox(emailTo, resultsMailbox[0].ID)
	require.NoError(t, err, "Could not get message from mailbox")
	assert.Equal(t, emailSubject, resultsEmail.Subject)
	assert.Contains(t, resultsEmail.Body.Text, emailBody, "Wrong received message %s", resultsEmail.Body.Text)
}

func TestSendMailUsingConfigAdvanced(t *testing.T) {
	cfg := getConfig()

	// Delete all the messages before check the sample email
	DeleteMailBox("test2@example.com")

	// create two files with the same name that will both be attached to the email
	file1, err := os.CreateTemp("", "*")
	require.NoError(t, err)
	defer os.Remove(file1.Name())
	file1.WriteString("hello world")
	file1.Close()
	file2, err := os.CreateTemp("", "*")

	require.NoError(t, err)
	defer os.Remove(file2.Name())
	file2.WriteString("foo bar")
	file2.Close()

	embeddedFiles := map[string]io.Reader{
		"test": bytes.NewReader([]byte("test data")),
	}

	headers := make(map[string]string)
	headers["TestHeader"] = "TestValue"

	md := mailData{
		mimeTo:        "test@example.com",
		smtpTo:        "test2@example.com",
		from:          mail.Address{Name: "Nobody", Address: "nobody@mattermost.com"},
		replyTo:       mail.Address{Name: "ReplyTo", Address: "reply_to@mattermost.com"},
		subject:       "Testing this email",
		htmlBody:      "This is a test from autobot",
		embeddedFiles: embeddedFiles,
		mimeHeaders:   headers,
	}

	err = sendMailUsingConfigAdvanced(md, cfg)
	require.NoError(t, err, "Should connect to the SMTP Server: %v", err)

	// Check if the email was send to the right email address
	resultsMailbox, err := WaitForMailbox(md.smtpTo, 20*time.Second)
	require.NoError(t, err)

	require.Contains(t, resultsMailbox[0].To[0], md.mimeTo, "Wrong To recipient")

	resultsEmail, err := GetMessageFromMailbox(md.smtpTo, resultsMailbox[0].ID)
	require.NoError(t, err)

	require.Contains(t, md.htmlBody, resultsEmail.Body.Text, "Wrong received message")

	// verify that the To header of the email message is set to the MIME recipient, even though we got it out of the SMTP recipient's email inbox
	require.NotEmpty(t, resultsEmail.Header["To"], "missing To header")
	resultEmail, err := mail.ParseAddress(resultsEmail.Header["To"][0])
	require.NoError(t, err, "failed to parse To header")
	assert.Equal(t, md.mimeTo, resultEmail.Address)

	// verify that the MIME from address is correct - unfortunately, we can't verify the SMTP from address
	assert.Equal(t, md.from.String(), resultsEmail.Header["From"][0])

	// check that the custom mime headers came through - header case seems to get mutated
	assert.Equal(t, "TestValue", resultsEmail.Header["Testheader"][0])
}

func TestAuthMethods(t *testing.T) {
	auth := &authChooser{
		config: &SMTPConfig{
			Username:   "test",
			Password:   "fakepass",
			ServerName: "fakeserver",
			Server:     "fakeserver",
			Port:       "25",
		},
	}
	tests := []struct {
		desc   string
		server *smtp.ServerInfo
		err    string
	}{
		{
			desc:   "auth PLAIN success",
			server: &smtp.ServerInfo{Name: "fakeserver:25", Auth: []string{"PLAIN"}, TLS: true},
		},
		{
			desc:   "auth PLAIN unencrypted connection fail",
			server: &smtp.ServerInfo{Name: "fakeserver:25", Auth: []string{"PLAIN"}, TLS: false},
			err:    "unencrypted connection",
		},
		{
			desc:   "auth PLAIN wrong host name",
			server: &smtp.ServerInfo{Name: "wrongServer:999", Auth: []string{"PLAIN"}, TLS: true},
			err:    "wrong host name",
		},
		{
			desc:   "auth LOGIN success",
			server: &smtp.ServerInfo{Name: "fakeserver:25", Auth: []string{"LOGIN"}, TLS: true},
		},
		{
			desc:   "auth LOGIN unencrypted connection fail",
			server: &smtp.ServerInfo{Name: "wrongServer:999", Auth: []string{"LOGIN"}, TLS: true},
			err:    "wrong host name",
		},
		{
			desc:   "auth LOGIN wrong host name",
			server: &smtp.ServerInfo{Name: "fakeserver:25", Auth: []string{"LOGIN"}, TLS: false},
			err:    "unencrypted connection",
		},
	}

	for i, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			_, _, err := auth.Start(test.server)
			got := ""
			if err != nil {
				got = err.Error()
			}
			assert.True(t, got == test.err, "%d. got error = %q; want %q", i, got, test.err)
		})
	}
}

func TestLoginAuthNext(t *testing.T) {
	auth := &loginAuth{username: "user", password: "pass", host: "host:25"}

	resp, err := auth.Next([]byte("Username:"), true)
	require.NoError(t, err)
	assert.Equal(t, []byte("user"), resp)

	resp, err = auth.Next([]byte("Password:"), true)
	require.NoError(t, err)
	assert.Equal(t, []byte("pass"), resp)

	_, err = auth.Next([]byte("Unknown:"), true)
	require.Error(t, err)

	resp, err = auth.Next(nil, false)
	require.NoError(t, err)
	assert.Nil(t, resp)
}

type errReader struct {
	err     error
	payload []byte
}

func (r *errReader) Read(p []byte) (int, error) {
	if len(r.payload) > 0 {
		n := copy(p, r.payload)
		r.payload = r.payload[n:]
		return n, nil
	}
	return 0, r.err
}

func TestSendMailEmbedReaderError(t *testing.T) {
	mocm := &mockMailer{}
	m := mailData{
		mimeTo: "test@example.com",
		smtpTo: "test@example.com",
		from:   mail.Address{Address: "from@example.com"},
		embeddedFiles: map[string]io.Reader{
			"attachment.txt": &errReader{payload: []byte("partial data"), err: errors.New("read failure")},
		},
	}
	err := sendMail(mocm, m, time.Now(), getConfig())
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to embed file")
}

func TestSendMailRejectsMultipleAddresses(t *testing.T) {
	multiAddress := []string{
		"a@example.com, b@example.com",
		"a@example.com,b@example.com",
		`"A" <a@example.com>, "B" <b@example.com>`,
	}

	t.Run("rejects multiple To addresses", func(t *testing.T) {
		for _, to := range multiAddress {
			mocm := &mockMailer{}
			m := mailData{
				mimeTo: to,
				smtpTo: to,
				from:   mail.Address{Address: "from@example.com"},
			}
			err := sendMail(mocm, m, time.Now(), getConfig())
			require.Error(t, err, "expected %q to be rejected", to)
			assert.Contains(t, err.Error(), "invalid To header: must contain exactly one address")
			assert.Empty(t, mocm.data, "no message should be written when the To address is rejected")
		}
	})

	t.Run("rejects multiple Cc addresses", func(t *testing.T) {
		for _, cc := range multiAddress {
			mocm := &mockMailer{}
			m := mailData{
				mimeTo: "test@example.com",
				smtpTo: "test@example.com",
				from:   mail.Address{Address: "from@example.com"},
				cc:     cc,
			}
			err := sendMail(mocm, m, time.Now(), getConfig())
			require.Error(t, err, "expected %q to be rejected", cc)
			assert.Contains(t, err.Error(), "invalid Cc header: must contain exactly one address")
			assert.Empty(t, mocm.data, "no message should be written when the Cc address is rejected")
		}
	})

	t.Run("accepts a single To and Cc address", func(t *testing.T) {
		mocm := &mockMailer{}
		m := mailData{
			mimeTo:   "test@example.com",
			smtpTo:   "test@example.com",
			from:     mail.Address{Address: "from@example.com"},
			cc:       "cc@example.com",
			htmlBody: "<p>hello</p>",
		}
		err := sendMail(mocm, m, time.Now(), getConfig())
		require.NoError(t, err)
		assert.NotEmpty(t, mocm.data)
	})
}

type mockMailer struct {
	data []byte
}

func (m *mockMailer) Mail(string) error             { return nil }
func (m *mockMailer) Rcpt(string) error             { return nil }
func (m *mockMailer) Data() (io.WriteCloser, error) { return m, nil }
func (m *mockMailer) Write(p []byte) (int, error) {
	m.data = append(m.data, p...)
	return len(p), nil
}
func (m *mockMailer) Close() error { return nil }

func TestSendMail(t *testing.T) {
	dir, err := os.MkdirTemp(".", "mail-test-")
	require.NoError(t, err)
	defer os.RemoveAll(dir)
	mocm := &mockMailer{}

	testCases := map[string]struct {
		replyTo     mail.Address
		messageID   string
		inReplyTo   string
		references  string
		contains    string
		notContains string
	}{
		"adds reply-to header": {
			mail.Address{Address: "foo@test.com"},
			"",
			"",
			"",
			"\r\nReply-To: <foo@test.com>\r\n",
			"",
		},
		"doesn't add reply-to header": {
			mail.Address{},
			"",
			"",
			"",
			"",
			"\r\nReply-To:",
		},

		"adds message-id header": {
			mail.Address{},
			"<abc123@mattermost.com>",
			"",
			"",
			"\r\nMessage-ID: <abc123@mattermost.com>\r\n",
			"",
		},
		"always adds message-id header": {
			mail.Address{},
			"",
			"",
			"",
			"\r\nMessage-ID: <",
			"",
		},
		"adds in-reply-to header": {
			mail.Address{},
			"",
			"<defg456@mattermost.com>",
			"",
			"\r\nIn-Reply-To: <defg456@mattermost.com>\r\n",
			"",
		},
		"doesn't add in-reply-to header": {
			mail.Address{},
			"",
			"",
			"",
			"",
			"\r\nIn-Reply-To:",
		},
		"adds references header": {
			mail.Address{},
			"",
			"",
			"<ghi789@mattermost.com>",
			"\r\nReferences: <ghi789@mattermost.com>\r\n",
			"",
		},
		"doesn't add references header": {
			mail.Address{},
			"",
			"",
			"",
			"",
			"\r\nReferences:",
		},
	}

	t.Run("sets exactly one message-id header when provided", func(t *testing.T) {
		m := mailData{
			mimeTo:    "test@example.com",
			smtpTo:    "test@example.com",
			from:      mail.Address{Address: "from@example.com"},
			messageID: "<abc123@mattermost.com>",
		}
		err = sendMail(mocm, m, time.Now(), getConfig())
		require.NoError(t, err)
		assert.Equal(t, 1, strings.Count(string(mocm.data), "Message-ID:"), "expected exactly one Message-ID header, got:\n%s", string(mocm.data))
		assert.Contains(t, string(mocm.data), "\r\nMessage-ID: <abc123@mattermost.com>\r\n")
		mocm.data = []byte{}
	})

	t.Run("sets exactly one message-id header when generated", func(t *testing.T) {
		m := mailData{
			mimeTo: "test@example.com",
			smtpTo: "test@example.com",
			from:   mail.Address{Address: "from@example.com"},
		}
		err = sendMail(mocm, m, time.Now(), getConfig())
		require.NoError(t, err)
		assert.Equal(t, 1, strings.Count(string(mocm.data), "Message-ID:"), "expected exactly one Message-ID header, got:\n%s", string(mocm.data))
		mocm.data = []byte{}
	})

	t.Run("adds cc header", func(t *testing.T) {
		m := mailData{
			mimeTo: "test@example.com",
			smtpTo: "test@example.com",
			from:   mail.Address{Address: "from@example.com"},
			cc:     "cc@example.com",
		}
		err = sendMail(mocm, m, time.Now(), getConfig())
		require.NoError(t, err)
		require.Contains(t, string(mocm.data), "\r\nCc: <cc@example.com>\r\n")
		mocm.data = []byte{}
	})

	t.Run("adds sendgrid category header", func(t *testing.T) {
		m := mailData{
			mimeTo:   "test@example.com",
			smtpTo:   "test@example.com",
			from:     mail.Address{Address: "from@example.com"},
			category: "transactional",
		}
		err = sendMail(mocm, m, time.Now(), getConfig())
		require.NoError(t, err)
		require.Contains(t, string(mocm.data), SendGridXSMTPAPIHeader)
		require.Contains(t, string(mocm.data), `"transactional"`)
		mocm.data = []byte{}
	})

	for testName, tc := range testCases {
		t.Run(testName, func(t *testing.T) {
			md := mailData{"test@example.com", "test@example.com", mail.Address{Address: "from@example.com"}, "", tc.replyTo, "", "", nil, nil, tc.messageID, tc.inReplyTo, tc.references, ""}
			cfg := getConfig()
			err = sendMail(mocm, md, time.Now(), cfg)
			require.NoError(t, err)
			if tc.contains != "" {
				require.Contains(t, string(mocm.data), tc.contains)
			}
			if tc.notContains != "" {
				require.NotContains(t, string(mocm.data), tc.notContains)
			}
			mocm.data = []byte{}
		})
	}
}

// mailHeaderValue returns the value of the named header (case-insensitive) from
// the raw RFC 5322 message, unfolding any continuation lines. It fails the test
// if the message is not parseable, and returns "" and false if the header is
// absent.
func mailHeaderValue(t *testing.T, raw, name string) (string, bool) {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	require.NoError(t, err, "message must be RFC 5322 parseable")
	if _, ok := msg.Header[textproto.CanonicalMIMEHeaderKey(name)]; !ok {
		return "", false
	}
	return msg.Header.Get(name), true
}

// TestSendMailSubjectEncoding verifies that a non-ASCII subject is emitted as
// an RFC 2047 encoded-word, never as raw UTF-8 bytes in the header. A library
// swap that stopped encoding the subject would corrupt it on the wire.
func TestSendMailSubjectEncoding(t *testing.T) {
	mocm := &mockMailer{}
	m := mailData{
		mimeTo:   "test@example.com",
		smtpTo:   "test@example.com",
		from:     mail.Address{Address: "from@example.com"},
		subject:  "Café ☕ 你好",
		htmlBody: "hi",
	}
	err := sendMail(mocm, m, time.Now(), getConfig())
	require.NoError(t, err)

	subject, ok := mailHeaderValue(t, string(mocm.data), "Subject")
	require.True(t, ok, "Subject header must be present")

	// The value must be an RFC 2047 encoded-word, not the raw UTF-8 string.
	assert.Contains(t, strings.ToLower(subject), "=?utf-8?", "Subject must be RFC 2047 encoded")
	assert.NotContains(t, subject, "Café", "raw UTF-8 subject must not leak into the header")
	assert.NotContains(t, subject, "你好", "raw UTF-8 subject must not leak into the header")

	// Decoding the encoded-word(s) must round-trip back to the original subject,
	// without locking in the exact encoding go-mail happens to emit.
	decoded, err := new(mime.WordDecoder).DecodeHeader(subject)
	require.NoError(t, err)
	assert.Equal(t, m.subject, decoded)
}

// TestSendMailMIMEStructure verifies the multipart container layout: with text
// and HTML bodies a multipart/alternative is produced, and with an embedded
// file the whole thing is wrapped in a multipart/related whose embedded part
// carries a Content-ID and inline disposition.
func TestSendMailMIMEStructure(t *testing.T) {
	t.Run("text and html without embed produce multipart/alternative", func(t *testing.T) {
		mocm := &mockMailer{}
		m := mailData{
			mimeTo:   "test@example.com",
			smtpTo:   "test@example.com",
			from:     mail.Address{Address: "from@example.com"},
			htmlBody: "<p>Hello <b>world</b></p>",
		}
		err := sendMail(mocm, m, time.Now(), getConfig())
		require.NoError(t, err)

		data := string(mocm.data)
		ct, ok := mailHeaderValue(t, data, "Content-Type")
		require.True(t, ok, "Content-Type header must be present")
		assert.Contains(t, ct, "multipart/alternative", "top-level container should be multipart/alternative")
		assert.NotContains(t, ct, "multipart/related", "no embedded files means no multipart/related wrapper")
		assert.Contains(t, data, "text/plain", "plain text part must be present")
		assert.Contains(t, data, "text/html", "html part must be present")
	})

	t.Run("embedded file produces multipart/related with inline Content-ID part", func(t *testing.T) {
		mocm := &mockMailer{}
		m := mailData{
			mimeTo:   "test@example.com",
			smtpTo:   "test@example.com",
			from:     mail.Address{Address: "from@example.com"},
			htmlBody: "<p>Hello <b>world</b></p>",
			embeddedFiles: map[string]io.Reader{
				"logo.png": bytes.NewReader([]byte("PNGDATA")),
			},
		}
		err := sendMail(mocm, m, time.Now(), getConfig())
		require.NoError(t, err)

		data := string(mocm.data)
		ct, ok := mailHeaderValue(t, data, "Content-Type")
		require.True(t, ok, "Content-Type header must be present")
		assert.Contains(t, ct, "multipart/related", "an embedded file must be wrapped in multipart/related")

		// Both alternatives still exist inside the related container.
		assert.Contains(t, data, "multipart/alternative", "multipart/alternative must remain nested inside multipart/related")
		assert.Contains(t, data, "text/plain")
		assert.Contains(t, data, "text/html")

		lower := strings.ToLower(data)
		assert.Contains(t, lower, "content-id: <logo.png>", "embedded part must carry a Content-ID")
		assert.Contains(t, lower, "content-disposition: inline", "embedded part must be inline")
		assert.Contains(t, data, `filename="logo.png"`, "embedded part must reference its filename")
	})
}

// TestSendMailDateHeader verifies a Date header is present and RFC 5322 shaped
// (parseable by net/mail). SetDateWithValue regressions would break this.
func TestSendMailDateHeader(t *testing.T) {
	mocm := &mockMailer{}
	date := time.Date(2026, 7, 6, 12, 0, 0, 0, time.UTC)
	m := mailData{
		mimeTo:   "test@example.com",
		smtpTo:   "test@example.com",
		from:     mail.Address{Address: "from@example.com"},
		htmlBody: "hi",
	}
	err := sendMail(mocm, m, date, getConfig())
	require.NoError(t, err)

	value, ok := mailHeaderValue(t, string(mocm.data), "Date")
	require.True(t, ok, "Date header must be present")

	parsed, err := mail.ParseDate(value)
	require.NoError(t, err, "Date header %q must be RFC 5322 parseable", value)
	assert.True(t, parsed.Equal(date), "parsed Date %s should match the supplied time %s", parsed, date)
}

// TestSendMailComplianceHeaders verifies the bulk/auto-generated headers used to
// signal automated mail are present.
func TestSendMailComplianceHeaders(t *testing.T) {
	mocm := &mockMailer{}
	m := mailData{
		mimeTo:   "test@example.com",
		smtpTo:   "test@example.com",
		from:     mail.Address{Address: "from@example.com"},
		htmlBody: "hi",
	}
	err := sendMail(mocm, m, time.Now(), getConfig())
	require.NoError(t, err)

	autoSubmitted, ok := mailHeaderValue(t, string(mocm.data), "Auto-Submitted")
	require.True(t, ok, "Auto-Submitted header must be present")
	assert.Equal(t, "auto-generated", autoSubmitted)

	precedence, ok := mailHeaderValue(t, string(mocm.data), "Precedence")
	require.True(t, ok, "Precedence header must be present")
	assert.Equal(t, "bulk", precedence)
}

// TestSendMailBodyCharset verifies the body parts declare a UTF-8 charset,
// tolerant of casing and quoting differences between libraries.
func TestSendMailBodyCharset(t *testing.T) {
	mocm := &mockMailer{}
	m := mailData{
		mimeTo:   "test@example.com",
		smtpTo:   "test@example.com",
		from:     mail.Address{Address: "from@example.com"},
		htmlBody: "<p>hi</p>",
	}
	err := sendMail(mocm, m, time.Now(), getConfig())
	require.NoError(t, err)

	lower := strings.ToLower(string(mocm.data))
	// Be tolerant of charset=UTF-8 vs charset="UTF-8".
	hasCharset := strings.Contains(lower, "charset=utf-8") || strings.Contains(lower, `charset="utf-8"`)
	assert.True(t, hasCharset, "body parts must declare a UTF-8 charset")
}

// TestSendMailFromDisplayName verifies that a From display name renders and that
// a non-ASCII display name is RFC 2047 encoded rather than emitted raw.
func TestSendMailFromDisplayName(t *testing.T) {
	t.Run("ASCII display name renders literally", func(t *testing.T) {
		mocm := &mockMailer{}
		m := mailData{
			mimeTo:   "test@example.com",
			smtpTo:   "test@example.com",
			from:     mail.Address{Name: "Plain Name", Address: "from@example.com"},
			htmlBody: "hi",
		}
		err := sendMail(mocm, m, time.Now(), getConfig())
		require.NoError(t, err)

		from, ok := mailHeaderValue(t, string(mocm.data), "From")
		require.True(t, ok, "From header must be present")
		assert.Contains(t, from, "Plain Name")
		assert.Contains(t, from, "<from@example.com>")
		assert.NotContains(t, from, "=?", "an ASCII display name must not be RFC 2047 encoded")
	})

	t.Run("non-ASCII display name is RFC 2047 encoded", func(t *testing.T) {
		mocm := &mockMailer{}
		m := mailData{
			mimeTo:   "test@example.com",
			smtpTo:   "test@example.com",
			from:     mail.Address{Name: "Café Admin ☕", Address: "from@example.com"},
			htmlBody: "hi",
		}
		err := sendMail(mocm, m, time.Now(), getConfig())
		require.NoError(t, err)

		from, ok := mailHeaderValue(t, string(mocm.data), "From")
		require.True(t, ok, "From header must be present")
		assert.Contains(t, strings.ToLower(from), "=?utf-8?", "non-ASCII display name must be RFC 2047 encoded")
		assert.NotContains(t, from, "Café", "raw UTF-8 display name must not leak into the header")
		assert.Contains(t, from, "<from@example.com>")
	})
}

// TestSendMailCcDisplayName verifies a Cc address with a display name renders
// correctly through the address parser.
func TestSendMailCcDisplayName(t *testing.T) {
	mocm := &mockMailer{}
	m := mailData{
		mimeTo:   "test@example.com",
		smtpTo:   "test@example.com",
		from:     mail.Address{Address: "from@example.com"},
		cc:       `"Cc Person" <cc@example.com>`,
		htmlBody: "hi",
	}
	err := sendMail(mocm, m, time.Now(), getConfig())
	require.NoError(t, err)

	cc, ok := mailHeaderValue(t, string(mocm.data), "Cc")
	require.True(t, ok, "Cc header must be present")
	assert.Contains(t, cc, "Cc Person")
	assert.Contains(t, cc, "<cc@example.com>")
}

// fakeSMTPServer serves every connection with handle and returns a config pointing at it.
func fakeSMTPServer(t *testing.T, handle func(conn net.Conn)) *SMTPConfig {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { l.Close() })

	go func() {
		for {
			conn, acceptErr := l.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				handle(conn)
			}()
		}
	}()

	host, port, err := net.SplitHostPort(l.Addr().String())
	require.NoError(t, err)
	return &SMTPConfig{
		Hostname:      "localhost",
		ServerName:    host,
		Server:        host,
		Port:          port,
		ServerTimeout: 1,
	}
}

// discardUntilClosed reads from conn without ever answering, until the client hangs up.
func discardUntilClosed(conn net.Conn) {
	_, _ = io.Copy(io.Discard, conn)
}

func TestConnectionTimeouts(t *testing.T) {
	t.Run("server never greets", func(t *testing.T) {
		cfg := fakeSMTPServer(t, discardUntilClosed)

		start := time.Now()
		err := TestConnection(context.Background(), cfg)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Less(t, time.Since(start), 5*time.Second)
	})

	t.Run("server stalls after the greeting", func(t *testing.T) {
		cfg := fakeSMTPServer(t, func(conn net.Conn) {
			_, _ = conn.Write([]byte("220 localhost ESMTP\r\n"))
			discardUntilClosed(conn)
		})

		start := time.Now()
		err := TestConnection(context.Background(), cfg)
		require.ErrorIs(t, err, context.DeadlineExceeded, "ServerTimeout should bound Hello, not just the greeting")
		assert.ErrorContains(t, err, "unable to send hello message")
		assert.Less(t, time.Since(start), 5*time.Second)
	})

	t.Run("server stalls after STARTTLS", func(t *testing.T) {
		cfg := fakeSMTPServer(t, func(conn net.Conn) {
			r := textproto.NewConn(conn)
			_ = r.PrintfLine("220 localhost ESMTP")
			for {
				line, err := r.ReadLine()
				if err != nil || strings.HasPrefix(line, "STARTTLS") {
					break
				}
				_ = r.PrintfLine("250 STARTTLS")
			}
			discardUntilClosed(conn)
		})
		cfg.ConnectionSecurity = StartTLS

		start := time.Now()
		err := TestConnection(context.Background(), cfg)
		require.ErrorIs(t, err, context.DeadlineExceeded, "a timed-out STARTTLS must not pass the test")
		assert.Less(t, time.Since(start), 5*time.Second)
	})

	t.Run("caller cancels", func(t *testing.T) {
		cfg := fakeSMTPServer(t, func(conn net.Conn) {
			_, _ = conn.Write([]byte("220 localhost ESMTP\r\n"))
			discardUntilClosed(conn)
		})
		cfg.ServerTimeout = 60

		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()

		start := time.Now()
		err := TestConnection(ctx, cfg)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Less(t, time.Since(start), 5*time.Second)
	})

	t.Run("successful handshake", func(t *testing.T) {
		cfg := fakeSMTPServer(t, func(conn net.Conn) {
			r := textproto.NewConn(conn)
			_ = r.PrintfLine("220 localhost ESMTP")
			for {
				line, err := r.ReadLine()
				if err != nil {
					return
				}
				switch {
				case strings.HasPrefix(line, "EHLO"):
					_ = r.PrintfLine("250 localhost")
				case strings.HasPrefix(line, "QUIT"):
					_ = r.PrintfLine("221 bye")
					return
				default:
					_ = r.PrintfLine("502 not implemented")
				}
			}
		})

		require.NoError(t, TestConnection(context.Background(), cfg))
	})
}

func TestSMTPNotConfigured(t *testing.T) {
	for name, blank := range map[string]func(cfg *SMTPConfig){
		"empty server":          func(cfg *SMTPConfig) { cfg.Server = "" },
		"empty port":            func(cfg *SMTPConfig) { cfg.Port = "" },
		"empty server and port": func(cfg *SMTPConfig) { cfg.Server, cfg.Port = "", "" },
	} {
		t.Run(name, func(t *testing.T) {
			var dialed atomic.Bool
			cfg := fakeSMTPServer(t, func(conn net.Conn) { dialed.Store(true) })
			blank(cfg)

			_, err := connectToSMTPServer(context.Background(), cfg)
			assert.ErrorIs(t, err, ErrSMTPNotConfigured)

			err = TestConnection(context.Background(), cfg)
			assert.ErrorIs(t, err, ErrSMTPNotConfigured)

			err = SendMailUsingConfig("test@example.com", "subject", "body", cfg, false, "", "", "", "", "")
			assert.ErrorIs(t, err, ErrSMTPNotConfigured)

			// An empty server would otherwise dial the fake server's port on localhost.
			assert.False(t, dialed.Load(), "should not dial the SMTP server")
		})
	}
}

func TestNewSMTPClientAdvancedCallerCancels(t *testing.T) {
	cfg := fakeSMTPServer(t, discardUntilClosed)

	conn, err := connectToSMTPServer(context.Background(), cfg)
	require.NoError(t, err)
	defer conn.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// A cancelled caller context used to be mistaken for a successful greeting and return a nil client.
	c, err := NewSMTPClientAdvanced(ctx, conn, cfg)
	require.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, c)
}

func TestNewSMTPClientAdvancedDeadlineDuringGreeting(t *testing.T) {
	cfg := fakeSMTPServer(t, discardUntilClosed)

	conn, err := connectToSMTPServer(context.Background(), cfg)
	require.NoError(t, err)
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	c, err := NewSMTPClientAdvanced(ctx, conn, cfg)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Nil(t, c)
	assert.Less(t, time.Since(start), 5*time.Second)

	_, err = conn.Write([]byte("QUIT\r\n"))
	assert.ErrorIs(t, err, net.ErrClosed, "the connection should be closed when the deadline ends the greeting")
}

func TestStartTLSError(t *testing.T) {
	for name, tc := range map[string]struct {
		reply string
		want  string
	}{
		"STARTTLS refused":       {reply: "454 TLS not available", want: "unable to start TLS"},
		"STARTTLS not supported": {reply: "502 not implemented", want: "SMTP server does not support STARTTLS"},
		"STARTTLS unrecognized":  {reply: "500 unrecognized command", want: "SMTP server does not support STARTTLS"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := fakeSMTPServer(t, func(conn net.Conn) {
				r := textproto.NewConn(conn)
				_ = r.PrintfLine("220 localhost ESMTP")
				for {
					line, err := r.ReadLine()
					if err != nil {
						return
					}
					switch {
					case strings.HasPrefix(line, "EHLO"):
						_ = r.PrintfLine("250-localhost")
						_ = r.PrintfLine("250 STARTTLS")
					case strings.HasPrefix(line, "STARTTLS"):
						_ = r.PrintfLine("%s", tc.reply)
					case strings.HasPrefix(line, "MAIL FROM"):
						t.Errorf("mail transaction started: %s", line)
						_ = r.PrintfLine("250 OK")
					case strings.HasPrefix(line, "QUIT"):
						_ = r.PrintfLine("221 bye")
						return
					default:
						_ = r.PrintfLine("250 OK")
					}
				}
			})
			cfg.ConnectionSecurity = StartTLS
			cfg.FeedbackEmail = "sender@example.com"

			err := TestConnection(context.Background(), cfg)
			require.ErrorContains(t, err, tc.want)

			err = SendMailUsingConfig("recipient@example.com", "subject", "body", cfg, false, "", "", "", "", "")
			require.ErrorContains(t, err, tc.want)
		})
	}
}

type capturedLogs struct {
	logger *mlog.Logger
	buf    mlog.Buffer
}

// captureGlobalLogs points the package-level logger at a buffer for the rest of the test.
func captureGlobalLogs(t *testing.T) *capturedLogs {
	t.Helper()

	logger, err := mlog.NewLogger()
	require.NoError(t, err)

	logs := &capturedLogs{logger: logger}
	require.NoError(t, mlog.AddWriterTarget(logger, &logs.buf, true, mlog.StdAll...))

	mlog.InitGlobalLogger(logger)
	t.Cleanup(func() {
		mlog.InitGlobalLogger(nil)
		require.NoError(t, logger.Shutdown())
	})
	return logs
}

// atLevel flushes the logger and returns the raw JSON lines logged at level.
func (c *capturedLogs) atLevel(t *testing.T, level string) []string {
	t.Helper()

	require.NoError(t, c.logger.Flush())
	var lines []string
	for line := range strings.Lines(c.buf.String()) {
		var entry struct {
			Level string `json:"level"`
		}
		require.NoError(t, json.Unmarshal([]byte(line), &entry))
		if entry.Level == level {
			lines = append(lines, line)
		}
	}
	return lines
}

// smtpTransactionServer runs a minimal SMTP server that answers RCPT TO with rcptReply.
func smtpTransactionServer(t *testing.T, rcptReply string) *SMTPConfig {
	t.Helper()

	cfg := fakeSMTPServer(t, func(conn net.Conn) {
		r := textproto.NewConn(conn)
		_ = r.PrintfLine("220 localhost ESMTP")
		for {
			line, err := r.ReadLine()
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "RCPT TO"):
				_ = r.PrintfLine("%s", rcptReply)
			case strings.HasPrefix(line, "DATA"):
				_ = r.PrintfLine("354 go ahead")
				if _, err := r.ReadDotLines(); err != nil {
					return
				}
				_ = r.PrintfLine("250 queued")
			case strings.HasPrefix(line, "QUIT"):
				_ = r.PrintfLine("221 bye")
				return
			default:
				_ = r.PrintfLine("250 OK")
			}
		}
	})
	cfg.FeedbackEmail = "sender@example.com"
	return cfg
}

func TestSendMailRecipientLogging(t *testing.T) {
	const recipient = "jane.doe@customer.example.com"

	t.Run("info level logs only the recipient domain", func(t *testing.T) {
		logs := captureGlobalLogs(t)
		cfg := smtpTransactionServer(t, "250 OK")

		require.NoError(t, SendMailUsingConfig(recipient, "subject", "body", cfg, false, "", "", "", "", ""))

		infoLines := logs.atLevel(t, "info")
		require.Len(t, infoLines, 1)
		assert.Contains(t, infoLines[0], `"msg":"sending mail"`)
		assert.Contains(t, infoLines[0], `"to_domain":"customer.example.com"`)
		assert.NotContains(t, infoLines[0], recipient)

		debugLines := strings.Join(logs.atLevel(t, "debug"), "")
		assert.Contains(t, debugLines, recipient, "the full recipient should still be available at debug level")
	})

	t.Run("rejected recipient is named in the returned error", func(t *testing.T) {
		logs := captureGlobalLogs(t)
		cfg := smtpTransactionServer(t, "550 mailbox unavailable")

		err := SendMailUsingConfig(recipient, "subject", "body", cfg, false, "", "", "", "", "")
		require.Error(t, err)
		assert.ErrorContains(t, err, "failed to send mail to "+recipient)
		assert.ErrorContains(t, err, `failed to set the to address: 550 "mailbox unavailable"`)

		for _, line := range logs.atLevel(t, "info") {
			assert.NotContains(t, line, recipient)
		}
	})
}

func TestRecipientDomain(t *testing.T) {
	for address, want := range map[string]string{
		"jane@example.com":              "example.com",
		`"Jane Doe" <jane@example.com>`: "example.com",
		`"a@b" <jane@example.com>`:      "example.com",
		"not-an-address":                "",
		"":                              "",
	} {
		assert.Equal(t, want, recipientDomain(address), "address %q", address)
	}
}
