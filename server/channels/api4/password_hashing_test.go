// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/password/hashers"
)

// holdPasswordHashSlots occupies every password hashing slot on the server
// until the returned function is called.
func holdPasswordHashSlots(t *testing.T) (release func()) {
	t.Helper()

	gone, cancel := context.WithCancel(context.Background())
	cancel()
	probe := hashers.WithRequestContext(context.Background(), gone)

	done := make(chan struct{})
	var wg sync.WaitGroup
	for hashers.Run(probe, func() {}) == nil {
		started := make(chan struct{})
		wg.Go(func() {
			_ = hashers.Run(context.Background(), func() {
				close(started)
				<-done
			})
		})
		<-started
	}

	var once sync.Once
	release = func() {
		once.Do(func() {
			close(done)
			wg.Wait()
		})
	}
	t.Cleanup(release)
	return release
}

// abandon sends a request that the client gives up on while the server is
// still waiting for a password hashing slot.
func abandon(t *testing.T, send func(ctx context.Context) error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, send(ctx), context.DeadlineExceeded)
}

// Not parallel: it holds the password hashing slots shared by the whole process.
func TestPasswordHashingWhileServerIsBusy(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.TeamSettings.EnableOpenServer = true
		*cfg.TeamSettings.EnableUserCreation = true
	})

	t.Run("requests that wait too long get 503 with Retry-After", func(t *testing.T) {
		user := th.CreateUser(t)
		signUpEmail := model.NewTestEmail()

		t.Run("while every slot is in use", func(t *testing.T) {
			holdPasswordHashSlots(t)

			for _, tc := range []struct {
				name string
				send func() (*model.Response, error)
			}{
				{"sign-up", func() (*model.Response, error) {
					_, resp, err := th.CreateClient().CreateUser(context.Background(), &model.User{
						Email:    signUpEmail,
						Username: model.NewUsername(),
						Password: model.NewTestPassword(),
					})
					return resp, err
				}},
				{"password reset", func() (*model.Response, error) {
					return th.SystemAdminClient.UpdateUserPassword(context.Background(), user.Id, "", model.NewTestPassword())
				}},
				{"login to a known account", func() (*model.Response, error) {
					_, resp, err := th.CreateClient().Login(context.Background(), user.Email, user.Password)
					return resp, err
				}},
				{"login to an unknown account", func() (*model.Response, error) {
					_, resp, err := th.CreateClient().Login(context.Background(), model.NewTestEmail(), model.NewTestPassword())
					return resp, err
				}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()

					start := time.Now()
					resp, err := tc.send()
					CheckErrorID(t, err, "app.password.hash_busy.app_error")
					CheckServiceUnavailableStatus(t, resp)
					require.Equal(t, strconv.Itoa(int(hashers.MaxRequestWait.Seconds())), resp.Header.Get("Retry-After"))
					require.GreaterOrEqual(t, time.Since(start), hashers.MaxRequestWait)
				})
			}
		})

		_, appErr := th.App.GetUserByEmail(signUpEmail)
		require.NotNil(t, appErr, "the user must not have been created")
		_, _, err := th.CreateClient().Login(context.Background(), user.Email, user.Password)
		require.NoError(t, err, "the password must not have changed")
	})

	t.Run("abandoned password reset does not hash once the client is gone", func(t *testing.T) {
		user := th.CreateUser(t)
		release := holdPasswordHashSlots(t)

		abandon(t, func(ctx context.Context) error {
			_, err := th.SystemAdminClient.UpdateUserPassword(ctx, user.Id, "", model.NewTestPassword())
			return err
		})
		time.Sleep(time.Second)
		release()

		assert.Never(t, func() bool {
			_, resp, err := th.CreateClient().Login(context.Background(), user.Email, user.Password)
			return err != nil || resp.StatusCode != 200
		}, time.Second, 200*time.Millisecond, "the old password must still work")
	})

	t.Run("abandoned login does not check the password once the client is gone", func(t *testing.T) {
		user := th.CreateUser(t)
		release := holdPasswordHashSlots(t)

		abandon(t, func(ctx context.Context) error {
			_, _, err := th.CreateClient().Login(ctx, user.Email, user.Password)
			return err
		})
		time.Sleep(time.Second)
		release()

		assert.Never(t, func() bool {
			sessions, appErr := th.App.GetSessions(th.Context, user.Id)
			return appErr != nil || len(sessions) > 0
		}, time.Second, 100*time.Millisecond, "no session must have been created")
	})
}
