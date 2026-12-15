// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package jobs_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestRenamePtLocaleMigration(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	save := func(locale string) *model.User {
		user, err := th.Server.Store().User().Save(th.Context, &model.User{Email: "success+" + model.NewId() + "@simulator.amazonses.com", Username: "u" + model.NewId(), Locale: locale})
		require.NoError(t, err)
		_, appErr := th.App.GetUser(th.Context, user.Id)
		require.Nil(t, appErr)
		return user
	}
	legacy := []*model.User{save("pt"), save("pt")}
	brazilian := save("pt-BR")

	th.SetupWorkers(t)
	th.RunJob(t, model.JobTypeRenamePtLocaleMigration, nil)

	for _, user := range legacy {
		got, appErr := th.App.GetUser(th.Context, user.Id)
		require.Nil(t, appErr)
		assert.Equal(t, "pt-PT", got.Locale)
	}
	got, appErr := th.App.GetUser(th.Context, brazilian.Id)
	require.Nil(t, appErr)
	assert.Equal(t, "pt-BR", got.Locale)

	_, err := th.Server.Store().System().GetByName(model.MigrationKeyRenamePtLocale)
	require.NoError(t, err, "the migration should be marked done")
}
