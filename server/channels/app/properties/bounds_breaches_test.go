// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// refusalCountRE reads the count and examples a stored-value refusal puts in its details.
var refusalCountRE = regexp.MustCompile(`: (\d+) (?:stored |contained |values name).*e\.g\. (.*)$`)

// refusedBreaches returns the count and the example targets of a stored-value refusal.
func refusedBreaches(t *testing.T, err error, id string) (int64, []string) {
	t.Helper()
	var appErr *model.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, id, appErr.Id, appErr.DetailedError)
	m := refusalCountRE.FindStringSubmatch(appErr.DetailedError)
	require.NotNil(t, m, appErr.DetailedError)
	n, convErr := strconv.ParseInt(m[1], 10, 64)
	require.NoError(t, convErr)
	return n, strings.Split(m[2], ", ")
}

// translatedMessage is the English a client is shown for err.
func translatedMessage(t *testing.T, err error) string {
	t.Helper()
	var appErr *model.AppError
	require.ErrorAs(t, err, &appErr)
	appErr.Translate(i18n.GetUserTranslations("en"))
	return appErr.Message
}

func targetIDs(values []*model.PropertyValue) []string {
	ids := make([]string, len(values))
	for i, v := range values {
		ids[i] = v.TargetID
	}
	return ids
}

// hidingHook hides the values of one target from every read, as masking would.
type hidingHook struct {
	BasePropertyHook
	targetID string
}

func (h hidingHook) PostGetPropertyValues(_ request.CTX, values []*model.PropertyValue) ([]*model.PropertyValue, error) {
	return slices.DeleteFunc(values, func(v *model.PropertyValue) bool { return v.TargetID == h.targetID }), nil
}

func TestFieldBoundsBreaches(t *testing.T) {
	th := Setup(t)
	rctx := th.Context
	below := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}}
	team := th.CreateTeam(t)

	seed := func(f *model.PropertyField, targetType, targetID, optionID string) {
		t.Helper()
		_, err := th.dbStore.PropertyValue().Upsert([]*model.PropertyValue{{GroupID: f.GroupID, FieldID: f.ID, TargetType: targetType, TargetID: targetID, Value: json.RawMessage(`"` + optionID + `"`)}})
		require.NoError(t, err)
	}
	post := func(f *model.PropertyField, channelID, optionID string) string {
		t.Helper()
		p, err := th.dbStore.Post().Save(rctx, &model.Post{ChannelId: channelID, UserId: model.NewId(), Message: "m " + model.NewId()})
		require.NoError(t, err)
		seed(f, model.PropertyValueTargetTypePost, p.Id, optionID)
		return p.Id
	}
	save := func(f *model.PropertyField, bounds model.PropertyBounds, mutability model.PropertyFieldMutability) error {
		c := *f
		c.Bounds = bounds
		c.Mutability = mutability
		_, _, err := th.service.UpdatePropertyField(rctx, f.GroupID, &c)
		return err
	}

	t.Run("lists what the save is refused for, highest rank first, a page at a time", func(t *testing.T) {
		_, create, _ := boundsSetup(t, th, rctx)
		system := create(model.PropertyFieldObjectTypeSystem, nil)
		channel := create(model.PropertyFieldObjectTypeChannel, nil)
		postField := create(model.PropertyFieldObjectTypePost, below)
		seed(system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, "optmid")
		h1, h2, gone, low := model.NewId(), model.NewId(), model.NewId(), model.NewId()
		seed(channel, model.PropertyValueTargetTypeChannel, h1, "opthigh")
		seed(channel, model.PropertyValueTargetTypeChannel, h2, "opthigh")
		seed(channel, model.PropertyValueTargetTypeChannel, gone, "optgone")
		seed(channel, model.PropertyValueTargetTypeChannel, low, "optlow")
		// A post in a channel with no value falls back to the server once channels carry the rule.
		fallback := post(postField, th.CreateChannel(t, team.Id).Id, "opthigh")

		high := []string{h1, h2, fallback}
		slices.Sort(high)
		want := append(high, gone)

		wantCounts := map[string]int64{model.PropertyValueTargetTypeChannel: 3, model.PropertyValueTargetTypePost: 1}
		counts, values, err := th.service.FieldBoundsBreaches(rctx, channel.GroupID, &model.PropertyField{ID: channel.ID, Bounds: below}, "", 0, 10)
		require.NoError(t, err)
		assert.Equal(t, wantCounts, counts)
		assert.Equal(t, want, targetIDs(values))

		counts, values, err = th.service.FieldBoundsBreaches(rctx, channel.GroupID, &model.PropertyField{ID: channel.ID, Bounds: below}, "", 1, 2)
		require.NoError(t, err)
		assert.Equal(t, wantCounts, counts)
		assert.Equal(t, want[1:3], targetIDs(values))

		err = save(channel, below, "")
		count, examples := refusedBreaches(t, err, "app.property_field.bounds_stored_values.app_error")
		assert.EqualValues(t, 4, count)
		assert.Equal(t, want, examples)
		assert.Equal(t, "4 stored values already break this rule, for example on "+strings.Join(want, ", ")+". Change those values first.", translatedMessage(t, err))
	})

	t.Run("a lock over values naming a deleted option lists those values", func(t *testing.T) {
		_, create, _ := boundsSetup(t, th, rctx)
		channel := create(model.PropertyFieldObjectTypeChannel, nil)
		stuck := model.NewId()
		seed(channel, model.PropertyValueTargetTypeChannel, stuck, "optgone")
		seed(channel, model.PropertyValueTargetTypeChannel, model.NewId(), "optlow")

		counts, values, err := th.service.FieldBoundsBreaches(rctx, channel.GroupID, &model.PropertyField{ID: channel.ID, Mutability: model.PropertyFieldMutabilityWriteOnce}, "", 0, 10)
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{model.PropertyValueTargetTypeChannel: 1}, counts)
		assert.Equal(t, []string{stuck}, targetIDs(values))

		err = save(channel, nil, model.PropertyFieldMutabilityWriteOnce)
		count, examples := refusedBreaches(t, err, "app.property_field.mutability_deleted_options.app_error")
		assert.EqualValues(t, 1, count)
		assert.Equal(t, []string{stuck}, examples)
		assert.Equal(t, "1 value names a deleted option, on "+stuck+". Fix or clear it before locking the field.", translatedMessage(t, err))
	})

	t.Run("a change the save refuses for another reason gets that refusal", func(t *testing.T) {
		_, create, _ := boundsSetup(t, th, rctx)
		// No system field, so the parent rule has nothing to compare with.
		channel := create(model.PropertyFieldObjectTypeChannel, nil)
		_, _, err := th.service.FieldBoundsBreaches(rctx, channel.GroupID, &model.PropertyField{ID: channel.ID, Bounds: below}, "", 0, 10)
		requireAppErrorID(t, err, "app.property_field.bounds_parent_field.app_error", http.StatusBadRequest)

		sideways := model.PropertyBounds{{Operator: "sideways", Reference: model.PropertyBoundsReferenceParent}}
		_, _, err = th.service.FieldBoundsBreaches(rctx, channel.GroupID, &model.PropertyField{ID: channel.ID, Bounds: sideways}, "", 0, 10)
		requireAppErrorID(t, err, "model.property_field.is_valid.app_error", http.StatusBadRequest)
	})

	t.Run("a value the reader may not see is left out but counted", func(t *testing.T) {
		_, create, _ := boundsSetup(t, th, rctx)
		system := create(model.PropertyFieldObjectTypeSystem, nil)
		channel := create(model.PropertyFieldObjectTypeChannel, nil)
		seed(system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, "optlow")
		shown, hidden := model.NewId(), model.NewId()
		seed(channel, model.PropertyValueTargetTypeChannel, shown, "opthigh")
		seed(channel, model.PropertyValueTargetTypeChannel, hidden, "opthigh")

		hooks := th.service.hooks
		th.service.AddHook(hidingHook{targetID: hidden})
		t.Cleanup(func() { th.service.hooks = hooks })

		counts, values, err := th.service.FieldBoundsBreaches(rctx, channel.GroupID, &model.PropertyField{ID: channel.ID, Bounds: below}, "", 0, 10)
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{model.PropertyValueTargetTypeChannel: 2}, counts)
		assert.Equal(t, []string{shown}, targetIDs(values))
	})
}

func TestValueBoundsBreaches(t *testing.T) {
	th := Setup(t)
	rctx := th.Context
	below := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}}
	team := th.CreateTeam(t)

	type fixture struct{ system, channel, user, post *model.PropertyField }
	setup := func(t *testing.T) fixture {
		t.Helper()
		_, create, _ := boundsSetup(t, th, rctx)
		f := fixture{
			system:  create(model.PropertyFieldObjectTypeSystem, nil),
			channel: create(model.PropertyFieldObjectTypeChannel, below),
			user:    create(model.PropertyFieldObjectTypeUser, nil),
		}
		f.post = create(model.PropertyFieldObjectTypePost, below)
		// The service is shared, so take the hook back off: a later subtest would otherwise run it too.
		hooks := th.service.hooks
		th.service.AddHook(NewBoundsHook(th.service, func() bool { return true }, nil, nil, nil))
		t.Cleanup(func() { th.service.hooks = hooks })
		return f
	}
	seed := func(f *model.PropertyField, targetType, targetID, raw string) {
		t.Helper()
		_, err := th.dbStore.PropertyValue().Upsert([]*model.PropertyValue{{GroupID: f.GroupID, FieldID: f.ID, TargetType: targetType, TargetID: targetID, Value: json.RawMessage(raw)}})
		require.NoError(t, err)
	}
	post := func(f fixture, channelID, optionID string) string {
		t.Helper()
		p, err := th.dbStore.Post().Save(rctx, &model.Post{ChannelId: channelID, UserId: model.NewId(), Message: "m " + model.NewId()})
		require.NoError(t, err)
		seed(f.post, model.PropertyValueTargetTypePost, p.Id, `"`+optionID+`"`)
		return p.Id
	}
	systemValue := func(f fixture, raw string) *model.PropertyValue {
		return &model.PropertyValue{GroupID: f.system.GroupID, FieldID: f.system.ID, TargetType: model.PropertyValueTargetTypeSystem, TargetID: model.PropertyValueSystemTargetID, Value: json.RawMessage(raw)}
	}

	t.Run("a new server value lists the channels and fallback posts its write is refused for", func(t *testing.T) {
		f := setup(t)
		seed(f.system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, `"opthigh"`)
		mid, high := th.CreateChannel(t, team.Id).Id, th.CreateChannel(t, team.Id).Id
		seed(f.channel, model.PropertyValueTargetTypeChannel, mid, `"optmid"`)
		seed(f.channel, model.PropertyValueTargetTypeChannel, high, `"opthigh"`)
		post(f, high, "opthigh") // judged against its channel, not the server
		fallback := post(f, th.CreateChannel(t, team.Id).Id, "optmid")

		counts, values, err := th.service.ValueBoundsBreaches(rctx, f.system.GroupID, systemValue(f, `"optlow"`), "", 0, 10)
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{model.PropertyValueTargetTypeChannel: 2, model.PropertyValueTargetTypePost: 1}, counts)
		mids := []string{mid, fallback}
		slices.Sort(mids)
		assert.Equal(t, append([]string{high}, mids...), targetIDs(values))

		_, err = th.service.UpsertPropertyValue(rctx, systemValue(f, `"optlow"`))
		count, examples := refusedBreaches(t, err, "app.property_value.bounds_contained_values.app_error")
		assert.EqualValues(t, 3, count)
		assert.Equal(t, targetIDs(values), examples)
	})

	t.Run("a new channel value lists the channel's posts", func(t *testing.T) {
		f := setup(t)
		c := th.CreateChannel(t, team.Id).Id
		seed(f.channel, model.PropertyValueTargetTypeChannel, c, `"opthigh"`)
		above := post(f, c, "opthigh")
		post(f, c, "optlow")
		post(f, th.CreateChannel(t, team.Id).Id, "opthigh")
		proposed := &model.PropertyValue{GroupID: f.channel.GroupID, FieldID: f.channel.ID, TargetType: model.PropertyValueTargetTypeChannel, TargetID: c, Value: json.RawMessage(`"optmid"`)}

		counts, values, err := th.service.ValueBoundsBreaches(rctx, f.channel.GroupID, proposed, "", 0, 10)
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{model.PropertyValueTargetTypePost: 1}, counts)
		assert.Equal(t, []string{above}, targetIDs(values))

		_, err = th.service.UpsertPropertyValue(rctx, proposed)
		count, examples := refusedBreaches(t, err, "app.property_value.bounds_contained_values_channel.app_error")
		assert.EqualValues(t, 1, count)
		assert.Equal(t, []string{above}, examples)
	})

	t.Run("nothing is listed where the write isn't checked", func(t *testing.T) {
		f := setup(t)
		seed(f.system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, `"optmid"`)
		seed(f.channel, model.PropertyValueTargetTypeChannel, th.CreateChannel(t, team.Id).Id, `"opthigh"`)

		for name, v := range map[string]*model.PropertyValue{
			"a clear":          systemValue(f, `null`),
			"the stored value": systemValue(f, `"optmid"`),
			"a user value":     {GroupID: f.user.GroupID, FieldID: f.user.ID, TargetType: model.PropertyValueTargetTypeUser, TargetID: model.NewId(), Value: json.RawMessage(`"optlow"`)},
		} {
			counts, values, err := th.service.ValueBoundsBreaches(rctx, f.system.GroupID, v, "", 0, 10)
			require.NoError(t, err, name)
			assert.Empty(t, counts, name)
			assert.Empty(t, values, name)
		}
	})

	t.Run("a value that can't be ranked gets the write's refusal", func(t *testing.T) {
		f := setup(t)
		_, _, err := th.service.ValueBoundsBreaches(rctx, f.system.GroupID, systemValue(f, `"optgone"`), "", 0, 10)
		requireAppErrorID(t, err, "app.property_value.bounds_check_failed.app_error", http.StatusConflict)
	})
}
