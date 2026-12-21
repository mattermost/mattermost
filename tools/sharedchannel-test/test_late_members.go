package main

import (
	"context"
	"fmt"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

const lateMemberCount = 5

// runLateMemberTests covers MM-65698: users added to a public and a private
// channel after both were shared must sync to Server B.
func (tr *TestRunner) runLateMemberTests(ctx context.Context) error {
	tr.logger.Info("=== Late Member Sync Tests ===")

	channels := []struct {
		name     string
		chType   model.ChannelType
		idA, idB string
	}{
		{name: "late-member-public", chType: model.ChannelTypeOpen},
		{name: "late-member-private", chType: model.ChannelTypePrivate},
	}

	for i := range channels {
		ch := &channels[i]
		var err error
		ch.idA, err = tr.createChannelOnA(ctx, ch.name, ch.chType)
		if err != nil {
			tr.fail("late-member/setup-"+ch.name, err.Error())
			return err
		}
		ch.idB, err = tr.shareChannelWithB(ctx, ch.name, ch.idA)
		if err != nil {
			tr.fail("late-member/setup-"+ch.name, err.Error())
			return err
		}
	}

	userIDs := make([]string, lateMemberCount)
	for i := range lateMemberCount {
		name := fmt.Sprintf("latemem%d", i+1)
		id, err := tr.createTestUser(ctx, name)
		if err != nil {
			tr.fail("late-member/create-user-"+name, err.Error())
			return err
		}
		userIDs[i] = id
	}

	tr.logger.Info("Adding users to both shared channels...")
	for _, ch := range channels {
		for i, uid := range userIDs {
			if _, _, err := tr.clientA.AddChannelMember(ctx, ch.idA, uid); err != nil {
				tr.fail(fmt.Sprintf("late-member/add-%s-latemem%d", ch.name, i+1), err.Error())
				return err
			}
		}
	}

	tr.logger.Info("Waiting for late member sync...")
	for _, ch := range channels {
		for i := range lateMemberCount {
			name := fmt.Sprintf("latemem%d", i+1)
			testName := fmt.Sprintf("late-member/sync-%s-%s", ch.name, name)
			err := tr.waitFor(ctx, 30*time.Second, func() bool {
				return tr.verifyMemberOnB(ctx, ch.idB, name)
			})
			if err != nil {
				tr.fail(testName, fmt.Sprintf("user %s did not sync to %s on Server B: %v", name, ch.name, err))
			} else {
				tr.pass(testName)
			}
		}
	}

	return nil
}
