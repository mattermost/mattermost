// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"net/http"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoundsHookFlag(t *testing.T) {
	th := Setup(t)
	rctx := RequestContextWithCallerID(th.Context, model.NewId())

	group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV3)

	boundsEnabled := false
	th.service.AddHook(NewBoundsHook(th.service, func() bool { return boundsEnabled }, nil, nil, nil))

	const disabledErrID = "app.property_field.bounds_disabled.app_error"
	raiseOnly := model.PropertyBoundsRule{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceSelf}
	lowerOnly := model.PropertyBoundsRule{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceSelf}

	newFieldIn := func(groupID string, fieldType model.PropertyFieldType, mutate func(f *model.PropertyField)) *model.PropertyField {
		f := &model.PropertyField{
			GroupID:     groupID,
			Name:        "field_" + model.NewId(),
			Type:        fieldType,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			ObjectType:  model.PropertyFieldObjectTypeUser,
			Permissions: openPermissions(),
		}
		mutate(f)
		return f
	}
	newField := func(fieldType model.PropertyFieldType, mutate func(f *model.PropertyField)) *model.PropertyField {
		return newFieldIn(group.ID, fieldType, mutate)
	}
	requireAppError := func(t *testing.T, err error, id string) {
		t.Helper()
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, id, appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	}
	// create stores a field with the flag on, then restores it to off.
	create := func(t *testing.T, field *model.PropertyField) *model.PropertyField {
		t.Helper()
		boundsEnabled = true
		defer func() { boundsEnabled = false }()
		created, createErr := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, createErr)
		return created
	}
	// storedIn reads the field back, since a create's return has its own attrs.
	storedIn := func(t *testing.T, groupID, id string) *model.PropertyField {
		t.Helper()
		f, getErr := th.service.fieldStore.Get(th.Context, groupID, id)
		require.NoError(t, getErr)
		return f
	}
	stored := func(t *testing.T, id string) *model.PropertyField {
		t.Helper()
		return storedIn(t, group.ID, id)
	}
	// set_on_create is only allowed on access_control fields, so its subtests need that group at v3.
	accessControl, groupErr := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: model.AccessControlPropertyGroupName, Version: model.PropertyGroupVersionV3})
	require.NoError(t, groupErr)

	t.Run("off: a new rule or write_once is refused, mutable is fine", func(t *testing.T) {
		_, createErr := th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeRank, func(f *model.PropertyField) {
			f.Bounds = model.PropertyBounds{raiseOnly}
		}))
		requireAppError(t, createErr, disabledErrID)

		_, createErr = th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeText, func(f *model.PropertyField) {
			f.Mutability = model.PropertyFieldMutabilityWriteOnce
		}))
		requireAppError(t, createErr, disabledErrID)

		_, createErr = th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeText, func(f *model.PropertyField) {
			f.Mutability = model.PropertyFieldMutabilityMutable
		}))
		require.NoError(t, createErr)
	})

	t.Run("on: rules and write_once can be created", func(t *testing.T) {
		boundsEnabled = true
		defer func() { boundsEnabled = false }()

		_, createErr := th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeRank, func(f *model.PropertyField) {
			f.Bounds = model.PropertyBounds{raiseOnly}
		}))
		require.NoError(t, createErr)
		_, createErr = th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeText, func(f *model.PropertyField) {
			f.Mutability = model.PropertyFieldMutabilityWriteOnce
		}))
		require.NoError(t, createErr)
	})

	t.Run("off: a field that already has rules keeps working, but gains none", func(t *testing.T) {
		ruled := create(t, newField(model.PropertyFieldTypeRank, func(f *model.PropertyField) {
			f.Bounds = model.PropertyBounds{raiseOnly}
		}))

		adding := stored(t, ruled.ID)
		adding.Bounds = model.PropertyBounds{raiseOnly, lowerOnly}
		_, _, updateErr := th.service.UpdatePropertyField(rctx, group.ID, adding)
		requireAppError(t, updateErr, disabledErrID)

		echo := stored(t, ruled.ID)
		echo.Bounds = model.PropertyBounds{raiseOnly}
		_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, echo)
		require.NoError(t, updateErr)

		unstated := stored(t, ruled.ID)
		unstated.Name = "renamed_" + model.NewId()
		unstated.Bounds, unstated.Mutability = nil, ""
		_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, unstated)
		require.NoError(t, updateErr)
		assert.True(t, model.PropertyBoundsEqual(model.PropertyBounds{raiseOnly}, stored(t, ruled.ID).Bounds))

		removing := stored(t, ruled.ID)
		removing.Bounds = model.PropertyBounds{}
		_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, removing)
		require.NoError(t, updateErr)
		assert.Empty(t, stored(t, ruled.ID).Bounds)
	})

	t.Run("off: reordering two rules is an echo", func(t *testing.T) {
		two := create(t, newField(model.PropertyFieldTypeRank, func(f *model.PropertyField) {
			f.Bounds = model.PropertyBounds{raiseOnly, lowerOnly}
		}))

		reordered := stored(t, two.ID)
		reordered.Bounds = model.PropertyBounds{lowerOnly, raiseOnly}
		_, _, updateErr := th.service.UpdatePropertyField(rctx, group.ID, reordered)
		require.NoError(t, updateErr)
	})

	t.Run("off: write_once can be lifted but not added to a mutable field", func(t *testing.T) {
		locked := create(t, newField(model.PropertyFieldTypeText, func(f *model.PropertyField) {
			f.Mutability = model.PropertyFieldMutabilityWriteOnce
		}))

		echo := stored(t, locked.ID)
		echo.Name = "renamed_" + model.NewId()
		_, _, updateErr := th.service.UpdatePropertyField(rctx, group.ID, echo)
		require.NoError(t, updateErr)

		lifted := stored(t, locked.ID)
		lifted.Mutability = model.PropertyFieldMutabilityMutable
		_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, lifted)
		require.NoError(t, updateErr)

		relock := stored(t, locked.ID)
		relock.Mutability = model.PropertyFieldMutabilityWriteOnce
		_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, relock)
		requireAppError(t, updateErr, disabledErrID)
	})

	t.Run("off: a stale change_policy outside access_control is not a lock to carry over", func(t *testing.T) {
		f := create(t, newField(model.PropertyFieldTypeText, func(f *model.PropertyField) {
			f.ObjectType = model.PropertyFieldObjectTypeChannel
		}))
		f.Attrs = model.StringInterface{
			model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever,
			model.PropertyFieldAttrEditable:     false,
		}
		_, updateErr := th.service.fieldStore.Update(group.ID, []*model.PropertyField{f}, nil)
		require.NoError(t, updateErr)

		locking := stored(t, f.ID)
		locking.Mutability = model.PropertyFieldMutabilityWriteOnce
		_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, locking)
		requireAppError(t, updateErr, disabledErrID)
		assert.Equal(t, model.PropertyFieldMutability(""), stored(t, f.ID).Mutability)

		boundsEnabled = true
		defer func() { boundsEnabled = false }()
		_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, locking)
		require.NoError(t, updateErr)
		assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, stored(t, f.ID).Mutability)
	})

	t.Run("on: adding a rule or write_once needs Enterprise Advanced, removing never does", func(t *testing.T) {
		const licenseErrID = "app.property_field.bounds_license.app_error"
		requireLicenseError := func(t *testing.T, err error) {
			t.Helper()
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, licenseErrID, appErr.Id)
			assert.Equal(t, http.StatusNotImplemented, appErr.StatusCode)
		}
		setLicense := func(t *testing.T, sku string) {
			prev := th.service.licenseProvider
			th.service.licenseProvider = func() *model.License {
				if sku == "" {
					return nil
				}
				return model.NewTestLicenseSKU(sku)
			}
			t.Cleanup(func() { th.service.licenseProvider = prev })
		}
		// Stored while Enterprise Advanced is licensed, then the license drops to Enterprise.
		setLicense(t, model.LicenseShortSkuEnterpriseAdvanced)
		ruled := create(t, newField(model.PropertyFieldTypeRank, func(f *model.PropertyField) {
			f.Bounds = model.PropertyBounds{raiseOnly}
		}))
		locked := create(t, newField(model.PropertyFieldTypeText, func(f *model.PropertyField) {
			f.Mutability = model.PropertyFieldMutabilityWriteOnce
		}))
		plain := create(t, newField(model.PropertyFieldTypeText, func(f *model.PropertyField) {}))
		rankPlain := create(t, newField(model.PropertyFieldTypeRank, func(f *model.PropertyField) {}))
		boundsEnabled = true // create resets it
		defer func() { boundsEnabled = false }()

		for _, sku := range []string{"", model.LicenseShortSkuEnterprise} {
			setLicense(t, sku)

			_, createErr := th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeRank, func(f *model.PropertyField) {
				f.Bounds = model.PropertyBounds{raiseOnly}
			}))
			requireLicenseError(t, createErr)

			_, createErr = th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeText, func(f *model.PropertyField) {
				f.Mutability = model.PropertyFieldMutabilityWriteOnce
			}))
			requireLicenseError(t, createErr)

			adding := stored(t, rankPlain.ID)
			adding.Bounds = model.PropertyBounds{raiseOnly}
			_, _, updateErr := th.service.UpdatePropertyField(rctx, group.ID, adding)
			requireLicenseError(t, updateErr)

			changed := stored(t, ruled.ID)
			changed.Bounds = model.PropertyBounds{lowerOnly}
			_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, changed)
			requireLicenseError(t, updateErr)

			locking := stored(t, plain.ID)
			locking.Mutability = model.PropertyFieldMutabilityWriteOnce
			_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, locking)
			requireLicenseError(t, updateErr)

			// Resaving what is stored, and unstated bounds and mutability, add nothing.
			echo := stored(t, ruled.ID)
			echo.Name = "renamed_" + model.NewId()
			_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, echo)
			require.NoError(t, updateErr)
			echo = stored(t, locked.ID)
			echo.Name = "renamed_" + model.NewId()
			_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, echo)
			require.NoError(t, updateErr)
			unstated := stored(t, ruled.ID)
			unstated.Bounds, unstated.Mutability = nil, ""
			_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, unstated)
			require.NoError(t, updateErr)
		}

		setLicense(t, "")
		lifted := stored(t, locked.ID)
		lifted.Mutability = model.PropertyFieldMutabilityMutable
		_, _, updateErr := th.service.UpdatePropertyField(rctx, group.ID, lifted)
		require.NoError(t, updateErr)

		removing := stored(t, ruled.ID)
		removing.Bounds = model.PropertyBounds{}
		_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, removing)
		require.NoError(t, updateErr)
		assert.Empty(t, stored(t, ruled.ID).Bounds)

		setLicense(t, model.LicenseShortSkuEnterpriseAdvanced)
		adding := stored(t, rankPlain.ID)
		adding.Bounds = model.PropertyBounds{raiseOnly}
		_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, adding)
		require.NoError(t, updateErr)
		locking := stored(t, plain.ID)
		locking.Mutability = model.PropertyFieldMutabilityWriteOnce
		_, _, updateErr = th.service.UpdatePropertyField(rctx, group.ID, locking)
		require.NoError(t, updateErr)
	})
	t.Run("off: the flag error wins over the license error", func(t *testing.T) {
		prev := th.service.licenseProvider
		th.service.licenseProvider = func() *model.License { return nil }
		t.Cleanup(func() { th.service.licenseProvider = prev })

		_, createErr := th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeRank, func(f *model.PropertyField) {
			f.Bounds = model.PropertyBounds{raiseOnly}
		}))
		requireAppError(t, createErr, disabledErrID)
	})

	t.Run("a nil provider is off", func(t *testing.T) {
		hook := NewBoundsHook(th.service, nil, nil, nil, nil)
		err := hook.validateBoundsChange(rctx, group, &model.PropertyField{Bounds: model.PropertyBounds{raiseOnly}}, nil)
		requireAppError(t, err, disabledErrID)
	})

	t.Run("set_on_create is gated like write_once", func(t *testing.T) {
		setOnCreate := func(f *model.PropertyField) {
			f.ObjectType = model.PropertyFieldObjectTypeChannel
			f.Mutability = model.PropertyFieldMutabilitySetOnCreate
		}
		_, createErr := th.service.CreatePropertyField(rctx, newFieldIn(accessControl.ID, model.PropertyFieldTypeText, setOnCreate))
		requireAppError(t, createErr, disabledErrID)

		locked := create(t, newFieldIn(accessControl.ID, model.PropertyFieldTypeText, setOnCreate))
		assert.Equal(t, model.PropertyFieldMutabilitySetOnCreate, storedIn(t, accessControl.ID, locked.ID).Mutability)

		// Off: a write_once field can't become set_on_create, but a set_on_create one can be unlocked.
		once := create(t, newFieldIn(accessControl.ID, model.PropertyFieldTypeText, func(f *model.PropertyField) {
			f.ObjectType = model.PropertyFieldObjectTypeChannel
			f.Mutability = model.PropertyFieldMutabilityWriteOnce
		}))
		tighter := storedIn(t, accessControl.ID, once.ID)
		tighter.Mutability = model.PropertyFieldMutabilitySetOnCreate
		_, _, updateErr := th.service.UpdatePropertyField(rctx, accessControl.ID, tighter)
		requireAppError(t, updateErr, disabledErrID)

		// write_once is the looser lock: it allows the first standard write.
		loosened := create(t, newFieldIn(accessControl.ID, model.PropertyFieldTypeText, setOnCreate))
		looser := storedIn(t, accessControl.ID, loosened.ID)
		looser.Mutability = model.PropertyFieldMutabilityWriteOnce
		_, _, updateErr = th.service.UpdatePropertyField(rctx, accessControl.ID, looser)
		require.NoError(t, updateErr)
		assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, storedIn(t, accessControl.ID, loosened.ID).Mutability)

		unlocked := storedIn(t, accessControl.ID, locked.ID)
		unlocked.Mutability = model.PropertyFieldMutabilityMutable
		_, _, updateErr = th.service.UpdatePropertyField(rctx, accessControl.ID, unlocked)
		require.NoError(t, updateErr)
		assert.Empty(t, storedIn(t, accessControl.ID, locked.ID).Mutability)
	})

	t.Run("set_on_create needs a field a creation path writes", func(t *testing.T) {
		const invalidErrID = "model.property_field.is_valid.app_error"
		team := th.CreateTeam(t)
		setOnCreate := func(objectType string) func(f *model.PropertyField) {
			return func(f *model.PropertyField) {
				f.ObjectType = objectType
				f.Mutability = model.PropertyFieldMutabilitySetOnCreate
			}
		}
		boundsEnabled = true
		defer func() { boundsEnabled = false }()

		for name, field := range map[string]*model.PropertyField{
			"a team-scoped access_control channel field": newFieldIn(accessControl.ID, model.PropertyFieldTypeText, func(f *model.PropertyField) {
				setOnCreate(model.PropertyFieldObjectTypeChannel)(f)
				f.TargetType, f.TargetID = string(model.PropertyFieldTargetLevelTeam), team.Id
			}),
			"a channel field in another v3 group": newField(model.PropertyFieldTypeText, setOnCreate(model.PropertyFieldObjectTypeChannel)),
			"a post field in another v3 group":    newField(model.PropertyFieldTypeText, setOnCreate(model.PropertyFieldObjectTypePost)),
		} {
			t.Run(name, func(t *testing.T) {
				_, createErr := th.service.CreatePropertyField(rctx, field)
				requireAppError(t, createErr, invalidErrID)

				field.ID, field.Mutability = "", model.PropertyFieldMutabilityMutable
				created, createErr := th.service.CreatePropertyField(rctx, field)
				require.NoError(t, createErr)
				locking := storedIn(t, field.GroupID, created.ID)
				locking.Mutability = model.PropertyFieldMutabilitySetOnCreate
				_, _, updateErr := th.service.UpdatePropertyField(rctx, field.GroupID, locking)
				requireAppError(t, updateErr, invalidErrID)
				assert.Empty(t, storedIn(t, field.GroupID, created.ID).Mutability)
			})
		}

		for name, field := range map[string]*model.PropertyField{
			"a system-wide access_control channel field": newFieldIn(accessControl.ID, model.PropertyFieldTypeText, setOnCreate(model.PropertyFieldObjectTypeChannel)),
			"a team-scoped access_control post field": newFieldIn(accessControl.ID, model.PropertyFieldTypeText, func(f *model.PropertyField) {
				setOnCreate(model.PropertyFieldObjectTypePost)(f)
				f.TargetType, f.TargetID = string(model.PropertyFieldTargetLevelTeam), team.Id
			}),
		} {
			t.Run(name, func(t *testing.T) {
				created, createErr := th.service.CreatePropertyField(rctx, field)
				require.NoError(t, createErr)
				assert.Equal(t, model.PropertyFieldMutabilitySetOnCreate, storedIn(t, accessControl.ID, created.ID).Mutability)
			})
		}

		t.Run("a field already stored set_on_create keeps saving", func(t *testing.T) {
			legacy, createErr := th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeText, func(f *model.PropertyField) { f.ObjectType = model.PropertyFieldObjectTypeChannel }))
			require.NoError(t, createErr)
			legacy.Mutability = model.PropertyFieldMutabilitySetOnCreate
			_, storeErr := th.service.fieldStore.Update(group.ID, []*model.PropertyField{legacy}, nil)
			require.NoError(t, storeErr)

			renamed := stored(t, legacy.ID)
			renamed.Name = "renamed_" + model.NewId()
			_, _, updateErr := th.service.UpdatePropertyField(rctx, group.ID, renamed)
			require.NoError(t, updateErr)
			assert.Equal(t, model.PropertyFieldMutabilitySetOnCreate, stored(t, legacy.ID).Mutability)
		})
	})

	t.Run("a v2 group's field passes the hook untouched", func(t *testing.T) {
		v2 := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		hook := NewBoundsHook(th.service, func() bool { return false }, nil, nil, nil)
		field := newFieldIn(v2.ID, model.PropertyFieldTypeRank, func(f *model.PropertyField) {
			f.Bounds = model.PropertyBounds{raiseOnly}
			f.Mutability = model.PropertyFieldMutabilitySetOnCreate
		})

		got, err := hook.PreCreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.Same(t, field, got)
	})

	t.Run("a group that does not resolve fails the hook, never passes it", func(t *testing.T) {
		hook := NewBoundsHook(th.service, func() bool { return true }, nil, nil, nil)
		field := newFieldIn(model.NewId(), model.PropertyFieldTypeRank, func(f *model.PropertyField) {})

		got, err := hook.PreCreatePropertyField(rctx, field)
		require.Error(t, err)
		assert.Nil(t, got)
	})

	t.Run("off: a batch with one field gaining a rule is refused whole", func(t *testing.T) {
		renamed := create(t, newField(model.PropertyFieldTypeText, func(f *model.PropertyField) {}))
		ruled := create(t, newField(model.PropertyFieldTypeRank, func(f *model.PropertyField) {}))
		originalName := renamed.Name

		renamed = stored(t, renamed.ID)
		renamed.Name = "renamed_" + model.NewId()
		ruled = stored(t, ruled.ID)
		ruled.Bounds = model.PropertyBounds{raiseOnly}

		_, _, _, err := th.service.UpdatePropertyFields(rctx, group.ID, []*model.PropertyField{renamed, ruled})
		requireAppError(t, err, disabledErrID)
		assert.Contains(t, err.Error(), ruled.ID)

		assert.Equal(t, originalName, stored(t, renamed.ID).Name)
		assert.Empty(t, stored(t, ruled.ID).Bounds)
	})

	t.Run("an update naming a field the group does not hold surfaces the lookup error", func(t *testing.T) {
		hook := NewBoundsHook(th.service, func() bool { return true }, nil, nil, nil)
		ghost := newField(model.PropertyFieldTypeText, func(f *model.PropertyField) { f.ID = model.NewId() })

		_, err := hook.PreUpdatePropertyField(rctx, group.ID, ghost)
		require.Error(t, err)

		_, err = hook.PreUpdatePropertyFields(rctx, group.ID, []*model.PropertyField{ghost})
		require.Error(t, err)

		got, err := hook.PreUpdatePropertyFields(rctx, group.ID, nil)
		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

func TestChangePolicyWritesRecord(t *testing.T) {
	var none *changePolicyWrites
	assert.False(t, none.oldFormat("a"), "no record fails closed")
	assert.False(t, none.translated("a"))
	none.record("a", true)

	c := &changePolicyWrites{oldFormatByField: map[string]bool{}}
	c.record("a", true)
	c.record("b", false)
	assert.True(t, c.oldFormat("a"))
	assert.False(t, c.oldFormat("b"))
	assert.False(t, c.oldFormat("unseen"))
	assert.True(t, c.translated("b"), "recorded as not old-format is still translated")
	assert.False(t, c.translated("unseen"))

	// A field named twice is old-format only if every entry is.
	c.record("a", false)
	assert.False(t, c.oldFormat("a"))
	c.record("a", true)
	assert.False(t, c.oldFormat("a"), "a later true never restores it")
}
