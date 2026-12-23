// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Command tracing_privacy_scan sends private data through a running server that records traces, and
// then fails if any of it is in the traces. User and session IDs may be in their own attributes, and
// must be there, if the server includes them. run.sh starts what it needs. The server must have an
// empty database.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/gorilla/websocket"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

const (
	pluginID = "com.mattermost.tracing-privacy-scan"
	timeout  = 5 * time.Minute
	// The server sends its spans at least this often.
	flushTime = 10 * time.Second
	clientIP  = "203.0.113.77"
	// userAgent is one that the server can parse. The scan adds private data to it.
	userAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Mattermost/6.0.1"
)

func main() {
	url := flag.String("url", "http://localhost:8065", "URL of the server")
	traces := flag.String("traces", "traces.jsonl", "file that the collector writes")
	reportFile := flag.String("report", "report.md", "file to write the report to")
	pluginSource := flag.String("plugin", "scripts/tracing_privacy_scan/plugin/main.go", "source of the test plugin")
	includeIDs := flag.Bool("include-ids", true, "the server's IncludeUserAndSessionIDs setting")
	flag.Parse()

	if err := run(*url, *traces, *reportFile, *pluginSource, *includeIDs); err != nil {
		fmt.Fprintln(os.Stderr, "Tracing privacy scan failed:", err)
		os.Exit(1)
	}
}

func run(url, tracesFile, reportFile, pluginSource string, includeIDs bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	s := &seeder{ctx: ctx, url: url, client: model.NewAPIv4Client(url), includeIDs: includeIDs}
	if err := s.seed(pluginSource); err != nil {
		return fmt.Errorf("failed to send the test data: %w", err)
	}

	// Without tracing, there is no canary, and the scan below reports the empty file.
	time.Sleep(flushTime)
	traces, err := os.ReadFile(tracesFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	res, scanErr := scan(traces, s.secrets, s.canary, tracing.Sites())

	report := res.report(tracing.Sites(), includeIDs, scanErr)
	fmt.Println(report)
	return errors.Join(scanErr, os.WriteFile(reportFile, []byte(report), 0600))
}

// seeder sends private data to the server, and remembers it.
type seeder struct {
	ctx     context.Context
	url     string
	client  *model.Client4
	secrets []secret
	canary  string

	includeIDs bool
}

// secret returns a new value to look for. It is valid as a name, and unlike anything else.
func (s *seeder) secret(label string) string {
	value := "zq" + model.NewId()
	s.remember(label, value)
	return value
}

func (s *seeder) remember(label, value string) {
	s.secrets = append(s.secrets, secret{label: label, value: value})
}

// rememberID remembers an ID that only the attribute may have, and only if the server includes IDs.
func (s *seeder) rememberID(label, value, attribute string) {
	if !s.includeIDs {
		attribute = ""
	}
	s.secrets = append(s.secrets, secret{label: label, value: value, attribute: attribute})
}

func (s *seeder) seed(pluginSource string) error {
	s.remember("a client's IP address", clientIP)
	s.remember("a raw User-Agent header", userAgent)

	password := s.secret("a password") + "A1!"
	user, _, err := s.client.CreateUser(s.ctx, &model.User{
		Email:    s.secret("an email address") + "@example.com",
		Username: s.secret("a username"),
		Nickname: s.secret("a nickname"),
		Password: password,
	})
	if err != nil {
		return fmt.Errorf("create the admin: %w", err)
	}
	s.rememberID("a user's ID", user.Id, "user_id")

	// The response status of these doesn't matter, because they fail on purpose.
	_, _, _ = s.client.Login(s.ctx, user.Username, s.secret("a wrong password"))
	if _, _, err = s.client.Login(s.ctx, user.Username, password); err != nil {
		return fmt.Errorf("log in: %w", err)
	}
	s.remember("a session token", s.client.AuthToken)
	sessions, _, err := s.client.GetSessions(s.ctx, user.Id, "")
	if err != nil {
		return fmt.Errorf("get the sessions: %w", err)
	}
	for _, session := range sessions {
		s.rememberID("a session's ID", session.Id, "session_id")
	}

	team, _, err := s.client.CreateTeam(s.ctx, &model.Team{
		Name: s.secret("a team's name"), DisplayName: s.secret("a team's display name"), Type: model.TeamOpen,
	})
	if err != nil {
		return fmt.Errorf("create the team: %w", err)
	}
	channel, _, err := s.client.CreateChannel(s.ctx, &model.Channel{
		TeamId: team.Id, Name: s.secret("a channel's name"), DisplayName: s.secret("a channel's display name"), Type: model.ChannelTypeOpen,
	})
	if err != nil {
		return fmt.Errorf("create the channel: %w", err)
	}

	if err := s.installPlugin(pluginSource); err != nil {
		return fmt.Errorf("install the plugin: %w", err)
	}
	if err := s.seedPosts(team.Id, channel.Id); err != nil {
		return err
	}
	if err := s.seedJob(); err != nil {
		return err
	}
	if err := s.connectWebSocket(); err != nil {
		return fmt.Errorf("connect the WebSocket: %w", err)
	}
	return s.seedRequests()
}

func (s *seeder) seedPosts(teamID, channelID string) error {
	file, _, err := s.client.UploadFile(s.ctx, []byte(s.secret("a file's content")), channelID, s.secret("a file's name")+".txt")
	if err != nil {
		return fmt.Errorf("upload the file: %w", err)
	}
	post, _, err := s.client.CreatePost(s.ctx, &model.Post{
		ChannelId: channelID, Message: s.secret("a message"), FileIds: model.StringArray{file.FileInfos[0].Id},
	})
	if err != nil {
		return fmt.Errorf("create the post: %w", err)
	}
	if _, _, err = s.client.PatchPost(s.ctx, post.Id, &model.PostPatch{Message: model.NewPointer(s.secret("an edited message"))}); err != nil {
		return fmt.Errorf("edit the post: %w", err)
	}
	if _, _, err = s.client.SearchPosts(s.ctx, teamID, s.secret("search terms"), false); err != nil {
		return fmt.Errorf("search: %w", err)
	}

	_, resp, err := s.client.CreatePost(s.ctx, &model.Post{ChannelId: channelID, Message: "reject:" + s.secret("a plugin's reason to reject a post")})
	if err == nil || resp.StatusCode != http.StatusBadRequest {
		return fmt.Errorf("the plugin didn't reject the post: %w", err)
	}
	return nil
}

// seedJob runs a job that fails, with private data in both the job and its error.
func (s *seeder) seedJob() error {
	job, _, err := s.client.CreateJob(s.ctx, &model.Job{
		Type: model.JobTypeImportProcess,
		Data: model.StringMap{"import_file": s.secret("a job's data") + ".zip"},
	})
	if err != nil {
		return fmt.Errorf("create the job: %w", err)
	}
	for job.Status == model.JobStatusPending || job.Status == model.JobStatusInProgress {
		time.Sleep(time.Second)
		if job, _, err = s.client.GetJob(s.ctx, job.Id); err != nil {
			return fmt.Errorf("wait for the job: %w", err)
		}
	}
	if job.Status != model.JobStatusError {
		return fmt.Errorf("the job ended with status %q instead of an error", job.Status)
	}
	return nil
}

func (s *seeder) connectWebSocket() error {
	header := http.Header{"Authorization": {"Bearer " + s.client.AuthToken}}
	url := "ws" + s.url[len("http"):] + "/api/v4/websocket?connection_id=" + s.secret("a WebSocket's query string")
	conn, resp, err := websocket.DefaultDialer.DialContext(s.ctx, url, header)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return conn.Close()
}

// seedRequests puts private data into every part of a request.
func (s *seeder) seedRequests() error {
	bearer := "Bearer " + s.client.AuthToken
	for i, r := range []struct {
		method, path, auth string
		status             int
	}{
		{http.MethodGet, "/api/v4/users/me?", bearer, http.StatusOK},
		{http.MethodGet, "/api/v4/users/username/" + s.secret("a name in a path") + "?", bearer, http.StatusNotFound},
		{http.MethodGet, "/api/v4/users/me?access_token=" + s.secret("a token in a query string") + "&", "", http.StatusUnauthorized},
		{http.MethodGet, "/api/v4/users/me?", "Bearer " + s.secret("an invalid token"), http.StatusUnauthorized},
		{s.secret("a method"), "/api/v4/users/me?", bearer, http.StatusNotFound},
		{http.MethodGet, "/" + s.secret("a page's path") + "?", bearer, http.StatusOK},
		{http.MethodGet, "/plugins/" + s.secret("an unknown plugin's ID") + "/path?", bearer, http.StatusNotFound},
		{http.MethodPost, "/plugins/" + pluginID + "/" + s.secret("a plugin's path") + "?", bearer, http.StatusOK},
		{http.MethodGet, "/plugins/" + pluginID + "/internal?plugin_id=" + pluginID + "&", bearer, http.StatusOK},
		{http.MethodGet, "/plugins/" + pluginID + "/internal?plugin_id=" + s.secret("an unknown plugin's ID in a call") + "&", bearer, http.StatusNotFound},
	} {
		body := bytes.NewReader([]byte(s.secret("a body")))
		req, err := http.NewRequestWithContext(s.ctx, r.method, s.url+r.path+"q="+s.secret("a query string"), body)
		if err != nil {
			return err
		}
		for _, name := range []string{"Referer", "X-Custom", "Tracestate", "Accept-Language", "X-Page-Load-Context", "Connection-Id"} {
			req.Header.Set(name, s.secret("a "+name+" header"))
		}
		req.Header.Set("User-Agent", userAgent+"-"+s.secret("a User-Agent header"))
		req.Header.Set("Baggage", "key="+s.secret("a Baggage header"))
		req.Header.Set("Cookie", "custom="+s.secret("a cookie"))
		req.Header.Set("X-Forwarded-For", clientIP)
		if r.auth != "" {
			req.Header.Set("Authorization", r.auth)
		}

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		if resp.StatusCode != r.status {
			// Leaves out the path, which holds test data.
			return fmt.Errorf("request %d had status %d instead of %d", i+1, resp.StatusCode, r.status)
		}
		if resp.Header.Get(tracing.HeaderTraceID) != "" {
			s.canary = resp.Header.Get(model.HeaderRequestId)
		}
	}
	return nil
}

func (s *seeder) installPlugin(source string) error {
	dir, err := os.MkdirTemp("", "")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	executable := filepath.Join(dir, "plugin")
	build := exec.CommandContext(s.ctx, "go", "build", "-o", executable, source)
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux")
	if output, buildErr := build.CombinedOutput(); buildErr != nil {
		return fmt.Errorf("%w: %s", buildErr, output)
	}
	binary, err := os.ReadFile(executable)
	if err != nil {
		return err
	}
	manifest, err := json.Marshal(model.Manifest{
		Id: pluginID, Name: "Tracing privacy scan", Version: "1.0.0", Server: &model.ManifestServer{Executable: "plugin"},
	})
	if err != nil {
		return err
	}
	bundle, err := makeBundle(map[string][]byte{"plugin.json": manifest, "plugin": binary})
	if err != nil {
		return err
	}

	if _, _, err = s.client.UploadPluginForced(s.ctx, bundle); err != nil {
		return err
	}
	_, err = s.client.EnablePlugin(s.ctx, pluginID)
	return err
}

func makeBundle(files map[string][]byte) (io.Reader, error) {
	bundle := &bytes.Buffer{}
	gz := gzip.NewWriter(bundle)
	archive := tar.NewWriter(gz)
	for name, content := range files {
		if err := archive.WriteHeader(&tar.Header{Name: pluginID + "/" + name, Mode: 0755, Size: int64(len(content))}); err != nil {
			return nil, err
		}
		if _, err := archive.Write(content); err != nil {
			return nil, err
		}
	}
	return bundle, errors.Join(archive.Close(), gz.Close())
}
