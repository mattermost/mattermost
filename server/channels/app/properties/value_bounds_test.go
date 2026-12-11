// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// boundsSetup gives each caller its own group and rank template (LOW < MID < HIGH, fixed option IDs
// optlow/optmid/opthigh) so matching fields never leak between tests.
func boundsSetup(t *testing.T, th *TestHelper, rctx request.CTX) (groupID string, create func(objectType string, bounds model.PropertyBounds) *model.PropertyField, createDirect func(objectType string) *model.PropertyField) {
	t.Helper()
	groupID = th.RegisterPropertyGroup(t, model.PropertyGroupVersionV3).ID
	template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:    groupID,
		ObjectType: model.PropertyFieldObjectTypeTemplate,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Type:       model.PropertyFieldTypeRank,
		Name:       "Classification " + model.NewId(),
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{
				map[string]any{"id": "optlow", "name": "LOW", "rank": 1},
				map[string]any{"id": "optmid", "name": "MID", "rank": 2},
				map[string]any{"id": "opthigh", "name": "HIGH", "rank": 3},
			},
		},
		Permissions: openPermissions(),
	})
	field := func(objectType string, bounds model.PropertyBounds) *model.PropertyField {
		return &model.PropertyField{
			GroupID:       groupID,
			ObjectType:    objectType,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          objectType + " " + model.NewId(),
			LinkedFieldID: &template.ID,
			Bounds:        bounds,
		}
	}
	create = func(objectType string, bounds model.PropertyBounds) *model.PropertyField {
		created, err := th.service.CreatePropertyField(rctx, field(objectType, bounds))
		require.NoError(t, err)
		return created
	}
	createDirect = func(objectType string) *model.PropertyField {
		f := field(objectType, nil)
		f.Type = model.PropertyFieldTypeRank
		f.Permissions = openPermissions()
		return th.CreatePropertyFieldDirect(t, f)
	}
	return
}

func TestBoundsParent(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := RequestContextWithCallerID(th.Context, model.NewId())

	belowParent := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}}

	postChannels := map[string]string{}
	newHook := func(resolver PostChannelResolver) *BoundsHook {
		return NewBoundsHook(th.service, func() bool { return true }, resolver, nil, nil)
	}
	mapResolver := func(_ request.CTX, postID string) (string, error) { return postChannels[postID], nil }

	t.Run("a channel field's parent is the system field", func(t *testing.T) {
		_, create, _ := boundsSetup(t, th, rctx)
		system := create(model.PropertyFieldObjectTypeSystem, nil)
		channel := create(model.PropertyFieldObjectTypeChannel, belowParent)

		parent, targetType, targetID, err := newHook(nil).boundsParent(rctx, channel, model.NewId())
		require.NoError(t, err)
		assert.Equal(t, system.ID, parent.ID)
		assert.Equal(t, model.PropertyValueTargetTypeSystem, targetType)
		assert.Equal(t, model.PropertyValueSystemTargetID, targetID)
	})

	t.Run("a user field's parent is the system field", func(t *testing.T) {
		_, create, _ := boundsSetup(t, th, rctx)
		system := create(model.PropertyFieldObjectTypeSystem, nil)
		user := create(model.PropertyFieldObjectTypeUser, belowParent)

		parent, targetType, targetID, err := newHook(nil).boundsParent(rctx, user, model.NewId())
		require.NoError(t, err)
		assert.Equal(t, system.ID, parent.ID)
		assert.Equal(t, model.PropertyValueTargetTypeSystem, targetType)
		assert.Equal(t, model.PropertyValueSystemTargetID, targetID)
	})

	t.Run("a post field's parent is the channel field on the post's channel", func(t *testing.T) {
		_, create, _ := boundsSetup(t, th, rctx)
		channel := create(model.PropertyFieldObjectTypeChannel, nil)
		post := create(model.PropertyFieldObjectTypePost, belowParent)
		postID, channelID := model.NewId(), model.NewId()
		postChannels[postID] = channelID

		parent, targetType, targetID, err := newHook(mapResolver).boundsParent(rctx, post, postID)
		require.NoError(t, err)
		assert.Equal(t, channel.ID, parent.ID)
		assert.Equal(t, model.PropertyValueTargetTypeChannel, targetType)
		assert.Equal(t, channelID, targetID)
	})

	t.Run("a post whose channel can't be found refuses", func(t *testing.T) {
		_, create, _ := boundsSetup(t, th, rctx)
		create(model.PropertyFieldObjectTypeChannel, nil)
		post := create(model.PropertyFieldObjectTypePost, belowParent)

		cases := map[string]PostChannelResolver{
			"no resolver":         nil,
			"resolver errors":     func(request.CTX, string) (string, error) { return "", errors.New("no such post") },
			"resolver gives \"\"": func(request.CTX, string) (string, error) { return "", nil },
		}
		for name, resolver := range cases {
			t.Run(name, func(t *testing.T) {
				_, _, _, err := newHook(resolver).boundsParent(rctx, post, model.NewId())
				require.ErrorIs(t, err, errBoundsCheckFailed)
			})
		}
	})

	t.Run("a missing matching field refuses", func(t *testing.T) {
		groupID, create, _ := boundsSetup(t, th, rctx)
		system := create(model.PropertyFieldObjectTypeSystem, nil)
		channel := create(model.PropertyFieldObjectTypeChannel, belowParent)
		// Deleting the matching field is refused while the rule depends on it, so reach the broken state through the store.
		require.NoError(t, th.service.fieldStore.Delete(groupID, system.ID))

		_, _, _, err := newHook(nil).boundsParent(rctx, channel, model.NewId())
		require.ErrorIs(t, err, errBoundsCheckFailed)
	})

	t.Run("two matching fields refuse", func(t *testing.T) {
		_, create, createDirect := boundsSetup(t, th, rctx)
		create(model.PropertyFieldObjectTypeSystem, nil)
		channel := create(model.PropertyFieldObjectTypeChannel, belowParent)
		createDirect(model.PropertyFieldObjectTypeSystem)

		_, _, _, err := newHook(nil).boundsParent(rctx, channel, model.NewId())
		require.ErrorIs(t, err, errBoundsCheckFailed)
	})

	t.Run("a field whose object type has no parent refuses", func(t *testing.T) {
		system := &model.PropertyField{ObjectType: model.PropertyFieldObjectTypeSystem, Bounds: belowParent}

		_, _, _, err := newHook(nil).boundsParent(rctx, system, model.PropertyValueSystemTargetID)
		require.ErrorIs(t, err, errBoundsCheckFailed)
	})
}

func TestCompareByRank(t *testing.T) {
	field := &model.PropertyField{
		ID:   model.NewId(),
		Type: model.PropertyFieldTypeRank,
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{
				map[string]any{"id": "optlow", "name": "LOW", "rank": 1},
				map[string]any{"id": "optmid", "name": "MID", "rank": 2},
				map[string]any{"id": "opthigh", "name": "HIGH", "rank": 3},
				map[string]any{"id": "optnone", "name": "UNRANKED"},
			},
		},
	}
	val := func(id string) json.RawMessage { return json.RawMessage(`"` + id + `"`) }

	below, above := model.PropertyBoundsOperatorAtOrBelow, model.PropertyBoundsOperatorAtOrAbove
	for name, tc := range map[string]struct {
		op        model.PropertyBoundsOperator
		next, ref json.RawMessage
		want      error
	}{
		"below, lower passes":        {below, val("optlow"), val("optmid"), nil},
		"below, equal passes":        {below, val("optmid"), val("optmid"), nil},
		"below, higher violates":     {below, val("opthigh"), val("optmid"), errBoundsViolated},
		"above, higher passes":       {above, val("opthigh"), val("optmid"), nil},
		"above, equal passes":        {above, val("optmid"), val("optmid"), nil},
		"above, lower violates":      {above, val("optlow"), val("optmid"), errBoundsViolated},
		"unknown next option":        {below, val("gone"), val("optmid"), errBoundsCheckFailed},
		"unknown ref option":         {below, val("optmid"), val("gone"), errBoundsCheckFailed},
		"next option without a rank": {below, val("optnone"), val("optmid"), errBoundsCheckFailed},
		"ref option without a rank":  {below, val("optmid"), val("optnone"), errBoundsCheckFailed},
		"empty next":                 {below, nil, val("optmid"), errBoundsCheckFailed},
		"empty ref":                  {below, val("optmid"), nil, errBoundsCheckFailed},
		"unknown operator":           {"sideways", val("optlow"), val("opthigh"), errBoundsCheckFailed},
	} {
		t.Run(name, func(t *testing.T) {
			err := compareByRank(field, tc.op, tc.next, tc.ref)
			if tc.want == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.want)
			for _, secret := range []string{"optlow", "optmid", "opthigh", "optnone", "gone"} {
				assert.NotContains(t, err.Error(), secret)
			}
		})
	}
}

func TestCheckParentRule(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := RequestContextWithCallerID(th.Context, model.NewId())

	below := model.PropertyBoundsRule{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}
	above := model.PropertyBoundsRule{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceParent}
	opt := func(id string) json.RawMessage { return json.RawMessage(`"` + id + `"`) }

	postChannels := map[string]string{}
	resolver := func(_ request.CTX, postID string) (string, error) {
		if channelID, ok := postChannels[postID]; ok {
			return channelID, nil
		}
		return "", errors.New("no such post")
	}

	// chain is a system, channel and post field on one template, hooked up with a stub resolver.
	type chain struct {
		hook                  *BoundsHook
		system, channel, post *model.PropertyField
		channelID, postID     string
	}
	newChain := func(t *testing.T, channelBounds, postBounds model.PropertyBounds) *chain {
		_, create, _ := boundsSetup(t, th, rctx)
		c := &chain{
			system:    create(model.PropertyFieldObjectTypeSystem, nil),
			channel:   create(model.PropertyFieldObjectTypeChannel, channelBounds),
			post:      create(model.PropertyFieldObjectTypePost, postBounds),
			channelID: model.NewId(),
			postID:    model.NewId(),
		}
		postChannels[c.postID] = c.channelID
		c.hook = NewBoundsHook(th.service, func() bool { return true }, resolver, nil, nil)
		return c
	}
	// set stores a value straight through the service; no hooks are registered, so nothing validates it.
	set := func(t *testing.T, field *model.PropertyField, targetType, targetID string, value json.RawMessage) {
		t.Helper()
		_, err := th.service.UpsertPropertyValue(rctx, &model.PropertyValue{
			GroupID: field.GroupID, FieldID: field.ID, TargetType: targetType, TargetID: targetID, Value: value,
		})
		require.NoError(t, err)
	}
	setSystem := func(t *testing.T, c *chain, value json.RawMessage) {
		set(t, c.system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, value)
	}
	setChannel := func(t *testing.T, c *chain, value json.RawMessage) {
		set(t, c.channel, model.PropertyValueTargetTypeChannel, c.channelID, value)
	}
	check := func(c *chain, field *model.PropertyField, rule model.PropertyBoundsRule, targetID string, value json.RawMessage) error {
		return c.hook.checkParentRule(rctx, field, rule, &model.PropertyValue{FieldID: field.ID, TargetID: targetID, Value: value})
	}

	t.Run("channel against the system", func(t *testing.T) {
		c := newChain(t, model.PropertyBounds{below}, nil)
		setSystem(t, c, opt("optmid"))
		require.ErrorIs(t, check(c, c.channel, below, c.channelID, opt("opthigh")), errBoundsViolated)
		require.NoError(t, check(c, c.channel, below, c.channelID, opt("optmid")))
		require.NoError(t, check(c, c.channel, below, c.channelID, opt("optlow")))
	})

	t.Run("a system with no value or a cleared one sets no limit", func(t *testing.T) {
		c := newChain(t, model.PropertyBounds{below}, nil)
		require.NoError(t, check(c, c.channel, below, c.channelID, opt("opthigh")))

		setSystem(t, c, json.RawMessage(`null`))
		require.NoError(t, check(c, c.channel, below, c.channelID, opt("opthigh")))
	})

	t.Run("post against its channel", func(t *testing.T) {
		c := newChain(t, nil, model.PropertyBounds{below})
		setChannel(t, c, opt("optlow"))
		require.ErrorIs(t, check(c, c.post, below, c.postID, opt("optmid")), errBoundsViolated)
		require.NoError(t, check(c, c.post, below, c.postID, opt("optlow")))
	})

	t.Run("an empty channel falls through to the system when channels carry the same rule", func(t *testing.T) {
		c := newChain(t, model.PropertyBounds{below}, model.PropertyBounds{below})
		setSystem(t, c, opt("optmid"))
		require.ErrorIs(t, check(c, c.post, below, c.postID, opt("opthigh")), errBoundsViolated)
		require.NoError(t, check(c, c.post, below, c.postID, opt("optmid")))

		// A cleared channel row counts as empty too.
		setChannel(t, c, json.RawMessage(`""`))
		require.ErrorIs(t, check(c, c.post, below, c.postID, opt("opthigh")), errBoundsViolated)
	})

	t.Run("an empty channel ends the walk when channels don't carry the rule", func(t *testing.T) {
		c := newChain(t, nil, model.PropertyBounds{below})
		setSystem(t, c, opt("optlow"))
		require.NoError(t, check(c, c.post, below, c.postID, opt("opthigh")))
	})

	t.Run("an empty channel and an empty system set no limit", func(t *testing.T) {
		c := newChain(t, model.PropertyBounds{below}, model.PropertyBounds{below})
		require.NoError(t, check(c, c.post, below, c.postID, opt("opthigh")))
	})

	t.Run("a floor walks up only through a floor", func(t *testing.T) {
		c := newChain(t, model.PropertyBounds{below}, model.PropertyBounds{above})
		setChannel(t, c, opt("optmid"))
		require.ErrorIs(t, check(c, c.post, above, c.postID, opt("optlow")), errBoundsViolated)
		require.NoError(t, check(c, c.post, above, c.postID, opt("opthigh")))

		// The channel field carries only a ceiling, so an empty channel ends the floor's walk.
		setChannel(t, c, json.RawMessage(`null`))
		setSystem(t, c, opt("opthigh"))
		require.NoError(t, check(c, c.post, above, c.postID, opt("optlow")))
	})

	t.Run("an empty new value passes without a lookup", func(t *testing.T) {
		c := newChain(t, nil, model.PropertyBounds{below})
		c.hook.postChannelResolver = nil
		require.NoError(t, check(c, c.post, below, c.postID, json.RawMessage(`null`)))
	})

	t.Run("broken data refuses", func(t *testing.T) {
		t.Run("a second matching field above an empty channel", func(t *testing.T) {
			_, create, createDirect := boundsSetup(t, th, rctx)
			create(model.PropertyFieldObjectTypeSystem, nil)
			create(model.PropertyFieldObjectTypeChannel, model.PropertyBounds{below})
			post := create(model.PropertyFieldObjectTypePost, model.PropertyBounds{below})
			createDirect(model.PropertyFieldObjectTypeSystem)
			channelID, postID := model.NewId(), model.NewId()
			postChannels[postID] = channelID
			hook := NewBoundsHook(th.service, func() bool { return true }, resolver, nil, nil)

			err := hook.checkParentRule(rctx, post, below, &model.PropertyValue{FieldID: post.ID, TargetID: postID, Value: opt("optlow")})
			require.ErrorIs(t, err, errBoundsCheckFailed)
		})

		t.Run("a parent value naming an option the template lacks", func(t *testing.T) {
			c := newChain(t, model.PropertyBounds{below}, nil)
			setSystem(t, c, opt("gone"))
			require.ErrorIs(t, check(c, c.channel, below, c.channelID, opt("optlow")), errBoundsCheckFailed)
		})

		t.Run("a post whose channel can't be found", func(t *testing.T) {
			c := newChain(t, nil, model.PropertyBounds{below})
			require.ErrorIs(t, check(c, c.post, below, model.NewId(), opt("optlow")), errBoundsCheckFailed)
		})
	})
}

// injectingHook writes a value straight to the store inside a pre-hook of a write to field,
// standing in for a concurrent writer that lands between a check and the write it judged.
type injectingHook struct {
	BasePropertyHook
	field  *model.PropertyField
	inject func()
}

func (h *injectingHook) run(v *model.PropertyValue) {
	if h.inject != nil && v.FieldID == h.field.ID {
		h.inject()
	}
}

func (h *injectingHook) PreCreatePropertyValue(_ request.CTX, v *model.PropertyValue) (*model.PropertyValue, error) {
	h.run(v)
	return v, nil
}

func (h *injectingHook) PreUpsertPropertyValue(_ request.CTX, v *model.PropertyValue) (*model.PropertyValue, error) {
	h.run(v)
	return v, nil
}

func requireAppErrorID(t *testing.T, err error, id string, status int) {
	t.Helper()
	var appErr *model.AppError
	require.True(t, errors.As(err, &appErr), "got %v", err)
	assert.Equal(t, id, appErr.Id)
	assert.Equal(t, status, appErr.StatusCode)
}

func TestSamePropertyValue(t *testing.T) {
	cases := map[string]struct {
		a, b string
		want bool
	}{
		"identical":                 {`"a"`, `"a"`, true},
		"different":                 {`"a"`, `"b"`, false},
		"spacing differs":           {`["a","b"]`, `["a", "b"]`, true},
		"array order doesn't count": {`["a","b"]`, `["b","a"]`, true},
		"a duplicate counts":        {`["a","a"]`, `["a"]`, false},
		"duplicates count each":     {`["a","a","b"]`, `["a","b","b"]`, false},
		"a longer array":            {`["a","b"]`, `["a","b","c"]`, false},
		"an array against a scalar": {`["a"]`, `"a"`, false},
		"two empty values":          {`null`, `[]`, true},
		"empty against a value":     {`""`, `"a"`, false},
		"absent against null":       {``, `null`, true},
		"a value against none":      {`"a"`, ``, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, samePropertyValue(json.RawMessage(tc.a), json.RawMessage(tc.b)))
		})
	}
}

func TestEnforceMutability(t *testing.T) {
	th := Setup(t)
	rctx := th.Context
	groupID, create, createDirect := boundsSetup(t, th, rctx)
	systemField := create(model.PropertyFieldObjectTypeSystem, nil)
	parentRuleField := create(model.PropertyFieldObjectTypeChannel, model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}})
	noRuleField := createDirect(model.PropertyFieldObjectTypeChannel)
	requiredOn := true
	hook := NewBoundsHook(th.service, func() bool { return true }, nil, nil, func() bool { return requiredOn })
	th.service.AddHook(hook)
	// Registered after the bounds hook, so it sees what the hook recorded.
	recorder := &recordingHook{}
	th.service.AddHook(recorder)
	injector := &injectingHook{}
	th.service.AddHook(injector)

	newField := func(fieldType model.PropertyFieldType, mutability model.PropertyFieldMutability, bounds model.PropertyBounds) *model.PropertyField {
		return th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    groupID,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       fieldType,
			Name:       "f " + model.NewId(),
			Mutability: mutability,
			Bounds:     bounds,
		})
	}
	writeOnce := func() *model.PropertyField {
		return newField(model.PropertyFieldTypeText, model.PropertyFieldMutabilityWriteOnce, nil)
	}
	value := func(f *model.PropertyField, targetID, raw string) *model.PropertyValue {
		return &model.PropertyValue{GroupID: groupID, FieldID: f.ID, TargetID: targetID, TargetType: model.PropertyValueTargetTypeChannel, Value: json.RawMessage(raw)}
	}
	// seed writes straight to the store, past the hooks.
	seed := func(f *model.PropertyField, targetID, raw string) *model.PropertyValue {
		created, err := th.dbStore.PropertyValue().Create(value(f, targetID, raw))
		require.NoError(t, err)
		return created
	}
	stored := func(f *model.PropertyField, targetID string) string {
		vals, err := th.dbStore.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{GroupID: groupID, FieldID: f.ID, TargetIDs: []string{targetID}, PerPage: 10})
		require.NoError(t, err)
		if len(vals) == 0 {
			return ""
		}
		return string(vals[0].Value)
	}
	const writeOnceID = "app.property_value.write_once.app_error"
	const setOnCreateID = "app.property_value.set_on_create_channel.app_error"

	t.Run("write-once takes a first write and refuses a change", func(t *testing.T) {
		f, target := writeOnce(), model.NewId()

		_, err := th.service.UpsertPropertyValue(rctx, value(f, target, `"a"`))
		require.NoError(t, err)

		_, err = th.service.UpsertPropertyValue(rctx, value(f, target, `"b"`))
		requireAppErrorID(t, err, writeOnceID, http.StatusForbidden)
		assert.Equal(t, `"a"`, stored(f, target))

		_, err = th.service.UpsertPropertyValue(rctx, value(f, target, `"a"`))
		require.NoError(t, err)

		_, err = th.service.UpsertPropertyValue(rctx, value(f, target, `null`))
		requireAppErrorID(t, err, writeOnceID, http.StatusForbidden)
		assert.Equal(t, `"a"`, stored(f, target))
	})

	t.Run("write-once accepts the stored value with different spacing", func(t *testing.T) {
		f := newField(model.PropertyFieldTypeMultiuser, model.PropertyFieldMutabilityWriteOnce, nil)
		target, a, b := model.NewId(), model.NewId(), model.NewId()

		_, err := th.service.UpsertPropertyValue(rctx, value(f, target, `["`+a+`","`+b+`"]`))
		require.NoError(t, err)
		_, err = th.service.UpsertPropertyValue(rctx, value(f, target, `[ "`+a+`" , "`+b+`" ]`))
		require.NoError(t, err)
	})

	t.Run("write-once accepts a multiselect re-saved in another order", func(t *testing.T) {
		f := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    groupID,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeMultiselect,
			Name:       "f " + model.NewId(),
			Mutability: model.PropertyFieldMutabilityWriteOnce,
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": "optA", "name": "A"},
					map[string]any{"id": "optB", "name": "B"},
				},
			},
		})
		target := model.NewId()

		_, err := th.service.UpsertPropertyValue(rctx, value(f, target, `["optA","optB"]`))
		require.NoError(t, err)
		_, err = th.service.UpsertPropertyValue(rctx, value(f, target, `["optB","optA"]`))
		require.NoError(t, err)
		_, err = th.service.UpsertPropertyValue(rctx, value(f, target, `["optA"]`))
		requireAppErrorID(t, err, writeOnceID, http.StatusForbidden)
		// The refused write left the re-saved value in place. ElementsMatch because the re-save
		// stored the new order.
		var got []string
		require.NoError(t, json.Unmarshal([]byte(stored(f, target)), &got))
		assert.ElementsMatch(t, []string{"optA", "optB"}, got)
	})

	t.Run("write-once counts a null-valued row as no value", func(t *testing.T) {
		f, target := writeOnce(), model.NewId()
		seed(f, target, `null`)

		_, err := th.service.UpsertPropertyValue(rctx, value(f, target, `"a"`))
		require.NoError(t, err)
		assert.Equal(t, `"a"`, stored(f, target))
	})

	t.Run("set-on-create refuses even a first write", func(t *testing.T) {
		f, target := newField(model.PropertyFieldTypeText, model.PropertyFieldMutabilitySetOnCreate, nil), model.NewId()

		_, err := th.service.UpsertPropertyValue(rctx, value(f, target, `"a"`))
		requireAppErrorID(t, err, setOnCreateID, http.StatusForbidden)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, f.Name, appErr.SystemMessage(func(_ string, args ...any) string {
			name, _ := args[0].(map[string]any)["FieldName"].(string)
			return name
		}))
		assert.Equal(t, "", stored(f, target))
	})

	t.Run("set-on-create names the field by its display name", func(t *testing.T) {
		f := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    groupID,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "f " + model.NewId(),
			Mutability: model.PropertyFieldMutabilitySetOnCreate,
			Attrs:      model.StringInterface{model.PropertyFieldAttrDisplayName: " Program "},
		})

		_, err := th.service.UpsertPropertyValue(rctx, value(f, model.NewId(), `"a"`))
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "Program", appErr.SystemMessage(func(_ string, args ...any) string {
			name, _ := args[0].(map[string]any)["FieldName"].(string)
			return name
		}))
	})

	t.Run("set-on-create follows the write marker on the value's own target", func(t *testing.T) {
		setOnCreate := func(required bool) *model.PropertyField {
			f := newField(model.PropertyFieldTypeText, model.PropertyFieldMutabilitySetOnCreate, nil)
			if required {
				f.Attrs = model.StringInterface{model.PropertyFieldAttrRequired: true}
				_, err := th.dbStore.PropertyField().Update(groupID, []*model.PropertyField{f}, nil)
				require.NoError(t, err)
			}
			return f
		}

		cases := map[string]struct {
			kind       WriteKind
			required   bool
			requiredOn bool
			otherObj   bool   // the marker names another object
			seed       string // the stored value, "" for none
			write      string
			allowed    bool
		}{
			"create sets a first value":                       {kind: WriteCreate, write: `"a"`, allowed: true},
			"create on another object is a standard write":    {kind: WriteCreate, otherObj: true, write: `"a"`},
			"create can't change a set value":                 {kind: WriteCreate, seed: `"a"`, write: `"b"`},
			"create can't clear a set value":                  {kind: WriteCreate, seed: `"a"`, write: `null`},
			"create re-sending the set value passes":          {kind: WriteCreate, seed: `"a"`, write: `"a"`, allowed: true},
			"fill_missing fills a required field's value":     {kind: WriteFillMissing, required: true, requiredOn: true, write: `"a"`, allowed: true},
			"fill_missing fills a null row":                   {kind: WriteFillMissing, required: true, requiredOn: true, seed: `null`, write: `"a"`, allowed: true},
			"fill_missing fills a whitespace-only row":        {kind: WriteFillMissing, required: true, requiredOn: true, seed: `"  "`, write: `"a"`, allowed: true},
			"create fills a whitespace-only row":              {kind: WriteCreate, seed: `"  "`, write: `"a"`, allowed: true},
			"fill_missing can't change a set value":           {kind: WriteFillMissing, required: true, requiredOn: true, seed: `"a"`, write: `"b"`},
			"fill_missing can't clear a set value":            {kind: WriteFillMissing, required: true, requiredOn: true, seed: `"a"`, write: `null`},
			"fill_missing can't fill an optional field":       {kind: WriteFillMissing, requiredOn: true, write: `"a"`},
			"fill_missing can't fill with required attrs off": {kind: WriteFillMissing, required: true, write: `"a"`},
			"fill_missing on another object is standard":      {kind: WriteFillMissing, required: true, requiredOn: true, otherObj: true, write: `"a"`},
			"an unknown kind is a standard write":             {kind: "restore", write: `"a"`},
			"a standard write re-saving the value passes":     {kind: WriteStandard, seed: `"a"`, write: `"a"`, allowed: true},
		}
		for name, tc := range cases {
			t.Run(name, func(t *testing.T) {
				requiredOn = tc.requiredOn
				t.Cleanup(func() { requiredOn = true })
				f, target := setOnCreate(tc.required), model.NewId()
				if tc.seed != "" {
					seed(f, target, tc.seed)
				}
				objectID := target
				if tc.otherObj {
					objectID = model.NewId()
				}

				_, err := th.service.UpsertPropertyValue(WithWriteMarker(rctx, WriteMarker{Kind: tc.kind, ObjectID: objectID}), value(f, target, tc.write))
				if tc.allowed {
					require.NoError(t, err)
					assert.JSONEq(t, tc.write, stored(f, target))
					return
				}
				requireAppErrorID(t, err, setOnCreateID, http.StatusForbidden)
				assert.Equal(t, tc.seed, stored(f, target))
			})
		}
	})

	t.Run("a create marker doesn't unlock write-once or skip bounds", func(t *testing.T) {
		target := model.NewId()
		create := WithWriteMarker(rctx, WriteMarker{Kind: WriteCreate, ObjectID: target})

		once := writeOnce()
		seed(once, target, `"a"`)
		_, err := th.service.UpsertPropertyValue(create, value(once, target, `"b"`))
		requireAppErrorID(t, err, writeOnceID, http.StatusForbidden)

		// The ceiling: the server's level is LOW.
		_, err = th.dbStore.PropertyValue().Create(&model.PropertyValue{GroupID: groupID, FieldID: systemField.ID, TargetType: model.PropertyValueTargetTypeSystem, TargetID: model.PropertyValueSystemTargetID, Value: json.RawMessage(`"optlow"`)})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, th.dbStore.PropertyValue().DeleteForField(groupID, systemField.ID)) })
		capped := *parentRuleField
		capped.Mutability = model.PropertyFieldMutabilitySetOnCreate
		_, err = th.dbStore.PropertyField().Update(groupID, []*model.PropertyField{&capped}, nil)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, restoreErr := th.dbStore.PropertyField().Update(groupID, []*model.PropertyField{parentRuleField}, nil)
			require.NoError(t, restoreErr)
		})
		_, err = th.service.UpsertPropertyValue(create, value(&capped, target, `"opthigh"`))
		requireAppErrorID(t, err, "app.property_value.bounds_violated.app_error", http.StatusForbidden)
		assert.Equal(t, "", stored(&capped, target))
	})

	t.Run("an update that soft-deletes a set write-once value is refused", func(t *testing.T) {
		f, target := writeOnce(), model.NewId()
		row := seed(f, target, `"a"`)

		upd := *row
		upd.DeleteAt = model.GetMillis()
		_, err := th.service.UpdatePropertyValue(rctx, groupID, &upd)
		requireAppErrorID(t, err, writeOnceID, http.StatusForbidden)
		assert.Equal(t, `"a"`, stored(f, target))
	})

	t.Run("one refused value refuses the whole batch", func(t *testing.T) {
		f, free, locked := writeOnce(), model.NewId(), model.NewId()
		seed(f, locked, `"a"`)

		_, err := th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{value(f, free, `"x"`), value(f, locked, `"b"`)})
		requireAppErrorID(t, err, writeOnceID, http.StatusForbidden)
		assert.Equal(t, "", stored(f, free))
		assert.Equal(t, `"a"`, stored(f, locked))
	})

	t.Run("a batch naming one governed field and target twice is refused", func(t *testing.T) {
		f, target := writeOnce(), model.NewId()

		_, err := th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{value(f, target, `"a"`), value(f, target, `"b"`)})
		require.ErrorIs(t, err, ErrInvalidValue)
		assert.Equal(t, "", stored(f, target))
	})

	t.Run("fields that don't compare with the stored value record nothing", func(t *testing.T) {
		for name, f := range map[string]*model.PropertyField{"no rule": noRuleField, "parent rule": parentRuleField} {
			t.Run(name, func(t *testing.T) {
				target := model.NewId()
				seed(f, target, `"optlow"`)
				var recorded = -1
				recorder.record = func(c *valueWriteConditions) { recorded = len(c.read) }
				t.Cleanup(func() { recorder.record = nil })

				_, err := th.service.UpsertPropertyValue(rctx, value(f, target, `"optmid"`))
				require.NoError(t, err)
				assert.Equal(t, 0, recorded)
				assert.Equal(t, `"optmid"`, stored(f, target))
			})
		}
	})

	t.Run("a write with no record on the request is refused", func(t *testing.T) {
		f, target := writeOnce(), model.NewId()

		_, err := hook.PreUpsertPropertyValues(rctx, []*model.PropertyValue{value(f, target, `"a"`)})
		require.Error(t, err)
		assert.Equal(t, "", stored(f, target))
	})

	t.Run("a writer landing between the check and the write is refused", func(t *testing.T) {
		t.Cleanup(func() { injector.inject = nil })

		t.Run("upsert", func(t *testing.T) {
			f, target := writeOnce(), model.NewId()
			injector.field = f
			injector.inject = func() {
				_, err := th.dbStore.PropertyValue().Upsert([]*model.PropertyValue{value(f, target, `"b"`)})
				require.NoError(t, err)
			}

			_, err := th.service.UpsertPropertyValue(rctx, value(f, target, `"a"`))
			requireWriteConflict(t, err)
			assert.Equal(t, `"b"`, stored(f, target))
		})

		t.Run("create", func(t *testing.T) {
			f, target := writeOnce(), model.NewId()
			injector.field = f
			injector.inject = func() {
				_, err := th.dbStore.PropertyValue().Upsert([]*model.PropertyValue{value(f, target, `"b"`)})
				require.NoError(t, err)
			}

			_, err := th.service.CreatePropertyValue(rctx, value(f, target, `"a"`))
			requireWriteConflict(t, err)
			assert.Equal(t, `"b"`, stored(f, target))
		})
	})

	t.Run("of two simultaneous first writes exactly one wins", func(t *testing.T) {
		f := writeOnce()
		for range 20 {
			target := model.NewId()
			var wg sync.WaitGroup
			errs := make([]error, 2)
			for i, raw := range []string{`"a"`, `"b"`} {
				wg.Go(func() {
					_, errs[i] = th.service.UpsertPropertyValue(rctx, value(f, target, raw))
				})
			}
			wg.Wait()

			winner := 0
			if errs[0] != nil {
				winner = 1
			}
			require.NoError(t, errs[winner])
			var appErr *model.AppError
			require.True(t, errors.As(errs[1-winner], &appErr), "got %v", errs[1-winner])
			assert.Contains(t, []string{"app.property_value.write_conflict.app_error", writeOnceID}, appErr.Id)
			assert.Equal(t, []string{`"a"`, `"b"`}[winner], stored(f, target))
		}
	})
}

func TestEnforceSelfRules(t *testing.T) {
	th := Setup(t)
	rctx := th.Context
	groupID, create, _ := boundsSetup(t, th, rctx)
	create(model.PropertyFieldObjectTypeSystem, nil)
	raiseOnly := create(model.PropertyFieldObjectTypeChannel, model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceSelf}})
	lowerOnly := create(model.PropertyFieldObjectTypeChannel, model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceSelf}})
	hook := NewBoundsHook(th.service, func() bool { return true }, nil, nil, nil)
	th.service.AddHook(hook)
	injector := &injectingHook{}
	th.service.AddHook(injector)

	value := func(f *model.PropertyField, targetID, raw string) *model.PropertyValue {
		return &model.PropertyValue{GroupID: groupID, FieldID: f.ID, TargetID: targetID, TargetType: model.PropertyValueTargetTypeChannel, Value: json.RawMessage(raw)}
	}
	opt := func(id string) string { return `"` + id + `"` }
	write := func(f *model.PropertyField, targetID, raw string) error {
		_, err := th.service.UpsertPropertyValue(rctx, value(f, targetID, raw))
		return err
	}
	stored := func(f *model.PropertyField, targetID string) string {
		vals, err := th.dbStore.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{GroupID: groupID, FieldID: f.ID, TargetIDs: []string{targetID}, PerPage: 10})
		require.NoError(t, err)
		if len(vals) == 0 {
			return ""
		}
		return string(vals[0].Value)
	}
	const violatedID = "app.property_value.bounds_violated.app_error"
	const checkFailedID = "app.property_value.bounds_check_failed.app_error"

	t.Run("raise-only", func(t *testing.T) {
		target := model.NewId()
		require.NoError(t, write(raiseOnly, target, opt("optmid")))
		require.NoError(t, write(raiseOnly, target, opt("opthigh")))

		err := write(raiseOnly, target, opt("optlow"))
		requireAppErrorID(t, err, violatedID, http.StatusForbidden)
		require.ErrorIs(t, err, errBoundsViolated)
		assert.Equal(t, opt("opthigh"), stored(raiseOnly, target))

		require.NoError(t, write(raiseOnly, target, opt("opthigh")))

		requireAppErrorID(t, write(raiseOnly, target, `null`), violatedID, http.StatusForbidden)
		assert.Equal(t, opt("opthigh"), stored(raiseOnly, target))
	})

	t.Run("lower-only", func(t *testing.T) {
		target := model.NewId()
		require.NoError(t, write(lowerOnly, target, opt("optmid")))
		require.NoError(t, write(lowerOnly, target, opt("optlow")))
		requireAppErrorID(t, write(lowerOnly, target, opt("opthigh")), violatedID, http.StatusForbidden)
		assert.Equal(t, opt("optlow"), stored(lowerOnly, target))
		require.NoError(t, write(lowerOnly, target, opt("optlow")))
	})

	t.Run("a clear with nothing stored is free", func(t *testing.T) {
		target := model.NewId()
		require.NoError(t, write(raiseOnly, target, `null`))
	})

	t.Run("a null-valued row counts as nothing stored", func(t *testing.T) {
		target := model.NewId()
		_, err := th.dbStore.PropertyValue().Create(value(raiseOnly, target, `null`))
		require.NoError(t, err)

		require.NoError(t, write(raiseOnly, target, opt("optlow")))
		assert.Equal(t, opt("optlow"), stored(raiseOnly, target))
	})

	t.Run("a soft delete of a set value is a clear and is refused", func(t *testing.T) {
		target := model.NewId()
		row, err := th.dbStore.PropertyValue().Create(value(raiseOnly, target, opt("optmid")))
		require.NoError(t, err)

		upd := *row
		upd.DeleteAt = model.GetMillis()
		_, err = th.service.UpdatePropertyValue(rctx, groupID, &upd)
		requireAppErrorID(t, err, violatedID, http.StatusForbidden)
		assert.Equal(t, opt("optmid"), stored(raiseOnly, target))
	})

	t.Run("a stored option the template no longer has refuses the write", func(t *testing.T) {
		target := model.NewId()
		_, err := th.dbStore.PropertyValue().Upsert([]*model.PropertyValue{value(raiseOnly, target, opt("gone"))})
		require.NoError(t, err)

		requireAppErrorID(t, write(raiseOnly, target, opt("opthigh")), checkFailedID, http.StatusConflict)
		assert.Equal(t, opt("gone"), stored(raiseOnly, target))
	})

	t.Run("an unknown reference refuses the write", func(t *testing.T) {
		f := *raiseOnly
		f.Bounds = model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: "sibling"}}
		wctx, _ := withValueWriteConditions(rctx)

		err := hook.enforceBounds(wctx, []*model.PropertyValue{value(&f, model.NewId(), opt("optlow"))}, map[string]*model.PropertyField{f.ID: &f})
		require.ErrorIs(t, err, errBoundsCheckFailed)
	})

	t.Run("a refusal never reveals a limit", func(t *testing.T) {
		target := model.NewId()
		require.NoError(t, write(raiseOnly, target, opt("opthigh")))
		err := write(raiseOnly, target, opt("optlow"))
		var appErr *model.AppError
		require.True(t, errors.As(err, &appErr))
		for _, secret := range []string{"optlow", "optmid", "opthigh"} {
			assert.NotContains(t, appErr.Message, secret)
			assert.NotContains(t, appErr.DetailedError, secret)
			assert.NotContains(t, appErr.Error(), secret)
		}
	})

	t.Run("a raise landing between the check and the write is refused", func(t *testing.T) {
		t.Cleanup(func() { injector.inject = nil })
		target := model.NewId()
		require.NoError(t, write(raiseOnly, target, opt("optlow")))
		injector.field = raiseOnly
		injector.inject = func() {
			_, err := th.dbStore.PropertyValue().Upsert([]*model.PropertyValue{value(raiseOnly, target, opt("opthigh"))})
			require.NoError(t, err)
		}

		requireWriteConflict(t, write(raiseOnly, target, opt("optmid")))
		assert.Equal(t, opt("opthigh"), stored(raiseOnly, target))
	})
}

func TestEnforceParentRules(t *testing.T) {
	th := Setup(t)
	rctx := th.Context
	groupID, create, _ := boundsSetup(t, th, rctx)
	below := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}}
	above := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceParent}}
	system := create(model.PropertyFieldObjectTypeSystem, nil)
	channelField := create(model.PropertyFieldObjectTypeChannel, below)
	userField := create(model.PropertyFieldObjectTypeUser, above)
	postField := create(model.PropertyFieldObjectTypePost, below)

	postChannels := map[string]string{}
	resolver := func(_ request.CTX, postID string) (string, error) {
		if channelID, ok := postChannels[postID]; ok {
			return channelID, nil
		}
		return "", errors.New("no such post")
	}
	th.service.AddHook(NewBoundsHook(th.service, func() bool { return true }, resolver, nil, nil))
	// Registered after the bounds hook, so it sees what the hook recorded.
	recorder := &recordingHook{}
	th.service.AddHook(recorder)

	opt := func(id string) string { return `"` + id + `"` }
	// seed writes straight to the store, past the hooks.
	seed := func(f *model.PropertyField, targetType, targetID, raw string) {
		_, err := th.dbStore.PropertyValue().Upsert([]*model.PropertyValue{{GroupID: groupID, FieldID: f.ID, TargetType: targetType, TargetID: targetID, Value: json.RawMessage(raw)}})
		require.NoError(t, err)
	}
	// setSystem replaces the one system value every subtest shares; `null` is no value.
	setSystem := func(raw string) {
		seed(system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, raw)
	}
	write := func(f *model.PropertyField, targetType, targetID, raw string) error {
		_, err := th.service.UpsertPropertyValue(rctx, &model.PropertyValue{GroupID: groupID, FieldID: f.ID, TargetType: targetType, TargetID: targetID, Value: json.RawMessage(raw)})
		return err
	}
	newPost := func(channelID string) string {
		postID := model.NewId()
		postChannels[postID] = channelID
		return postID
	}
	const violatedID = "app.property_value.bounds_violated.app_error"
	const checkFailedID = "app.property_value.bounds_check_failed.app_error"

	t.Run("a channel is held at or below the system", func(t *testing.T) {
		setSystem(opt("optmid"))
		target := model.NewId()
		err := write(channelField, model.PropertyValueTargetTypeChannel, target, opt("opthigh"))
		requireAppErrorID(t, err, violatedID, http.StatusForbidden)
		require.ErrorIs(t, err, errBoundsViolated)
		require.NoError(t, write(channelField, model.PropertyValueTargetTypeChannel, target, opt("optmid")))
		require.NoError(t, write(channelField, model.PropertyValueTargetTypeChannel, target, opt("optlow")))
	})

	t.Run("a system with no value sets no limit", func(t *testing.T) {
		setSystem(`null`)
		require.NoError(t, write(channelField, model.PropertyValueTargetTypeChannel, model.NewId(), opt("opthigh")))
	})

	t.Run("a user is held at or above the system", func(t *testing.T) {
		setSystem(opt("optmid"))
		target := model.NewId()
		requireAppErrorID(t, write(userField, model.PropertyValueTargetTypeUser, target, opt("optlow")), violatedID, http.StatusForbidden)
		require.NoError(t, write(userField, model.PropertyValueTargetTypeUser, target, opt("opthigh")))
	})

	t.Run("a post is held to its channel, and clearing needs no lookup", func(t *testing.T) {
		setSystem(`null`)
		channelID := model.NewId()
		seed(channelField, model.PropertyValueTargetTypeChannel, channelID, opt("optlow"))
		postID := newPost(channelID)
		requireAppErrorID(t, write(postField, model.PropertyValueTargetTypePost, postID, opt("optmid")), violatedID, http.StatusForbidden)
		require.NoError(t, write(postField, model.PropertyValueTargetTypePost, postID, opt("optlow")))

		// No entry for postID in the resolver: a lookup would refuse.
		require.NoError(t, write(postField, model.PropertyValueTargetTypePost, model.NewId(), `null`))
	})

	t.Run("a channel with no value passes the post up to the system", func(t *testing.T) {
		setSystem(opt("optmid"))
		postID := newPost(model.NewId())
		requireAppErrorID(t, write(postField, model.PropertyValueTargetTypePost, postID, opt("opthigh")), violatedID, http.StatusForbidden)
		require.NoError(t, write(postField, model.PropertyValueTargetTypePost, postID, opt("optmid")))
	})

	t.Run("a post whose channel can't be found is refused", func(t *testing.T) {
		setSystem(opt("optmid"))
		err := write(postField, model.PropertyValueTargetTypePost, model.NewId(), opt("optlow"))
		requireAppErrorID(t, err, checkFailedID, http.StatusConflict)
		require.ErrorIs(t, err, errBoundsCheckFailed)
	})

	t.Run("a refusal never reveals the parent's value", func(t *testing.T) {
		setSystem(opt("optmid"))
		err := write(channelField, model.PropertyValueTargetTypeChannel, model.NewId(), opt("opthigh"))
		var appErr *model.AppError
		require.True(t, errors.As(err, &appErr))
		for _, secret := range []string{"optlow", "optmid", "opthigh"} {
			assert.NotContains(t, appErr.Message, secret)
			assert.NotContains(t, appErr.DetailedError, secret)
			assert.NotContains(t, appErr.Error(), secret)
		}
	})

	t.Run("a batch writing a channel and the system together is refused", func(t *testing.T) {
		// Its own group, so no other subtest's values limit the writes accepted at the end.
		gid, createIn, _ := boundsSetup(t, th, rctx)
		sys := createIn(model.PropertyFieldObjectTypeSystem, nil)
		ch := createIn(model.PropertyFieldObjectTypeChannel, below)
		unruled := createIn(model.PropertyFieldObjectTypeChannel, nil)
		channelID := model.NewId()
		sysValue := func(raw string) *model.PropertyValue {
			return &model.PropertyValue{GroupID: gid, FieldID: sys.ID, TargetType: model.PropertyValueTargetTypeSystem, TargetID: model.PropertyValueSystemTargetID, Value: json.RawMessage(raw)}
		}
		chValue := func(f *model.PropertyField, raw string) *model.PropertyValue {
			return &model.PropertyValue{GroupID: gid, FieldID: f.ID, TargetType: model.PropertyValueTargetTypeChannel, TargetID: channelID, Value: json.RawMessage(raw)}
		}
		storedCount := func() int {
			vals, err := th.dbStore.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{GroupID: gid, PerPage: 10})
			require.NoError(t, err)
			return len(vals)
		}

		// Each check reads the other's stored value, so High->Low and Low->High would both pass.
		_, err := th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{chValue(ch, opt("opthigh")), sysValue(opt("optlow"))})
		require.ErrorIs(t, err, ErrInvalidValue)
		_, err = th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{chValue(ch, `null`), sysValue(`null`)})
		require.ErrorIs(t, err, ErrInvalidValue, "a clear counts as a write")
		assert.Equal(t, 0, storedCount())

		_, err = th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{chValue(unruled, opt("opthigh")), sysValue(opt("optlow"))})
		require.NoError(t, err, "a channel field with no parent rule can go with the system")

		_, err = th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{chValue(ch, opt("optlow"))})
		require.NoError(t, err)
		_, err = th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{sysValue(opt("optmid"))})
		require.NoError(t, err)
	})
}

func TestBoundsHookValidateValueWrite(t *testing.T) {
	th := Setup(t)
	rctx := th.Context
	groupID, create, _ := boundsSetup(t, th, rctx)
	system := create(model.PropertyFieldObjectTypeSystem, nil)
	raiseOnly := create(model.PropertyFieldObjectTypeChannel, model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceSelf}})
	belowParent := create(model.PropertyFieldObjectTypeChannel, model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}})
	writeOnce := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:    groupID,
		ObjectType: model.PropertyFieldObjectTypeChannel,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Type:       model.PropertyFieldTypeText,
		Name:       "f " + model.NewId(),
		Mutability: model.PropertyFieldMutabilityWriteOnce,
	})

	var events []ValueAuditEvent
	audit := NewPropertyValueAuditHook()
	audit.RegisterGroup(groupID, func(_ request.CTX, e ValueAuditEvent) { events = append(events, e) })
	th.service.AddHook(NewBoundsHook(th.service, func() bool { return true }, nil, audit, nil))

	opt := func(id string) string { return `"` + id + `"` }
	// seed writes straight to the store, past the hooks.
	seed := func(f *model.PropertyField, targetType, targetID, raw string) {
		_, err := th.dbStore.PropertyValue().Upsert([]*model.PropertyValue{{GroupID: groupID, FieldID: f.ID, TargetType: targetType, TargetID: targetID, Value: json.RawMessage(raw)}})
		require.NoError(t, err)
	}
	stored := func(f *model.PropertyField, targetID string) string {
		vals, err := th.dbStore.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{GroupID: groupID, FieldID: f.ID, TargetIDs: []string{targetID}, PerPage: 10})
		require.NoError(t, err)
		if len(vals) == 0 {
			return ""
		}
		return string(vals[0].Value)
	}
	seed(system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, opt("optmid"))

	for _, tc := range []struct {
		name   string
		field  *model.PropertyField
		stored string // "" seeds nothing
		write  string
		wantID string // "" means the write passes
	}{
		{"write-once refuses a change", writeOnce, `"a"`, `"b"`, "app.property_value.write_once.app_error"},
		{"a self rule refuses a lower value", raiseOnly, opt("opthigh"), opt("optlow"), "app.property_value.bounds_violated.app_error"},
		{"a parent rule refuses a value above the parent's", belowParent, "", opt("opthigh"), "app.property_value.bounds_violated.app_error"},
		{"a write within every rule passes", belowParent, "", opt("optmid"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events = nil
			target := model.NewId()
			if tc.stored != "" {
				seed(tc.field, model.PropertyValueTargetTypeChannel, target, tc.stored)
			}

			err := th.service.ValidatePropertyValueWrite(rctx, []*model.PropertyValue{{GroupID: groupID, FieldID: tc.field.ID, TargetType: model.PropertyValueTargetTypeChannel, TargetID: target, Value: json.RawMessage(tc.write)}})
			if tc.wantID == "" {
				require.NoError(t, err)
			} else {
				requireAppErrorID(t, err, tc.wantID, http.StatusForbidden)
			}
			assert.Equal(t, tc.stored, stored(tc.field, target), "a check-only pass writes nothing")
			assert.Empty(t, events, "a check-only pass audits nothing")
		})
	}

	t.Run("without Enterprise Advanced it passes what the write would let through", func(t *testing.T) {
		prev := th.service.licenseProvider
		th.service.licenseProvider = func() *model.License { return nil }
		t.Cleanup(func() { th.service.licenseProvider = prev })
		events = nil
		target := model.NewId()
		seed(writeOnce, model.PropertyValueTargetTypeChannel, target, `"a"`)

		require.NoError(t, th.service.ValidatePropertyValueWrite(rctx, []*model.PropertyValue{{GroupID: groupID, FieldID: writeOnce.ID, TargetType: model.PropertyValueTargetTypeChannel, TargetID: target, Value: json.RawMessage(`"b"`)}}))
		assert.Empty(t, events)
	})
}

func TestClearRefusal(t *testing.T) {
	self := model.PropertyBoundsRule{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceSelf}
	parent := model.PropertyBoundsRule{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}
	cases := map[string]struct {
		objectType string
		mutability model.PropertyFieldMutability
		bounds     model.PropertyBounds
		wantID     string
	}{
		"nothing":               {},
		"mutable":               {mutability: model.PropertyFieldMutabilityMutable},
		"parent rule only":      {bounds: model.PropertyBounds{parent}},
		"write-once":            {mutability: model.PropertyFieldMutabilityWriteOnce, wantID: "app.property_value.write_once.app_error"},
		"set-on-create":         {mutability: model.PropertyFieldMutabilitySetOnCreate, wantID: "app.property_value.set_on_create.app_error"},
		"unrecognised":          {mutability: "frozen", wantID: "app.property_value.mutability_unknown.app_error"},
		"unrecognised, channel": {objectType: model.PropertyFieldObjectTypeChannel, mutability: "frozen", wantID: "app.property_value.mutability_unknown.app_error"},
		"self rule":             {bounds: model.PropertyBounds{self}, wantID: "app.property_value.bounds_violated.app_error"},
		"self and parent rules": {bounds: model.PropertyBounds{parent, self}, wantID: "app.property_value.bounds_violated.app_error"},
		"write-once, self rule": {mutability: model.PropertyFieldMutabilityWriteOnce, bounds: model.PropertyBounds{self}, wantID: "app.property_value.write_once.app_error"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			field := &model.PropertyField{ID: model.NewId(), ObjectType: tc.objectType, Mutability: tc.mutability, Bounds: tc.bounds}
			_, err := clearRefusal(field)
			if err != nil {
				err = boundsRefusal(err)
			}
			// A clear is refused exactly when the write path compares with the stored value.
			assert.Equal(t, storedValueMatters(field), err != nil)
			if tc.wantID == "" {
				require.NoError(t, err)
				return
			}
			requireAppErrorID(t, err, tc.wantID, http.StatusForbidden)
		})
	}
}

// deleteInjectingHook runs inject inside the pre-hook of a delete of everything on a target, standing
// in for a first write that lands between the check and the delete.
type deleteInjectingHook struct {
	BasePropertyHook
	inject func()
}

func (h *deleteInjectingHook) PreDeletePropertyValuesForTarget(request.CTX, string, string, string) error {
	if h.inject != nil {
		h.inject()
	}
	return nil
}

func TestRefuseLockedDeletes(t *testing.T) {
	th := Setup(t)
	rctx := th.Context
	groupID, create, createDirect := boundsSetup(t, th, rctx)
	selfRule := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceSelf}}
	parentRule := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}}
	// Made before the hook is registered: it would refuse these fixtures' names.
	create(model.PropertyFieldObjectTypeSystem, nil)
	raiseOnlyUser := create(model.PropertyFieldObjectTypeUser, selfRule)
	parentOnlyUser := create(model.PropertyFieldObjectTypeUser, parentRule)
	parentOnlyChannel := create(model.PropertyFieldObjectTypeChannel, parentRule)
	mutableChannel := createDirect(model.PropertyFieldObjectTypeChannel)
	th.service.AddHook(NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, groupID))
	th.service.AddHook(NewBoundsHook(th.service, func() bool { return true }, nil, nil, nil))
	// Registered after the bounds hook, so it runs once that hook has judged the delete.
	injector := &deleteInjectingHook{}
	th.service.AddHook(injector)

	newWriteOnce := func() *model.PropertyField {
		return th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    groupID,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "f " + model.NewId(),
			Mutability: model.PropertyFieldMutabilityWriteOnce,
		})
	}
	// seed writes straight to the store, past the hooks.
	seed := func(f *model.PropertyField, targetType, targetID, raw string) *model.PropertyValue {
		created, err := th.dbStore.PropertyValue().Create(&model.PropertyValue{GroupID: groupID, FieldID: f.ID, TargetType: targetType, TargetID: targetID, Value: json.RawMessage(raw)})
		require.NoError(t, err)
		return created
	}
	stored := func(f *model.PropertyField, targetID string) string {
		vals, err := th.dbStore.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{GroupID: groupID, FieldID: f.ID, TargetIDs: []string{targetID}, PerPage: 10})
		require.NoError(t, err)
		if len(vals) == 0 {
			return ""
		}
		return string(vals[0].Value)
	}
	const writeOnceID = "app.property_value.write_once.app_error"
	const violatedID = "app.property_value.bounds_violated.app_error"
	channel, user := model.PropertyValueTargetTypeChannel, model.PropertyValueTargetTypeUser

	t.Run("a write-once row is not deleted, set or not", func(t *testing.T) {
		f, target := newWriteOnce(), model.NewId()
		set := seed(f, channel, target, `"a"`)
		requireAppErrorID(t, th.service.DeletePropertyValue(rctx, groupID, set.ID), writeOnceID, http.StatusForbidden)
		assert.Equal(t, `"a"`, stored(f, target))

		other, otherTarget := newWriteOnce(), model.NewId()
		null := seed(other, channel, otherTarget, `null`)
		requireAppErrorID(t, th.service.DeletePropertyValue(rctx, groupID, null.ID), writeOnceID, http.StatusForbidden)
		assert.Equal(t, `null`, stored(other, otherTarget))
	})

	t.Run("a row of a field with only a parent rule is deleted", func(t *testing.T) {
		target := model.NewId()
		row := seed(parentOnlyChannel, channel, target, `"optlow"`)
		require.NoError(t, th.service.DeletePropertyValue(rctx, groupID, row.ID))
		assert.Equal(t, "", stored(parentOnlyChannel, target))
	})

	t.Run("a soft-deleted row of a locked field is not deleted by ID", func(t *testing.T) {
		f, target := newWriteOnce(), model.NewId()
		row := seed(f, channel, target, `"a"`)
		require.NoError(t, th.dbStore.PropertyValue().Delete(groupID, row.ID))
		requireAppErrorID(t, th.service.DeletePropertyValue(rctx, groupID, row.ID), writeOnceID, http.StatusForbidden)

		userTarget := model.NewId()
		userRow := seed(raiseOnlyUser, user, userTarget, `"optmid"`)
		require.NoError(t, th.dbStore.PropertyValue().Delete(groupID, userRow.ID))
		requireAppErrorID(t, th.service.DeletePropertyValue(rctx, groupID, userRow.ID), violatedID, http.StatusForbidden)
	})

	t.Run("a soft-deleted row of a field that allows clears is deleted by ID", func(t *testing.T) {
		for _, f := range []*model.PropertyField{mutableChannel, parentOnlyChannel} {
			row := seed(f, channel, model.NewId(), `"optlow"`)
			require.NoError(t, th.dbStore.PropertyValue().Delete(groupID, row.ID))
			require.NoError(t, th.service.DeletePropertyValue(rctx, groupID, row.ID))
		}
	})

	t.Run("a row that is already gone is left to the store", func(t *testing.T) {
		err := th.service.DeletePropertyValue(rctx, groupID, model.NewId())
		require.Error(t, err)
		assert.True(t, store.IsErrNotFound(err), "got %v", err)
	})

	t.Run("a raise-only user's values are not cleared in bulk", func(t *testing.T) {
		target := model.NewId()
		seed(raiseOnlyUser, user, target, `"optmid"`)
		err := th.service.DeletePropertyValuesForTarget(rctx, groupID, user, target)
		requireAppErrorID(t, err, violatedID, http.StatusForbidden)
		assert.Equal(t, `"optmid"`, stored(raiseOnlyUser, target))
	})

	t.Run("a user's values under only a parent rule are cleared in bulk", func(t *testing.T) {
		target := model.NewId()
		seed(parentOnlyUser, user, target, `"optlow"`)
		require.NoError(t, th.service.DeletePropertyValuesForTarget(rctx, groupID, user, target))
		assert.Equal(t, "", stored(parentOnlyUser, target))
	})

	t.Run("a set write-once value on a channel refuses the whole bulk delete", func(t *testing.T) {
		f, target := newWriteOnce(), model.NewId()
		seed(f, channel, target, `"a"`)
		seed(mutableChannel, channel, target, `"m"`)

		err := th.service.DeletePropertyValuesForTarget(rctx, groupID, channel, target)
		requireAppErrorID(t, err, writeOnceID, http.StatusForbidden)
		assert.Equal(t, `"a"`, stored(f, target))
		assert.Equal(t, `"m"`, stored(mutableChannel, target))
	})

	t.Run("a null write-once row stays and the rest goes", func(t *testing.T) {
		f, target := newWriteOnce(), model.NewId()
		seed(f, channel, target, `null`)
		seed(mutableChannel, channel, target, `"m"`)

		require.NoError(t, th.service.DeletePropertyValuesForTarget(rctx, groupID, channel, target))
		assert.Equal(t, "", stored(mutableChannel, target))
		assert.Equal(t, `null`, stored(f, target))
	})

	t.Run("a first write landing before the delete keeps its value", func(t *testing.T) {
		f, target := newWriteOnce(), model.NewId()
		seed(mutableChannel, channel, target, `"m"`)
		injector.inject = func() { seed(f, channel, target, `"first"`) }
		t.Cleanup(func() { injector.inject = nil })

		require.NoError(t, th.service.DeletePropertyValuesForTarget(rctx, groupID, channel, target))
		assert.Equal(t, `"first"`, stored(f, target))
		assert.Equal(t, "", stored(mutableChannel, target))
	})

	t.Run("every value of a write-once field is not deleted, set or not", func(t *testing.T) {
		f := newWriteOnce()
		requireAppErrorID(t, th.service.DeletePropertyValuesForField(rctx, groupID, f.ID), writeOnceID, http.StatusForbidden)
	})

	t.Run("every value of a field with only a parent rule is deleted", func(t *testing.T) {
		target := model.NewId()
		seed(parentOnlyChannel, channel, target, `"optlow"`)
		require.NoError(t, th.service.DeletePropertyValuesForField(rctx, groupID, parentOnlyChannel.ID))
		assert.Equal(t, "", stored(parentOnlyChannel, target))
	})

	// Plugins pass "" for the group. A group that doesn't resolve is refused, so a delete can't skip
	// the checks by leaving it out.
	t.Run("a delete naming no group is refused and the rows stay", func(t *testing.T) {
		f, target := newWriteOnce(), model.NewId()
		set := seed(f, channel, target, `"a"`)
		row := seed(parentOnlyChannel, channel, target, `"optlow"`)

		require.Error(t, th.service.DeletePropertyValue(rctx, "", set.ID))
		require.Error(t, th.service.DeletePropertyValue(rctx, "", row.ID))
		assert.Equal(t, `"a"`, stored(f, target))
		assert.Equal(t, `"optlow"`, stored(parentOnlyChannel, target))
	})

	t.Run("a bulk delete naming no group is refused and the rows stay", func(t *testing.T) {
		target := model.NewId()
		seed(raiseOnlyUser, user, target, `"optmid"`)
		require.Error(t, th.service.DeletePropertyValuesForTarget(rctx, "", user, target))
		assert.Equal(t, `"optmid"`, stored(raiseOnlyUser, target))

		f, channelTarget := newWriteOnce(), model.NewId()
		seed(f, channel, channelTarget, `null`)
		seed(mutableChannel, channel, channelTarget, `"m"`)
		require.Error(t, th.service.DeletePropertyValuesForTarget(rctx, "", channel, channelTarget))
		assert.Equal(t, `null`, stored(f, channelTarget))
		assert.Equal(t, `"m"`, stored(mutableChannel, channelTarget))
	})

	t.Run("deleting every value of a field naming no group is refused and the rows stay", func(t *testing.T) {
		require.Error(t, th.service.DeletePropertyValuesForField(rctx, "", newWriteOnce().ID))

		target := model.NewId()
		seed(parentOnlyChannel, channel, target, `"optlow"`)
		require.Error(t, th.service.DeletePropertyValuesForField(rctx, "", parentOnlyChannel.ID))
		assert.Equal(t, `"optlow"`, stored(parentOnlyChannel, target))
	})
}

func TestRefuseMisaddressedUpdate(t *testing.T) {
	th := Setup(t)
	rctx := th.Context
	groupID, create, _ := boundsSetup(t, th, rctx)
	create(model.PropertyFieldObjectTypeSystem, nil)
	th.service.AddHook(NewBoundsHook(th.service, func() bool { return true }, nil, nil, nil))

	newField := func(mutability model.PropertyFieldMutability) *model.PropertyField {
		return th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    groupID,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "f " + model.NewId(),
			Mutability: mutability,
		})
	}
	// seed writes straight to the store, past the hooks.
	seed := func(f *model.PropertyField, targetID, raw string) *model.PropertyValue {
		created, err := th.dbStore.PropertyValue().Create(&model.PropertyValue{GroupID: groupID, FieldID: f.ID, TargetID: targetID, TargetType: model.PropertyValueTargetTypeChannel, Value: json.RawMessage(raw)})
		require.NoError(t, err)
		return created
	}
	stored := func(row *model.PropertyValue) string {
		vals, err := th.dbStore.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{GroupID: groupID, IDs: []string{row.ID}, PerPage: 1})
		require.NoError(t, err)
		require.Len(t, vals, 1)
		return string(vals[0].Value)
	}
	// stated is row with its field, target and value as an update states them.
	stated := func(row *model.PropertyValue, fieldID, targetID, raw string) *model.PropertyValue {
		v := *row
		v.FieldID, v.TargetID, v.Value = fieldID, targetID, json.RawMessage(raw)
		return &v
	}

	writeOnce, mutable := newField(model.PropertyFieldMutabilityWriteOnce), newField("")

	t.Run("an update stating another field is refused", func(t *testing.T) {
		targetA := model.NewId()
		w := seed(writeOnce, targetA, `"locked"`)

		_, err := th.service.UpdatePropertyValue(rctx, groupID, stated(w, mutable.ID, targetA, `"changed"`))
		require.ErrorIs(t, err, ErrInvalidValue)
		assert.Equal(t, `"locked"`, stored(w))
	})

	t.Run("an update stating another target is refused", func(t *testing.T) {
		targetA, targetB := model.NewId(), model.NewId()
		w := seed(writeOnce, targetA, `"locked"`)

		_, err := th.service.UpdatePropertyValue(rctx, groupID, stated(w, writeOnce.ID, targetB, `"changed"`))
		require.ErrorIs(t, err, ErrInvalidValue)
		assert.Equal(t, `"locked"`, stored(w))
	})

	t.Run("one misaddressed value refuses the whole batch", func(t *testing.T) {
		targetA, targetB := model.NewId(), model.NewId()
		good := seed(mutable, targetA, `"old"`)
		w := seed(writeOnce, targetB, `"locked"`)

		_, err := th.service.UpdatePropertyValues(rctx, groupID, []*model.PropertyValue{
			stated(good, mutable.ID, targetA, `"new"`),
			stated(w, mutable.ID, targetB, `"changed"`),
		})
		require.ErrorIs(t, err, ErrInvalidValue)
		assert.Equal(t, `"old"`, stored(good))
		assert.Equal(t, `"locked"`, stored(w))
	})

	t.Run("a correctly addressed update is allowed", func(t *testing.T) {
		targetA := model.NewId()
		m := seed(mutable, targetA, `"old"`)

		_, err := th.service.UpdatePropertyValue(rctx, groupID, stated(m, mutable.ID, targetA, `"new"`))
		require.NoError(t, err)
		assert.Equal(t, `"new"`, stored(m))
	})

	otherGroupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV3).ID
	inGroup := func(v *model.PropertyValue, group string) *model.PropertyValue {
		v.GroupID = group
		return v
	}

	t.Run("an update stating another group is refused", func(t *testing.T) {
		targetA := model.NewId()
		w := seed(writeOnce, targetA, `"locked"`)

		_, err := th.service.UpdatePropertyValue(rctx, groupID, inGroup(stated(w, writeOnce.ID, targetA, `"changed"`), otherGroupID))
		require.ErrorIs(t, err, ErrInvalidValue)
		assert.Equal(t, `"locked"`, stored(w))
	})

	// An update naming no group, or one that doesn't resolve, is refused before any check reads a
	// field, so a plugin can't reach a row of another group by leaving the group out.
	t.Run("an update naming no group is refused and the row stays", func(t *testing.T) {
		targetA := model.NewId()
		w := seed(writeOnce, targetA, `"locked"`)

		_, err := th.service.UpdatePropertyValue(rctx, "", stated(w, writeOnce.ID, targetA, `"changed"`))
		require.Error(t, err)
		assert.Equal(t, `"locked"`, stored(w))
	})
}

func TestBoundsHookValueGate(t *testing.T) {
	th := Setup(t)
	rctx := th.Context
	hook := NewBoundsHook(th.service, func() bool { return true }, nil, nil, nil)

	// run calls every value pre-hook on one value and returns what each gave back.
	type outcome struct {
		name string
		got  *model.PropertyValue
		err  error
	}
	run := func(v *model.PropertyValue) []outcome {
		var out []outcome
		add := func(name string, got *model.PropertyValue, err error) {
			out = append(out, outcome{name, got, err})
		}
		batch := []*model.PropertyValue{v}
		got, err := hook.PreCreatePropertyValue(rctx, v)
		add("PreCreatePropertyValue", got, err)
		got, err = hook.PreUpsertPropertyValue(rctx, v)
		add("PreUpsertPropertyValue", got, err)
		got, err = hook.PreUpdatePropertyValue(rctx, v.GroupID, v)
		add("PreUpdatePropertyValue", got, err)
		var gotBatch []*model.PropertyValue
		gotBatch, err = hook.PreCreatePropertyValues(rctx, batch)
		add("PreCreatePropertyValues", first(gotBatch), err)
		gotBatch, err = hook.PreUpsertPropertyValues(rctx, batch)
		add("PreUpsertPropertyValues", first(gotBatch), err)
		gotBatch, err = hook.PreUpdatePropertyValues(rctx, v.GroupID, batch)
		add("PreUpdatePropertyValues", first(gotBatch), err)
		return out
	}

	t.Run("a group that doesn't resolve is refused", func(t *testing.T) {
		for _, groupID := range []string{"", model.NewId()} {
			v := &model.PropertyValue{ID: model.NewId(), GroupID: groupID, FieldID: model.NewId(), TargetID: model.NewId(), TargetType: model.PropertyValueTargetTypeChannel, Value: json.RawMessage(`"a"`)}
			for _, o := range run(v) {
				require.ErrorContains(t, o.err, "not found", "%s with group %q", o.name, groupID)
				assert.Nil(t, o.got, o.name)
			}
		}
	})

	t.Run("a value in a v1 or v2 group passes untouched", func(t *testing.T) {
		for _, version := range []int{model.PropertyGroupVersionV1, model.PropertyGroupVersionV2} {
			groupID := th.RegisterPropertyGroup(t, version).ID
			locked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID:    groupID,
				ObjectType: model.PropertyFieldObjectTypeChannel,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "f " + model.NewId(),
				Mutability: model.PropertyFieldMutabilityWriteOnce,
			})
			// A field ID the group doesn't hold fails the hook if it reads any field.
			for _, fieldID := range []string{locked.ID, model.NewId()} {
				v := &model.PropertyValue{ID: model.NewId(), GroupID: groupID, FieldID: fieldID, TargetID: model.NewId(), TargetType: model.PropertyValueTargetTypeChannel, Value: json.RawMessage(`"a"`)}
				for _, o := range run(v) {
					require.NoError(t, o.err, "%s in a v%d group", o.name, version)
					assert.Same(t, v, o.got, o.name)
				}
			}
		}
	})

	t.Run("a value naming a field the v3 group doesn't hold is refused", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV3).ID
		v := &model.PropertyValue{ID: model.NewId(), GroupID: groupID, FieldID: model.NewId(), TargetID: model.NewId(), TargetType: model.PropertyValueTargetTypeChannel, Value: json.RawMessage(`"a"`)}
		for _, o := range run(v) {
			require.ErrorIs(t, o.err, ErrFieldNotFound, o.name)
			assert.Nil(t, o.got, o.name)
		}
	})
}

func TestRefuseContainedValuesOutOfBounds(t *testing.T) {
	th := Setup(t)
	rctx := th.Context
	below := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}}
	above := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceParent}}
	self := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceSelf}}
	team := th.CreateTeam(t)
	const containedID = "app.property_value.bounds_contained_values.app_error"
	const containedChannelID = "app.property_value.bounds_contained_values_channel.app_error"
	const checkFailedID = "app.property_value.bounds_check_failed.app_error"
	channelType := model.PropertyValueTargetTypeChannel

	type fixture struct {
		systemField, channelField, userField, postField *model.PropertyField
		// createDirect adds a field linked to the template straight to the store, with no bounds.
		createDirect func(objectType string) *model.PropertyField
		// create adds a field through the service with the bounds passed, so one can be made after others.
		create func(objectType string, bounds model.PropertyBounds) *model.PropertyField
	}
	// setupAll gives each subtest its own group, with each field holding the bounds passed for it.
	setupAll := func(t *testing.T, channelBounds, userBounds, postBounds model.PropertyBounds) fixture {
		t.Helper()
		_, create, createDirect := boundsSetup(t, th, rctx)
		f := fixture{
			create:       create,
			systemField:  create(model.PropertyFieldObjectTypeSystem, nil),
			channelField: create(model.PropertyFieldObjectTypeChannel, channelBounds),
			userField:    create(model.PropertyFieldObjectTypeUser, userBounds),
			postField:    create(model.PropertyFieldObjectTypePost, postBounds),
			createDirect: createDirect,
		}
		// The service is shared, so take the hook back off: a later subtest would otherwise run it too.
		hooks := th.service.hooks
		th.service.AddHook(NewBoundsHook(th.service, func() bool { return true }, nil, nil, nil))
		t.Cleanup(func() { th.service.hooks = hooks })
		return f
	}
	// setup leaves the channel and user fields without rules and gives the post field postBounds.
	setup := func(t *testing.T, postBounds model.PropertyBounds) fixture {
		t.Helper()
		return setupAll(t, nil, nil, postBounds)
	}
	// seed writes straight to the store, past the hooks.
	seed := func(f *model.PropertyField, targetType, targetID, raw string) {
		t.Helper()
		_, err := th.dbStore.PropertyValue().Upsert([]*model.PropertyValue{{GroupID: f.GroupID, FieldID: f.ID, TargetType: targetType, TargetID: targetID, Value: json.RawMessage(raw)}})
		require.NoError(t, err)
	}
	// channel returns a channel holding optionID for the channel field; "" leaves it with no value.
	channel := func(f fixture, optionID string) string {
		t.Helper()
		id := th.CreateChannel(t, team.Id).Id
		if optionID != "" {
			seed(f.channelField, channelType, id, `"`+optionID+`"`)
		}
		return id
	}
	post := func(f fixture, channelID, optionID string) string {
		t.Helper()
		p, err := th.dbStore.Post().Save(rctx, &model.Post{ChannelId: channelID, UserId: model.NewId(), Message: "m " + model.NewId()})
		require.NoError(t, err)
		seed(f.postField, model.PropertyValueTargetTypePost, p.Id, `"`+optionID+`"`)
		return p.Id
	}
	write := func(f fixture, channelID, raw string) error {
		_, err := th.service.UpsertPropertyValue(rctx, &model.PropertyValue{GroupID: f.channelField.GroupID, FieldID: f.channelField.ID, TargetType: channelType, TargetID: channelID, Value: json.RawMessage(raw)})
		return err
	}
	stored := func(f fixture, channelID string) string {
		t.Helper()
		vals, err := th.dbStore.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{GroupID: f.channelField.GroupID, FieldID: f.channelField.ID, TargetIDs: []string{channelID}, PerPage: 10})
		require.NoError(t, err)
		if len(vals) == 0 {
			return ""
		}
		return string(vals[0].Value)
	}

	t.Run("lowering a channel below a post is refused", func(t *testing.T) {
		f := setup(t, below)
		x := channel(f, "optmid")
		mid := post(f, x, "optmid")
		post(f, x, "optlow")

		err := write(f, x, `"optlow"`)
		requireAppErrorID(t, err, containedChannelID, http.StatusConflict)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Contains(t, appErr.DetailedError, ": target "+x+": 1 contained values of field "+f.postField.ID+" out of bounds, e.g. "+mid)
		// The writer may not be allowed to read the posts' values, so only the details name them. The
		// translate func prints whatever params the message would be filled from.
		appErr.Translate(func(id string, args ...any) string { return fmt.Sprint(id, args) })
		assert.NotContains(t, appErr.Message, mid)
		assert.NotContains(t, appErr.Message, "1")
		assert.Equal(t, `"optmid"`, stored(f, x))

		require.NoError(t, write(f, x, `"opthigh"`))
	})

	t.Run("clearing is allowed", func(t *testing.T) {
		f := setup(t, below)
		x, y := channel(f, "optmid"), channel(f, "optmid")
		post(f, x, "optmid")
		post(f, y, "optmid")
		require.NoError(t, write(f, x, `null`))

		row, err := th.dbStore.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{GroupID: f.channelField.GroupID, FieldID: f.channelField.ID, TargetIDs: []string{y}, PerPage: 1})
		require.NoError(t, err)
		row[0].DeleteAt = model.GetMillis()
		_, err = th.service.UpdatePropertyValue(rctx, f.channelField.GroupID, row[0])
		require.NoError(t, err)
	})

	t.Run("setting a value where there was none is checked", func(t *testing.T) {
		f := setup(t, below)
		y := channel(f, "")
		post(f, y, "opthigh")
		requireAppErrorID(t, write(f, y, `"optmid"`), containedChannelID, http.StatusConflict)
		assert.Equal(t, "", stored(f, y))
		require.NoError(t, write(f, y, `"opthigh"`))
	})

	t.Run("a deleted post doesn't block", func(t *testing.T) {
		f := setup(t, below)
		x := channel(f, "optmid")
		gone := post(f, x, "opthigh")
		require.NoError(t, th.dbStore.Post().Delete(rctx, gone, model.GetMillis(), model.NewId()))
		require.NoError(t, write(f, x, `"optlow"`))
	})

	t.Run("an at_or_above post rule refuses raising", func(t *testing.T) {
		f := setup(t, above)
		x := channel(f, "optlow")
		post(f, x, "optlow")
		requireAppErrorID(t, write(f, x, `"optmid"`), containedChannelID, http.StatusConflict)
		require.NoError(t, write(f, x, `"optlow"`))
	})

	t.Run("a post field with no parent rule leaves the channel free", func(t *testing.T) {
		for name, bounds := range map[string]model.PropertyBounds{"none": nil, "self only": self} {
			f := setup(t, bounds)
			x := channel(f, "optmid")
			post(f, x, "opthigh")
			require.NoError(t, write(f, x, `"optlow"`), name)
		}
	})

	t.Run("re-saving the stored value is never refused", func(t *testing.T) {
		f := setup(t, below)
		x := channel(f, "optmid")
		post(f, x, "opthigh")
		require.NoError(t, write(f, x, `"optmid"`))
	})

	t.Run("a refused batch writes nothing", func(t *testing.T) {
		f := setup(t, below)
		x, y := channel(f, "optmid"), channel(f, "optmid")
		post(f, x, "optmid")
		_, err := th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{
			{GroupID: f.channelField.GroupID, FieldID: f.channelField.ID, TargetType: channelType, TargetID: y, Value: json.RawMessage(`"opthigh"`)},
			{GroupID: f.channelField.GroupID, FieldID: f.channelField.ID, TargetType: channelType, TargetID: x, Value: json.RawMessage(`"optlow"`)},
		})
		requireAppErrorID(t, err, containedChannelID, http.StatusConflict)
		assert.Equal(t, `"optmid"`, stored(f, x))
		assert.Equal(t, `"optmid"`, stored(f, y))
	})

	t.Run("a value that can't be ranked is refused", func(t *testing.T) {
		f := setup(t, below)
		x := channel(f, "optmid")
		post(f, x, "optmid")
		err := write(f, x, `"optmid2"`)
		requireAppErrorID(t, err, checkFailedID, http.StatusConflict)
		require.ErrorIs(t, err, errBoundsCheckFailed)
		assert.Equal(t, `"optmid"`, stored(f, x))
	})

	t.Run("a post value that can't be ranked counts as out of bounds", func(t *testing.T) {
		f := setup(t, below)
		x := channel(f, "optmid")
		post(f, x, "optgone")
		requireAppErrorID(t, write(f, x, `"opthigh"`), containedChannelID, http.StatusConflict)
	})

	t.Run("a refusal never names an option", func(t *testing.T) {
		f := setup(t, below)
		x := channel(f, "optmid")
		post(f, x, "optmid")
		var appErr *model.AppError
		require.ErrorAs(t, write(f, x, `"optlow"`), &appErr)
		for _, secret := range []string{"optlow", "optmid", "opthigh"} {
			assert.NotContains(t, appErr.Message, secret)
			assert.NotContains(t, appErr.DetailedError, secret)
			assert.NotContains(t, appErr.Error(), secret)
		}
	})

	// systemWrite writes the server's value; "" clears it.
	systemWrite := func(f fixture, raw string) error {
		_, err := th.service.UpsertPropertyValue(rctx, &model.PropertyValue{GroupID: f.systemField.GroupID, FieldID: f.systemField.ID, TargetType: model.PropertyValueTargetTypeSystem, TargetID: model.PropertyValueSystemTargetID, Value: json.RawMessage(raw)})
		return err
	}
	seedSystem := func(f fixture, optionID string) {
		t.Helper()
		seed(f.systemField, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, `"`+optionID+`"`)
	}
	systemStored := func(f fixture) string {
		t.Helper()
		vals, err := th.dbStore.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{GroupID: f.systemField.GroupID, FieldID: f.systemField.ID, PerPage: 10})
		require.NoError(t, err)
		if len(vals) == 0 {
			return ""
		}
		return string(vals[0].Value)
	}

	t.Run("lowering the server below a channel is refused", func(t *testing.T) {
		f := setupAll(t, below, nil, nil)
		seedSystem(f, "opthigh")
		a := channel(f, "optmid")
		channel(f, "optlow")

		err := systemWrite(f, `"optlow"`)
		requireAppErrorID(t, err, containedID, http.StatusConflict)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Contains(t, appErr.DetailedError, ": 1 contained values")
		assert.Contains(t, appErr.DetailedError, "e.g. "+a)
		assert.Equal(t, `"opthigh"`, systemStored(f))

		require.NoError(t, systemWrite(f, `"optmid"`))
		require.NoError(t, systemWrite(f, `null`))
	})

	t.Run("setting the server where there was none is checked", func(t *testing.T) {
		f := setupAll(t, below, nil, nil)
		channel(f, "opthigh")
		requireAppErrorID(t, systemWrite(f, `"optmid"`), containedID, http.StatusConflict)
		assert.Equal(t, "", systemStored(f))
		require.NoError(t, systemWrite(f, `"opthigh"`))
	})

	t.Run("lowering the server below a user is refused", func(t *testing.T) {
		f := setupAll(t, nil, below, nil)
		seedSystem(f, "opthigh")
		u := th.CreateUser(t)
		seed(f.userField, model.PropertyValueTargetTypeUser, u.Id, `"opthigh"`)
		err := systemWrite(f, `"optmid"`)
		requireAppErrorID(t, err, containedID, http.StatusConflict)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Contains(t, appErr.DetailedError, "e.g. "+u.Id)
	})

	t.Run("posts in channels with no value are held to the server", func(t *testing.T) {
		f := setupAll(t, below, nil, below)
		seedSystem(f, "opthigh")
		a, z := channel(f, "optmid"), channel(f, "")
		post(f, a, "optmid")
		zPost := post(f, z, "opthigh")

		err := systemWrite(f, `"optmid"`)
		requireAppErrorID(t, err, containedID, http.StatusConflict)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Contains(t, appErr.DetailedError, ": 1 contained values")
		assert.Contains(t, appErr.DetailedError, "e.g. "+zPost)
	})

	t.Run("a channel field with no rule leaves its channels and posts free", func(t *testing.T) {
		f := setupAll(t, nil, nil, below)
		seedSystem(f, "opthigh")
		a, z := channel(f, "opthigh"), channel(f, "")
		post(f, a, "opthigh")
		post(f, z, "opthigh")
		require.NoError(t, systemWrite(f, `"optlow"`))
	})

	t.Run("a post in a channel with a value is held to the channel, not the server", func(t *testing.T) {
		f := setupAll(t, below, nil, below)
		seedSystem(f, "opthigh")
		a := channel(f, "optmid")
		post(f, a, "opthigh")
		require.NoError(t, systemWrite(f, `"optmid"`))
	})

	t.Run("re-saving the server's stored value is never refused", func(t *testing.T) {
		f := setupAll(t, below, nil, nil)
		seedSystem(f, "optmid")
		channel(f, "opthigh")
		require.NoError(t, systemWrite(f, `"optmid"`))
	})

	t.Run("a value breaking two parent rules is counted once", func(t *testing.T) {
		both := append(slices.Clone(below), above...)
		// requireOneBreach checks the refusal counts one value and names it once.
		requireOneBreach := func(t *testing.T, err error, id, target string) {
			t.Helper()
			requireAppErrorID(t, err, id, http.StatusConflict)
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Contains(t, appErr.DetailedError, ": 1 contained values")
			assert.Equal(t, 1, strings.Count(appErr.DetailedError, target), appErr.DetailedError)
		}

		// An option the template lacks is outside both rules.
		f := setupAll(t, nil, nil, both)
		x := channel(f, "opthigh")
		gone := post(f, x, "optgone")
		requireOneBreach(t, write(f, x, `"optmid"`), containedChannelID, gone)

		// Posts in a channel with no value fall back to the server through a channel field with both rules.
		f = setupAll(t, both, nil, both)
		seedSystem(f, "opthigh")
		fallback := post(f, channel(f, ""), "optgone")
		requireOneBreach(t, systemWrite(f, `"optmid"`), containedID, fallback)
	})

	// searches counts the field searches whose object types are exactly types, in any order.
	searches := func(c *fieldSearchRecorder, types ...string) int {
		n := 0
		for _, got := range c.objectTypes {
			if slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(types))) {
				n++
			}
		}
		return n
	}
	// record counts the field searches made from here on.
	record := func(t *testing.T) *fieldSearchRecorder {
		t.Helper()
		c := &fieldSearchRecorder{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = c
		t.Cleanup(func() { th.service.fieldStore = c.PropertyFieldStore })
		return c
	}

	// withPostFields gives the fixture's template n more post fields, so n+1 in all.
	withPostFields := func(f fixture, n int) {
		t.Helper()
		for range n {
			f.createDirect(model.PropertyFieldObjectTypePost)
		}
	}

	t.Run("a ruled child field past the first page is seen by the container check", func(t *testing.T) {
		f := setupAll(t, nil, nil, nil)
		withPostFields(f, 100)
		f.postField = f.create(model.PropertyFieldObjectTypePost, below)
		x := channel(f, "optmid")
		post(f, x, "optmid")
		c := record(t)

		requireAppErrorID(t, write(f, x, `"optlow"`), containedChannelID, http.StatusConflict)
		assert.Equal(t, `"optmid"`, stored(f, x))
		// Two searches prove a second page was read, even if CreateAt ties put the ruled field on page one.
		assert.Equal(t, 2, searches(c, model.PropertyFieldObjectTypePost))
	})

	t.Run("more than a page of unruled child fields writes and deletes normally", func(t *testing.T) {
		f := setupAll(t, nil, nil, nil)
		withPostFields(f, 100)
		x := channel(f, "optmid")

		require.NoError(t, write(f, x, `"optlow"`))
		require.NoError(t, th.service.DeletePropertyField(rctx, f.channelField.GroupID, f.channelField.ID))
	})

	t.Run("the delete guard sees a ruled child field past the first page", func(t *testing.T) {
		f := setupAll(t, nil, nil, nil)
		withPostFields(f, 100)
		f.create(model.PropertyFieldObjectTypePost, below)

		err := th.service.DeletePropertyField(rctx, f.channelField.GroupID, f.channelField.ID)
		requireAppErrorID(t, err, "app.property_field.delete.parent_rule_dependents.app_error", http.StatusConflict)
		_, err = th.service.GetPropertyField(rctx, f.channelField.GroupID, f.channelField.ID)
		require.NoError(t, err)
	})

	t.Run("a batch of values of one field looks up its child fields once", func(t *testing.T) {
		f := setup(t, below)
		var batch []*model.PropertyValue
		for range 3 {
			x := channel(f, "")
			post(f, x, "optlow")
			batch = append(batch, &model.PropertyValue{GroupID: f.channelField.GroupID, FieldID: f.channelField.ID, TargetType: channelType, TargetID: x, Value: json.RawMessage(`"optmid"`)})
		}
		c := record(t)

		_, err := th.service.UpsertPropertyValues(rctx, batch)
		require.NoError(t, err)
		assert.Equal(t, 1, searches(c, model.PropertyFieldObjectTypePost))
	})

	t.Run("a batch of values of several fields looks each one up once", func(t *testing.T) {
		f := setupAll(t, nil, nil, below)
		a, b := channel(f, ""), channel(f, "")
		batch := []*model.PropertyValue{
			{GroupID: f.systemField.GroupID, FieldID: f.systemField.ID, TargetType: model.PropertyValueTargetTypeSystem, TargetID: model.PropertyValueSystemTargetID, Value: json.RawMessage(`"optmid"`)},
			{GroupID: f.channelField.GroupID, FieldID: f.channelField.ID, TargetType: channelType, TargetID: a, Value: json.RawMessage(`"optmid"`)},
			{GroupID: f.channelField.GroupID, FieldID: f.channelField.ID, TargetType: channelType, TargetID: b, Value: json.RawMessage(`"optmid"`)},
		}
		c := record(t)

		_, err := th.service.UpsertPropertyValues(rctx, batch)
		require.NoError(t, err)
		assert.Equal(t, 1, searches(c, model.PropertyFieldObjectTypeChannel, model.PropertyFieldObjectTypeUser))
		assert.Equal(t, 1, searches(c, model.PropertyFieldObjectTypePost))
	})
}

// fieldSearchRecorder records the object types of each SearchPropertyFields call.
type fieldSearchRecorder struct {
	store.PropertyFieldStore
	objectTypes [][]string
}

func (c *fieldSearchRecorder) SearchPropertyFields(rctx request.CTX, opts model.PropertyFieldSearchOpts) ([]*model.PropertyField, error) {
	c.objectTypes = append(c.objectTypes, opts.ObjectTypes)
	return c.PropertyFieldStore.SearchPropertyFields(rctx, opts)
}

func first(values []*model.PropertyValue) *model.PropertyValue {
	if len(values) == 0 {
		return nil
	}
	return values[0]
}

func TestBoundsEnforcementByLicense(t *testing.T) {
	th := Setup(t)
	rctx := th.Context
	team := th.CreateTeam(t)
	opt := func(id string) string { return `"` + id + `"` }
	channelType := model.PropertyValueTargetTypeChannel
	base := slices.Clone(th.service.hooks)

	type fixture struct {
		groupID                      string
		system, below, raise, locked *model.PropertyField
		events                       *[]ValueAuditEvent
		recorded                     *int
	}
	// setup gives each subtest its own group, whose bounds hook audits into f.events.
	setup := func(t *testing.T, provider LicenseProvider) fixture {
		t.Helper()
		groupID, create, _ := boundsSetup(t, th, rctx)
		f := fixture{groupID: groupID, events: &[]ValueAuditEvent{}, recorded: new(int)}
		f.system = create(model.PropertyFieldObjectTypeSystem, nil)
		f.below = create(model.PropertyFieldObjectTypeChannel, model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}})
		f.raise = create(model.PropertyFieldObjectTypeChannel, model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceSelf}})
		f.locked = th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    groupID,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "f " + model.NewId(),
			Mutability: model.PropertyFieldMutabilityWriteOnce,
		})

		audit := NewPropertyValueAuditHook()
		// Only the bounds events: the hook also records every write that lands.
		audit.RegisterGroup(groupID, func(_ request.CTX, e ValueAuditEvent) {
			if e.Action == ValueAuditActionBoundsRefused || e.Action == ValueAuditActionBoundsNotEnforced {
				*f.events = append(*f.events, e)
			}
		})
		// The bounds hook acts on every v3 group, so one left over from another subtest, or from an
		// earlier setup in this one, would judge this group's writes and audit into another sink.
		hooks := th.service.hooks
		t.Cleanup(func() { th.service.hooks = hooks })
		th.service.hooks = slices.Clone(base)
		th.service.AddHook(NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, groupID))
		th.service.AddHook(NewBoundsHook(th.service, func() bool { return true }, nil, audit, nil))
		// Registered after the bounds hook, so it sees what the hook recorded.
		th.service.AddHook(&recordingHook{record: func(c *valueWriteConditions) { *f.recorded += len(c.read) }})
		// Its post-hooks emit the breaks let through, once the write lands.
		th.service.AddHook(audit)

		prev := th.service.licenseProvider
		th.service.licenseProvider = provider
		t.Cleanup(func() { th.service.licenseProvider = prev })
		return f
	}
	// seed writes straight to the store, past the hooks.
	seed := func(field *model.PropertyField, targetType, targetID, raw string) {
		t.Helper()
		_, err := th.dbStore.PropertyValue().Upsert([]*model.PropertyValue{{GroupID: field.GroupID, FieldID: field.ID, TargetType: targetType, TargetID: targetID, Value: json.RawMessage(raw)}})
		require.NoError(t, err)
	}
	pv := func(field *model.PropertyField, targetType, targetID, raw string) *model.PropertyValue {
		return &model.PropertyValue{GroupID: field.GroupID, FieldID: field.ID, TargetType: targetType, TargetID: targetID, Value: json.RawMessage(raw)}
	}
	stored := func(field *model.PropertyField, targetID string) string {
		t.Helper()
		vals, err := th.dbStore.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{GroupID: field.GroupID, FieldID: field.ID, TargetIDs: []string{targetID}, PerPage: 10})
		require.NoError(t, err)
		if len(vals) == 0 {
			return ""
		}
		return string(vals[0].Value)
	}

	rowOrNil := func(field *model.PropertyField, targetID string) *model.PropertyValue {
		t.Helper()
		vals, err := th.dbStore.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{GroupID: field.GroupID, FieldID: field.ID, TargetIDs: []string{targetID}, PerPage: 10})
		require.NoError(t, err)
		if len(vals) == 0 {
			return nil
		}
		return vals[0]
	}
	rowOf := func(field *model.PropertyField, targetID string) *model.PropertyValue {
		t.Helper()
		row := rowOrNil(field, targetID)
		require.NotNil(t, row)
		return row
	}

	enterprise := func() *model.License { return model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise) }
	licenses := []struct {
		name     string
		provider LicenseProvider
		enforced bool
	}{
		{"no provider", nil, true},
		{"Enterprise", enterprise, false},
	}

	// A case seeds what its break needs and returns the write that breaks, with the value stored
	// before it and the audit event expected for it.
	type breakCase struct {
		name  string
		build func(f fixture) (write *model.PropertyValue, before string, want ValueAuditEvent)
	}
	cases := []breakCase{
		{"write-once overwrite", func(f fixture) (*model.PropertyValue, string, ValueAuditEvent) {
			target := model.NewId()
			seed(f.locked, channelType, target, `"a"`)
			return pv(f.locked, channelType, target, `"b"`), `"a"`,
				ValueAuditEvent{BoundsRule: "write_once", BoundsReason: ValueAuditBoundsReasonViolated}
		}},
		{"lowering a raise-only value", func(f fixture) (*model.PropertyValue, string, ValueAuditEvent) {
			target := model.NewId()
			seed(f.raise, channelType, target, opt("optmid"))
			return pv(f.raise, channelType, target, opt("optlow")), opt("optmid"),
				ValueAuditEvent{BoundsRule: "at_or_above self", BoundsReason: ValueAuditBoundsReasonViolated}
		}},
		{"above the system's value", func(f fixture) (*model.PropertyValue, string, ValueAuditEvent) {
			seed(f.system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, opt("optmid"))
			return pv(f.below, channelType, model.NewId(), opt("opthigh")), "",
				ValueAuditEvent{BoundsRule: "at_or_below parent", BoundsReason: ValueAuditBoundsReasonViolated}
		}},
		{"above the system's value over a stored value", func(f fixture) (*model.PropertyValue, string, ValueAuditEvent) {
			seed(f.system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, opt("optmid"))
			target := model.NewId()
			seed(f.below, channelType, target, opt("optlow"))
			return pv(f.below, channelType, target, opt("opthigh")), opt("optlow"),
				ValueAuditEvent{BoundsRule: "at_or_below parent", BoundsReason: ValueAuditBoundsReasonViolated}
		}},
		{"an unrankable parent value", func(f fixture) (*model.PropertyValue, string, ValueAuditEvent) {
			seed(f.system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, opt("optgone"))
			return pv(f.below, channelType, model.NewId(), opt("optlow")), "",
				ValueAuditEvent{BoundsRule: "at_or_below parent", BoundsReason: ValueAuditBoundsReasonCheckFailed}
		}},
		{"a server value that would strand a channel", func(f fixture) (*model.PropertyValue, string, ValueAuditEvent) {
			seed(f.system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, opt("opthigh"))
			seed(f.below, channelType, th.CreateChannel(t, team.Id).Id, opt("optmid"))
			return pv(f.system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, opt("optlow")), opt("opthigh"),
				ValueAuditEvent{BoundsRule: "contained_values", BoundsReason: ValueAuditBoundsReasonViolated, BoundsAffected: 1}
		}},
	}

	for _, l := range licenses {
		for _, c := range cases {
			t.Run(l.name+"/"+c.name, func(t *testing.T) {
				f := setup(t, l.provider)
				write, before, want := c.build(f)
				fieldByID := map[string]*model.PropertyField{f.locked.ID: f.locked, f.raise.ID: f.raise, f.below.ID: f.below, f.system.ID: f.system}
				field := fieldByID[write.FieldID]
				// Read before the write, because a lapse write replaces the row.
				prior := rowOrNil(field, write.TargetID)

				_, err := th.service.UpsertPropertyValue(rctx, write)

				want.TargetType, want.TargetID, want.FieldID = write.TargetType, write.TargetID, write.FieldID
				want.Action = ValueAuditActionBoundsNotEnforced
				after := string(write.Value)
				if l.enforced {
					require.Error(t, err)
					want.Action = ValueAuditActionBoundsRefused
					after = before
				} else {
					require.NoError(t, err)
				}
				assert.Equal(t, after, stored(field, write.TargetID))

				require.Len(t, *f.events, 1)
				got := (*f.events)[0]
				require.NotNil(t, got.Current)
				assert.Equal(t, write.Value, got.Current.Value)
				got.Current = nil
				if prior == nil {
					assert.Nil(t, got.Prev)
				} else {
					require.NotNil(t, got.Prev)
					assert.Equal(t, prior.ID, got.Prev.ID)
					assert.Equal(t, string(prior.Value), string(got.Prev.Value))
					want.ValueID = prior.ID
				}
				got.Prev = nil
				assert.Equal(t, want, got)
			})
		}
	}

	t.Run("a lapse audits every broken rule of every value and writes no condition", func(t *testing.T) {
		f := setup(t, enterprise)
		a, b := model.NewId(), model.NewId()
		seed(f.locked, channelType, a, `"a"`)
		seed(f.raise, channelType, b, opt("optmid"))
		rowA, rowB := rowOf(f.locked, a), rowOf(f.raise, b)

		_, err := th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{
			pv(f.locked, channelType, a, `"b"`),
			pv(f.raise, channelType, b, opt("optlow")),
		})
		require.NoError(t, err)
		assert.Equal(t, `"b"`, stored(f.locked, a))
		assert.Equal(t, opt("optlow"), stored(f.raise, b))
		require.Len(t, *f.events, 2)
		assert.Equal(t, "write_once", (*f.events)[0].BoundsRule)
		assert.Equal(t, "at_or_above self", (*f.events)[1].BoundsRule)
		for i, row := range []*model.PropertyValue{rowA, rowB} {
			e := (*f.events)[i]
			require.NotNil(t, e.Prev)
			assert.Equal(t, row.ID, e.ValueID)
			assert.Equal(t, row.ID, e.Prev.ID)
			assert.Equal(t, string(row.Value), string(e.Prev.Value))
		}
		assert.Zero(t, *f.recorded)
	})

	t.Run("an enforced request stops at the first break", func(t *testing.T) {
		f := setup(t, nil)
		a, b := model.NewId(), model.NewId()
		seed(f.locked, channelType, a, `"a"`)
		seed(f.raise, channelType, b, opt("optmid"))

		_, err := th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{
			pv(f.locked, channelType, a, `"b"`),
			pv(f.raise, channelType, b, opt("optlow")),
		})
		require.Error(t, err)
		require.Len(t, *f.events, 1)
	})

	t.Run("an enforced write that breaks nothing records its conditions", func(t *testing.T) {
		f := setup(t, nil)
		target := model.NewId()
		seed(f.raise, channelType, target, opt("optmid"))
		_, err := th.service.UpsertPropertyValue(rctx, pv(f.raise, channelType, target, opt("opthigh")))
		require.NoError(t, err)
		assert.Positive(t, *f.recorded)
	})

	t.Run("a write that breaks nothing is not audited", func(t *testing.T) {
		for _, l := range licenses {
			f := setup(t, l.provider)
			target := model.NewId()
			seed(f.raise, channelType, target, opt("optmid"))
			_, err := th.service.UpsertPropertyValue(rctx, pv(f.raise, channelType, target, opt("opthigh")))
			require.NoError(t, err, l.name)
			_, err = th.service.UpsertPropertyValue(rctx, pv(f.locked, channelType, model.NewId(), `"first"`))
			require.NoError(t, err, l.name)
			assert.Empty(t, *f.events, l.name)
		}
	})

	t.Run("an error that is not a refusal is not audited", func(t *testing.T) {
		f := setup(t, enterprise)
		v := pv(f.locked, channelType, model.NewId(), `"x"`)
		_, err := th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{v, v})
		require.Error(t, err)
		assert.Empty(t, *f.events)
	})

	t.Run("a batch writing a channel and the system together is refused only when enforced", func(t *testing.T) {
		for _, l := range licenses {
			f := setup(t, l.provider)
			target := model.NewId()
			_, err := th.service.UpsertPropertyValues(rctx, []*model.PropertyValue{
				pv(f.below, channelType, target, opt("opthigh")),
				pv(f.system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, opt("optlow")),
			})
			if l.enforced {
				require.ErrorIs(t, err, ErrInvalidValue, l.name)
				assert.Equal(t, "", stored(f.below, target), l.name)
				continue
			}
			require.NoError(t, err, l.name)
			assert.Equal(t, opt("opthigh"), stored(f.below, target), l.name)
			assert.Equal(t, opt("optlow"), stored(f.system, model.PropertyValueSystemTargetID), l.name)
		}
	})

	t.Run("a lapse audits a break only once its write lands", func(t *testing.T) {
		f := setup(t, enterprise)
		target := model.NewId()
		seed(f.locked, channelType, target, `"a"`)

		// The break passes the checks, then the store refuses a second row for the target.
		_, err := th.service.CreatePropertyValue(rctx, pv(f.locked, channelType, target, `"b"`))
		require.Error(t, err)
		assert.Equal(t, `"a"`, stored(f.locked, target))
		assert.Empty(t, *f.events)

		_, err = th.service.UpsertPropertyValue(rctx, pv(f.locked, channelType, target, `"b"`))
		require.NoError(t, err)
		require.Len(t, *f.events, 1)
		assert.Equal(t, ValueAuditActionBoundsNotEnforced, (*f.events)[0].Action)
		assert.Equal(t, "write_once", (*f.events)[0].BoundsRule)
	})

	t.Run("a failed read of the row for the audit record changes nothing but the record", func(t *testing.T) {
		for _, l := range licenses {
			f := setup(t, l.provider)
			seed(f.system, model.PropertyValueTargetTypeSystem, model.PropertyValueSystemTargetID, opt("optmid"))
			target := model.NewId()
			// The parent-only field's own row is read only for the audit record, so failing every read
			// of it fails only that one.
			original := th.service.valueStore
			th.service.valueStore = &fieldSearchFailingValueStore{PropertyValueStore: original, fieldID: f.below.ID}
			buffer := captureMaskingFailureLog(t, th)

			_, err := th.service.UpsertPropertyValue(rctx, pv(f.below, channelType, target, opt("opthigh")))
			th.service.valueStore = original

			want := opt("opthigh")
			wantAction := ValueAuditActionBoundsNotEnforced
			if l.enforced {
				requireAppErrorID(t, err, "app.property_value.bounds_violated.app_error", http.StatusForbidden)
				want, wantAction = "", ValueAuditActionBoundsRefused
			} else {
				require.NoError(t, err, l.name)
			}
			assert.Equal(t, want, stored(f.below, target), l.name)
			require.Len(t, *f.events, 1, l.name)
			assert.Equal(t, wantAction, (*f.events)[0].Action, l.name)
			assert.Nil(t, (*f.events)[0].Prev, l.name)
			requireWarnLogged(t, th, buffer, "Failed to read the stored value for the bounds audit record")
		}
	})

	// The deletes of a set locked value, by license: each is refused and audited once with no
	// provider, and goes ahead and is audited as not enforced during a lapse.
	for _, l := range licenses {
		wantAction := ValueAuditActionBoundsNotEnforced
		if l.enforced {
			wantAction = ValueAuditActionBoundsRefused
		}
		// gone is what a delete leaves of a row it was asked to delete.
		gone := func(field *model.PropertyField, targetID, before string) {
			t.Helper()
			if l.enforced {
				assert.Equal(t, before, stored(field, targetID), l.name)
			} else {
				assert.Equal(t, "", stored(field, targetID), l.name)
			}
		}

		t.Run(l.name+"/a delete by ID", func(t *testing.T) {
			f := setup(t, l.provider)
			target := model.NewId()
			seed(f.locked, channelType, target, `"a"`)
			row := rowOf(f.locked, target)

			err := th.service.DeletePropertyValue(rctx, f.groupID, row.ID)
			assert.Equal(t, l.enforced, err != nil)
			gone(f.locked, target, `"a"`)
			require.Len(t, *f.events, 1)
			got := (*f.events)[0]
			require.NotNil(t, got.Prev)
			assert.Equal(t, row.ID, got.Prev.ID)
			got.Prev = nil
			assert.Equal(t, ValueAuditEvent{Action: wantAction, TargetType: channelType, TargetID: target, FieldID: f.locked.ID, ValueID: row.ID, BoundsRule: "write_once", BoundsReason: ValueAuditBoundsReasonViolated}, got)
		})

		t.Run(l.name+"/a delete by ID of a field with only a self rule", func(t *testing.T) {
			f := setup(t, l.provider)
			target := model.NewId()
			seed(f.raise, channelType, target, opt("optmid"))

			err := th.service.DeletePropertyValue(rctx, f.groupID, rowOf(f.raise, target).ID)
			assert.Equal(t, l.enforced, err != nil)
			gone(f.raise, target, opt("optmid"))
			require.Len(t, *f.events, 1)
			assert.Equal(t, wantAction, (*f.events)[0].Action)
			assert.Equal(t, "at_or_above self", (*f.events)[0].BoundsRule)
		})

		t.Run(l.name+"/every value of a field", func(t *testing.T) {
			f := setup(t, l.provider)
			target := model.NewId()
			seed(f.locked, channelType, target, `"a"`)

			err := th.service.DeletePropertyValuesForField(rctx, f.groupID, f.locked.ID)
			assert.Equal(t, l.enforced, err != nil)
			gone(f.locked, target, `"a"`)
			require.Len(t, *f.events, 1)
			assert.Equal(t, ValueAuditEvent{Action: wantAction, FieldID: f.locked.ID, BoundsRule: "write_once", BoundsReason: ValueAuditBoundsReasonViolated}, (*f.events)[0])
		})

		t.Run(l.name+"/every value on a target", func(t *testing.T) {
			f := setup(t, l.provider)
			target := model.NewId()
			seed(f.locked, channelType, target, `"a"`)
			seed(f.raise, channelType, target, opt("optmid"))
			seed(f.below, channelType, target, opt("optlow"))

			err := th.service.DeletePropertyValuesForTarget(rctx, f.groupID, channelType, target)
			assert.Equal(t, l.enforced, err != nil)
			gone(f.locked, target, `"a"`)
			gone(f.raise, target, opt("optmid"))
			if l.enforced {
				// Refused whole, on the first locked value.
				require.Len(t, *f.events, 1)
				assert.Equal(t, ValueAuditActionBoundsRefused, (*f.events)[0].Action)
				require.NotNil(t, (*f.events)[0].Prev)
				assert.NotEmpty(t, (*f.events)[0].ValueID)
				assert.Equal(t, (*f.events)[0].Prev.ID, (*f.events)[0].ValueID)
				assert.Equal(t, opt("optlow"), stored(f.below, target))
				return
			}
			assert.Equal(t, "", stored(f.below, target))
			require.Len(t, *f.events, 2)
			rules := map[string]string{}
			for _, e := range *f.events {
				assert.Equal(t, ValueAuditActionBoundsNotEnforced, e.Action)
				assert.Equal(t, ValueAuditBoundsReasonViolated, e.BoundsReason)
				assert.Equal(t, target, e.TargetID)
				require.NotNil(t, e.Prev)
				assert.NotEmpty(t, e.ValueID)
				assert.Equal(t, e.Prev.ID, e.ValueID)
				rules[e.FieldID] = e.BoundsRule
			}
			assert.Equal(t, map[string]string{f.locked.ID: "write_once", f.raise.ID: "at_or_above self"}, rules)
		})

		t.Run(l.name+"/a delete of an unlocked value is not audited", func(t *testing.T) {
			f := setup(t, l.provider)
			target := model.NewId()
			seed(f.below, channelType, target, opt("optlow"))

			require.NoError(t, th.service.DeletePropertyValue(rctx, f.groupID, rowOf(f.below, target).ID))
			assert.Equal(t, "", stored(f.below, target))
			assert.Empty(t, *f.events)
		})

		// The bounds check is the last refusal, so a delete another rule refuses leaves no audit record.
		t.Run(l.name+"/a delete by ID of a locked required value is refused as required, unaudited", func(t *testing.T) {
			f := setup(t, l.provider)
			required := th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID:    f.groupID,
				ObjectType: model.PropertyFieldObjectTypeChannel,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "f " + model.NewId(),
				Mutability: model.PropertyFieldMutabilityWriteOnce,
				Attrs:      model.StringInterface{model.PropertyFieldAttrRequired: true},
			})
			target := model.NewId()
			seed(required, channelType, target, `"a"`)

			err := th.service.DeletePropertyValue(rctx, f.groupID, rowOf(required, target).ID)
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, "app.property_value.required.app_error", appErr.Id)
			assert.Equal(t, `"a"`, stored(required, target))
			assert.Empty(t, *f.events)
		})

		t.Run(l.name+"/a target-wide delete of a locked required value is refused as required, unaudited", func(t *testing.T) {
			f := setup(t, l.provider)
			required := th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID:    f.groupID,
				ObjectType: model.PropertyFieldObjectTypeChannel,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "f " + model.NewId(),
				Mutability: model.PropertyFieldMutabilityWriteOnce,
				Attrs:      model.StringInterface{model.PropertyFieldAttrRequired: true},
			})
			target := model.NewId()
			seed(required, channelType, target, `"a"`)

			err := th.service.DeletePropertyValuesForTarget(rctx, f.groupID, channelType, target)
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, "app.property_value.required.app_error", appErr.Id)
			assert.Equal(t, `"a"`, stored(required, target))
			assert.Empty(t, *f.events)
		})
	}
}

// fieldSearchFailingValueStore fails every value search of one field and passes the rest through.
type fieldSearchFailingValueStore struct {
	store.PropertyValueStore
	fieldID string
}

func (s *fieldSearchFailingValueStore) SearchPropertyValues(rctx request.CTX, opts model.PropertyValueSearchOpts) ([]*model.PropertyValue, error) {
	if opts.FieldID == s.fieldID {
		return nil, errors.New("forced failure for test")
	}
	return s.PropertyValueStore.SearchPropertyValues(rctx, opts)
}
