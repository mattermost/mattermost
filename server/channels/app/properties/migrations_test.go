// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// raceInjectingFieldStore wraps a real store.PropertyFieldStore and, the
// first time Get is called for a specific field ID, fires a caller-supplied
// trigger immediately after the read -- simulating another HA node
// committing a write to that same row in the narrow window between this
// node's read and its own subsequent write.
type raceInjectingFieldStore struct {
	store.PropertyFieldStore
	fieldID string
	trigger func()
	fired   bool
}

func (s *raceInjectingFieldStore) Get(rctx request.CTX, groupID, id string) (*model.PropertyField, error) {
	field, err := s.PropertyFieldStore.Get(rctx, groupID, id)
	if err == nil && !s.fired && id == s.fieldID {
		s.fired = true
		s.trigger()
	}
	return field, err
}

// invalidFieldReturningStore wraps a real store.PropertyFieldStore and mutates
// a specific field ID's in-memory struct on Get into a state that
// PropertyField.IsValid deterministically rejects on the subsequent Update --
// simulating a legacy row inconsistent with a validation rule added after it
// was created.
type invalidFieldReturningStore struct {
	store.PropertyFieldStore
	fieldID string
}

func (s *invalidFieldReturningStore) Get(rctx request.CTX, groupID, id string) (*model.PropertyField, error) {
	field, err := s.PropertyFieldStore.Get(rctx, groupID, id)
	if err == nil && id == s.fieldID {
		// Non-protected fields cannot have field permission set to "none".
		none := model.PermissionLevelNone
		field.PermissionField = &none
	}
	return field, err
}

// optionsCleanupSpyStore wraps a real store.PropertyFieldStore and records
// every PermanentDeleteOwnedOptions call, optionally failing the one made for
// a specific field ID -- simulating a transient DB error during the
// already-linked-field cleanup pass, and letting a test assert whether the
// guard on an optionless field skipped calling it at all.
type optionsCleanupSpyStore struct {
	store.PropertyFieldStore
	failForFieldID string
	calledFor      []string
}

func (s *optionsCleanupSpyStore) PermanentDeleteOwnedOptions(groupID, fieldID string) error {
	s.calledFor = append(s.calledFor, fieldID)
	if fieldID == s.failForFieldID {
		return errors.New("simulated transient DB error")
	}
	return s.PropertyFieldStore.PermanentDeleteOwnedOptions(groupID, fieldID)
}

func TestDeepCopyAttrs(t *testing.T) {
	t.Run("nil attrs returns an empty, non-nil map", func(t *testing.T) {
		clone, err := deepCopyAttrs(nil)
		require.NoError(t, err)
		require.NotNil(t, clone)
		require.Empty(t, clone)
	})

	t.Run("mutating the original's nested options does not affect the clone, and vice versa", func(t *testing.T) {
		original := model.StringInterface{
			"options": []any{
				map[string]any{"id": "opt1", "name": "Option One"},
			},
		}

		clone, err := deepCopyAttrs(original)
		require.NoError(t, err)

		// Mutate the original's nested option in place.
		originalOptions := original["options"].([]any)
		originalOptions[0].(map[string]any)["name"] = "Mutated"

		cloneOptions := clone["options"].([]any)
		assert.Equal(t, "Option One", cloneOptions[0].(map[string]any)["name"],
			"clone must not observe a mutation made to the original's nested option map")

		// Mutate the clone's nested option in place.
		cloneOptions[0].(map[string]any)["name"] = "ClonedMutation"
		assert.Equal(t, "Mutated", originalOptions[0].(map[string]any)["name"],
			"original must not observe a mutation made to the clone's nested option map")
	})
}

func TestIsEligibleForGlobalAttributesMigration(t *testing.T) {
	linkedID := model.NewId()

	tests := []struct {
		name     string
		field    *model.PropertyField
		eligible bool
	}{
		{
			name:     "plain CPA field with no attrs is eligible",
			field:    &model.PropertyField{},
			eligible: true,
		},
		{
			name:     "already-linked field is not eligible",
			field:    &model.PropertyField{LinkedFieldID: &linkedID},
			eligible: false,
		},
		{
			name:     "empty-string LinkedFieldID is still eligible",
			field:    &model.PropertyField{LinkedFieldID: model.NewPointer("")},
			eligible: true,
		},
		{
			name: "plugin-managed field (source_plugin_id set) is not eligible",
			field: &model.PropertyField{
				Attrs: model.StringInterface{model.PropertyAttrsSourcePluginID: "com.mattermost.some-plugin"},
			},
			eligible: false,
		},
		{
			name: "protected field is not eligible",
			field: &model.PropertyField{
				Attrs: model.StringInterface{model.PropertyAttrsProtected: true},
			},
			eligible: false,
		},
		{
			name: "field with a non-empty owners list is not eligible",
			field: &model.PropertyField{
				Attrs: model.StringInterface{
					model.PropertyAttrsOwners: []model.PropertyOwner{{ID: "svc1", Type: model.PropertyOwnerTypeService}},
				},
			},
			eligible: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.eligible, isEligibleForGlobalAttributesMigration(tc.field))
		})
	}
}

// setupMigrationTestHelper registers the CPA group with the same hooks
// production wires up for it, so the migration exercises the same write
// path it does at runtime.
func setupMigrationTestHelper(tb testing.TB) *TestHelper {
	th := Setup(tb).RegisterCPAPropertyGroup(tb)

	permChecker := func(_ request.CTX, userID string, _ *model.Permission) bool {
		return userID == model.CallerIDLocalAdmin
	}
	th.service.AddHook(NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{
		PermissionChecker: permChecker,
	}, th.CPAGroupID))

	fieldLimitHook := NewFieldLimitHook(th.service)
	fieldLimitHook.AddGroupLimit(th.CPAGroupID, &FieldLimitConfig{
		PerObjectType: map[string]int64{model.PropertyFieldObjectTypeUser: 20},
		GlobalLimit:   model.AccessControlGroupFieldLimit,
	})
	th.service.AddHook(fieldLimitHook)

	return th
}

func seedCPAField(tb testing.TB, th *TestHelper, name string, attrs model.StringInterface) *model.PropertyField {
	tb.Helper()
	return th.CreatePropertyFieldDirect(tb, &model.PropertyField{
		GroupID:    th.CPAGroupID,
		Name:       name,
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs:      attrs,
	})
}

func seedTemplate(tb testing.TB, th *TestHelper, name string, fieldType model.PropertyFieldType, attrs model.StringInterface) *model.PropertyField {
	tb.Helper()
	sysadmin := model.PermissionLevelSysadmin
	return th.CreatePropertyFieldDirect(tb, &model.PropertyField{
		GroupID:           th.CPAGroupID,
		Name:              name,
		Type:              fieldType,
		ObjectType:        model.PropertyFieldObjectTypeTemplate,
		TargetType:        string(model.PropertyFieldTargetLevelSystem),
		PermissionField:   &sysadmin,
		PermissionValues:  &sysadmin,
		PermissionOptions: &sysadmin,
		Attrs:             attrs,
	})
}

func templateByName(tb testing.TB, th *TestHelper, name string) *model.PropertyField {
	tb.Helper()
	field, err := th.service.getPropertyFieldByNameForObjectType(th.Context, th.CPAGroupID, "", model.PropertyFieldObjectTypeTemplate, name)
	require.NoError(tb, err)
	return field
}

func TestMigrateCPAFieldsToGlobalAttributes_MigratesEligibleField(t *testing.T) {
	th := setupMigrationTestHelper(t)

	seeded := seedCPAField(t, th, "department", model.StringInterface{
		model.PropertyFieldAttrLDAP: "dept",
	})

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, migrated)
	assert.Equal(t, 0, skipped)
	assert.Equal(t, 0, retryable)

	template := templateByName(t, th, "department")
	assert.Equal(t, model.PropertyFieldObjectTypeTemplate, template.ObjectType)
	assert.Equal(t, true, template.Attrs[model.PropertyAttrsMigratedToGlobal])
	assert.Equal(t, "dept", template.Attrs[model.PropertyFieldAttrLDAP])

	updatedField, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
	require.NoError(t, err)
	require.NotNil(t, updatedField.LinkedFieldID)
	assert.Equal(t, template.ID, *updatedField.LinkedFieldID)
}

// TestMigrateCPAFieldsToGlobalAttributes_MigratesSelectFieldWithoutDuplicatingOptions
// reproduces the bug fixed alongside this test: attemptCreateOrReuseTemplate
// deep-copies a select/multiselect field's options (IDs included) onto the new
// template, and optionOwnerIDs reads a linked field's options as the union of
// its own rows and its template's. Leaving the original field's own rows in
// place after linking therefore served every option twice.
func TestMigrateCPAFieldsToGlobalAttributes_MigratesFieldWithoutDuplicatingOptions(t *testing.T) {
	tests := []struct {
		name    string
		optType model.PropertyFieldType
		options []map[string]any
	}{
		{
			name:    "select",
			optType: model.PropertyFieldTypeSelect,
			options: []map[string]any{{"name": "a"}, {"name": "b"}, {"name": "c"}},
		},
		{
			name:    "multiselect",
			optType: model.PropertyFieldTypeMultiselect,
			options: []map[string]any{{"name": "a"}, {"name": "b"}, {"name": "c"}},
		},
		{
			name:    "rank",
			optType: model.PropertyFieldTypeRank,
			// A rank field's options each need a distinct rank -- see
			// CreateFieldOptions' "rank field" validation error -- otherwise
			// it never reaches the migration's link step at all.
			options: []map[string]any{{"name": "a", "rank": 1}, {"name": "b", "rank": 2}, {"name": "c", "rank": 3}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th := setupMigrationTestHelper(t)

			seeded := th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID:    th.CPAGroupID,
				Name:       "roles",
				Type:       tc.optType,
				ObjectType: model.PropertyFieldObjectTypeUser,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Attrs: model.StringInterface{
					model.PropertyFieldAttributeOptions: tc.options,
				},
			})

			migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
			require.NoError(t, err)
			assert.Equal(t, 1, migrated)
			assert.Equal(t, 0, skipped)
			assert.Equal(t, 0, retryable)

			updatedField, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
			require.NoError(t, err)
			require.NotNil(t, updatedField.LinkedFieldID)

			names := servedOptionNames(t, th, updatedField.ID)
			assert.ElementsMatch(t, []string{"a", "b", "c"}, names, "each option must be served once, not once per source (own rows + template rows)")
		})
	}
}

func TestMigrateCPAFieldsToGlobalAttributes_SkipsIneligibleFields(t *testing.T) {
	t.Run("plugin-managed field is left unlinked", func(t *testing.T) {
		th := setupMigrationTestHelper(t)
		seedCPAField(t, th, "plugin_field", model.StringInterface{
			model.PropertyAttrsSourcePluginID: "com.mattermost.some-plugin",
		})

		migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 0, migrated)
		assert.Equal(t, 1, skipped)
		assert.Equal(t, 0, retryable)

		_, lookupErr := th.service.getPropertyFieldByNameForObjectType(th.Context, th.CPAGroupID, "", model.PropertyFieldObjectTypeTemplate, "plugin_field")
		assert.Error(t, lookupErr, "no template should have been created for a plugin-managed field")
	})

	t.Run("protected field is left unlinked", func(t *testing.T) {
		th := setupMigrationTestHelper(t)
		seedCPAField(t, th, "protected_field", model.StringInterface{
			model.PropertyAttrsProtected: true,
		})

		migrated, skipped, _, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 0, migrated)
		assert.Equal(t, 1, skipped)
	})

	t.Run("field with owners is left unlinked", func(t *testing.T) {
		th := setupMigrationTestHelper(t)
		seedCPAField(t, th, "owned_field", model.StringInterface{
			model.PropertyAttrsOwners: []model.PropertyOwner{{ID: "svc1", Type: model.PropertyOwnerTypeService}},
		})

		migrated, skipped, _, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 0, migrated)
		assert.Equal(t, 1, skipped)
	})

	t.Run("already-linked field is left untouched", func(t *testing.T) {
		th := setupMigrationTestHelper(t)

		template := seedTemplate(t, th, "already_linked", model.PropertyFieldTypeText, nil)

		linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "already_linked",
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &template.ID,
		})

		migrated, skipped, _, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 0, migrated)
		assert.Equal(t, 1, skipped, "an already-linked field is fetched by the broad search but rejected by the eligibility filter")

		unchanged, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, linked.ID)
		require.NoError(t, err)
		require.NotNil(t, unchanged.LinkedFieldID)
		assert.Equal(t, template.ID, *unchanged.LinkedFieldID)
	})
}

func TestMigrateCPAFieldsToGlobalAttributes_Idempotent(t *testing.T) {
	th := setupMigrationTestHelper(t)
	seedCPAField(t, th, "location", nil)

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	require.Equal(t, 1, migrated)
	require.Equal(t, 0, skipped)
	require.Equal(t, 0, retryable)

	templateAfterFirst := templateByName(t, th, "location")

	// Second run: the field is now linked, so the eligibility filter rejects
	// it (counted as a permanent skip) — nothing about the data should change.
	migrated, skipped, retryable, err = th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 0, migrated)
	assert.Equal(t, 1, skipped)
	assert.Equal(t, 0, retryable)

	templateAfterSecond := templateByName(t, th, "location")
	assert.Equal(t, templateAfterFirst.ID, templateAfterSecond.ID)
	assert.Equal(t, templateAfterFirst.UpdateAt, templateAfterSecond.UpdateAt,
		"second run must not re-write the template")
}

func TestMigrateCPAFieldsToGlobalAttributes_OrphanTemplateReuse(t *testing.T) {
	th := setupMigrationTestHelper(t)

	orphan := seedTemplate(t, th, "recovered", model.PropertyFieldTypeText, model.StringInterface{
		model.PropertyAttrsMigratedToGlobal: true,
	})

	seeded := seedCPAField(t, th, "recovered", nil)

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, migrated)
	assert.Equal(t, 0, skipped)
	assert.Equal(t, 0, retryable)

	updated, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
	require.NoError(t, err)
	require.NotNil(t, updated.LinkedFieldID)
	assert.Equal(t, orphan.ID, *updated.LinkedFieldID, "must reuse the marker-tagged orphan template rather than creating a new one")
}

func TestMigrateCPAFieldsToGlobalAttributes_NameCollisionWithoutMarker(t *testing.T) {
	t.Run("generic unrelated template name collision is resolved via an ID-suffixed name", func(t *testing.T) {
		th := setupMigrationTestHelper(t)

		// No PropertyAttrsMigratedToGlobal marker: an admin-created template.
		unrelated := seedTemplate(t, th, "department", model.PropertyFieldTypeText, model.StringInterface{
			model.PropertyFieldAttrDisplayName: "Department",
		})

		seeded := seedCPAField(t, th, "department", model.StringInterface{
			model.PropertyFieldAttrDisplayName: "Department",
		})

		migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 1, migrated)
		assert.Equal(t, 0, skipped)
		assert.Equal(t, 0, retryable)

		updated, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
		require.NoError(t, err)
		require.NotNil(t, updated.LinkedFieldID)

		disambiguated := templateByName(t, th, "department_"+seeded.ID)
		assert.Equal(t, *updated.LinkedFieldID, disambiguated.ID, "field must be linked to the ID-disambiguated template")
		assert.Equal(t, "Department (copy)", disambiguated.Attrs[model.PropertyFieldAttrDisplayName])
		assert.Equal(t, true, disambiguated.Attrs[model.PropertyAttrsMigratedToGlobal], "the disambiguated template must still carry the marker for future-run idempotency")

		stillNoDependents, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, unrelated.ID)
		require.NoError(t, err)
		assert.Nil(t, stillNoDependents.LinkedFieldID, "the unrelated template itself must be left untouched")
	})

	t.Run("a pre-existing 'name_copy' template does not block migration, since the fallback name carries the field's own ID", func(t *testing.T) {
		th := setupMigrationTestHelper(t)

		// Both unrelated, unmarked -- including one that happens to already sit
		// at the legacy "_copy" name a naive suffix scheme would have retried.
		seedTemplate(t, th, "department", model.PropertyFieldTypeText, nil)
		seedTemplate(t, th, "department_copy", model.PropertyFieldTypeText, nil)

		seeded := seedCPAField(t, th, "department", nil)

		migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 1, migrated, "an ID-suffixed fallback name can't collide with a pre-existing 'name_copy' template")
		assert.Equal(t, 0, skipped)
		assert.Equal(t, 0, retryable)

		updated, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
		require.NoError(t, err)
		require.NotNil(t, updated.LinkedFieldID)

		disambiguated := templateByName(t, th, "department_"+seeded.ID)
		assert.Equal(t, disambiguated.ID, *updated.LinkedFieldID)
	})

	t.Run("a marker-tagged disambiguated template from a crashed prior run is reused, not recreated", func(t *testing.T) {
		th := setupMigrationTestHelper(t)

		// Unrelated, unmarked -- the original collision that forces disambiguation.
		seedTemplate(t, th, "department", model.PropertyFieldTypeText, nil)

		seeded := seedCPAField(t, th, "department", nil)

		// A prior run created this and marked it, then crashed before linking.
		orphan := seedTemplate(t, th, "department_"+seeded.ID, model.PropertyFieldTypeText, model.StringInterface{
			model.PropertyAttrsMigratedToGlobal: true,
		})

		migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 1, migrated)
		assert.Equal(t, 0, skipped)
		assert.Equal(t, 0, retryable)

		updated, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
		require.NoError(t, err)
		require.NotNil(t, updated.LinkedFieldID)
		assert.Equal(t, orphan.ID, *updated.LinkedFieldID, "must reuse the existing marked orphan template rather than creating another one")
	})

	t.Run("a CPA field literally named 'classification' migrates under a disambiguated name, never hijacking Classification Markings' template", func(t *testing.T) {
		th := setupMigrationTestHelper(t)

		// Real shape: Classification Markings' template has no
		// PropertyAttrsMigratedToGlobal marker, since it isn't created by
		// this migration.
		classification := seedTemplate(t, th, "classification", model.PropertyFieldTypeRank, nil)

		// Same Type (Rank, matching Classification's real template type) as the
		// template above -- isolates the marker check as the reason this
		// collides, rather than the unrelated type-mismatch gate.
		seeded := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "classification",
			Type:       model.PropertyFieldTypeRank,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})

		migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 1, migrated, "an ID-suffixed name can never collide with Classification Markings' reserved name")
		assert.Equal(t, 0, skipped)
		assert.Equal(t, 0, retryable)

		updated, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
		require.NoError(t, err)
		require.NotNil(t, updated.LinkedFieldID)
		assert.NotEqual(t, classification.ID, *updated.LinkedFieldID, "must never link to Classification Markings' own template")

		disambiguated := templateByName(t, th, "classification_"+seeded.ID)
		assert.Equal(t, disambiguated.ID, *updated.LinkedFieldID)

		unchangedClassification, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, classification.ID)
		require.NoError(t, err)
		assert.Equal(t, classification.UpdateAt, unchangedClassification.UpdateAt,
			"Classification Markings' own template must not be written to")
	})

	t.Run("a disambiguated name's display_name copy suffix is skipped, not failed, when it would exceed the length limit", func(t *testing.T) {
		th := setupMigrationTestHelper(t)

		seedTemplate(t, th, "department", model.PropertyFieldTypeText, nil)

		maxLengthDisplayName := strings.Repeat("a", model.PropertyFieldNameMaxRunes)
		seeded := seedCPAField(t, th, "department", model.StringInterface{
			model.PropertyFieldAttrDisplayName: maxLengthDisplayName,
		})

		migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 1, migrated, "an over-length display_name must not turn a disambiguation attempt into a permanent skip")
		assert.Equal(t, 0, skipped)
		assert.Equal(t, 0, retryable)

		updated, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
		require.NoError(t, err)
		require.NotNil(t, updated.LinkedFieldID)

		disambiguated := templateByName(t, th, "department_"+seeded.ID)
		assert.Equal(t, disambiguated.ID, *updated.LinkedFieldID)
		assert.Equal(t, maxLengthDisplayName, disambiguated.Attrs[model.PropertyFieldAttrDisplayName],
			"the ' (copy)' suffix must be skipped, not appended, since it would overflow the length limit")
	})

	t.Run("a slugified name that overflows the length limit once ID-suffixed is a permanent skip, not an error", func(t *testing.T) {
		th := setupMigrationTestHelper(t)

		// Long enough that baseName + "_" + a 26-char field ID exceeds
		// PropertyFieldNameMaxRunes (255). The space forces slugification;
		// slugifying doesn't shorten the name, so this baseName is already
		// 250 runes long.
		longName := strings.Repeat("a", 125) + " " + strings.Repeat("a", 124)
		longSlug := strings.Repeat("a", 125) + "_" + strings.Repeat("a", 124)

		// No PropertyAttrsMigratedToGlobal marker: an admin-created template,
		// forcing the ID-suffixed disambiguation retry.
		seedTemplate(t, th, longSlug, model.PropertyFieldTypeText, nil)
		seeded := seedCPAField(t, th, longName, nil)

		migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 0, migrated)
		assert.Equal(t, 1, skipped, "an over-length disambiguated name must be a permanent skip, not retried forever")
		assert.Equal(t, 0, retryable)

		untouched, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
		require.NoError(t, err)
		assert.Nil(t, untouched.LinkedFieldID)
	})
}

func TestMigrateCPAFieldsToGlobalAttributes_FieldLimitReached(t *testing.T) {
	th := setupMigrationTestHelper(t)

	// Fill the group up to the global field limit with template fields (an
	// object type not subject to the per-object-type "user" cap), then add one
	// eligible CPA field that would push the group over the limit.
	for range model.AccessControlGroupFieldLimit {
		seedTemplate(t, th, "filler_"+model.NewId(), model.PropertyFieldTypeText, nil)
	}

	seeded := seedCPAField(t, th, "over_the_limit", nil)

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 0, migrated)
	assert.Equal(t, 1, skipped)
	assert.Equal(t, 0, retryable, "a field-limit skip is permanent, not retryable")

	untouched, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
	require.NoError(t, err)
	assert.Nil(t, untouched.LinkedFieldID)
}

func TestMigrateCPAFieldsToGlobalAttributes_ManagedAdminField(t *testing.T) {
	// Regression test for the model.CallerIDLocalAdmin context requirement:
	// without it, AccessControlAttributeValidationHook.enforceGroupPermissions
	// deterministically rejects creating a template that copies a
	// managed=admin field's attrs with ErrAdminRequired, and this field would
	// never succeed on any retry.
	th := setupMigrationTestHelper(t)

	seedCPAField(t, th, "admin_managed", model.StringInterface{
		model.PropertyFieldAttrManaged: "admin",
	})

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, migrated, "managed=admin field must migrate successfully, not be rejected with ErrAdminRequired")
	assert.Equal(t, 0, skipped)
	assert.Equal(t, 0, retryable)

	template := templateByName(t, th, "admin_managed")
	assert.Equal(t, "admin", template.Attrs[model.PropertyFieldAttrManaged])
}

func TestMigrateCPAFieldsToGlobalAttributes_LegacyInvalidNameIsSlugified(t *testing.T) {
	// A legacy CPA field whose Name predates the CEL-safe-identifier rule
	// (e.g. containing a space) can't be used as the template's Name
	// verbatim, so the migration slugifies it into a CEL-safe name instead
	// of permanently skipping the field.
	th := setupMigrationTestHelper(t)

	seeded := seedCPAField(t, th, "Job Title", nil)

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, migrated)
	assert.Equal(t, 0, skipped)
	assert.Equal(t, 0, retryable)

	template := templateByName(t, th, "job_title")
	assert.Equal(t, model.PropertyFieldObjectTypeTemplate, template.ObjectType)

	updatedField, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
	require.NoError(t, err)
	require.NotNil(t, updatedField.LinkedFieldID)
	assert.Equal(t, template.ID, *updatedField.LinkedFieldID)
	assert.Equal(t, "Job Title", updatedField.Name, "the original CPA field's Name is left untouched -- only the new template gets a CEL-safe name")
}

func TestMigrateCPAFieldsToGlobalAttributes_ReservedWordNameIsSlugified(t *testing.T) {
	// A legacy CPA field named after a bare CEL keyword (valid charset, but
	// reserved) must also be slugified rather than permanently skipped.
	th := setupMigrationTestHelper(t)

	seedCPAField(t, th, "in", nil)

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, migrated)
	assert.Equal(t, 0, skipped)
	assert.Equal(t, 0, retryable)

	templateByName(t, th, "in_attr")
}

func TestMigrateCPAFieldsToGlobalAttributes_InvalidAttrsFailureIsPermanentlySkipped(t *testing.T) {
	// An invalid "managed" value fails create-time validation with the plain
	// error ErrInvalidFieldAttrs, not an AppError -- must still classify as a
	// permanent skip, not retryable.
	th := setupMigrationTestHelper(t)

	seedCPAField(t, th, "bogus_managed", model.StringInterface{
		model.PropertyFieldAttrManaged: "not_a_real_value",
	})

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 0, migrated)
	assert.Equal(t, 1, skipped, "a deterministic attrs-validation rejection must be a permanent skip, not retryable")
	assert.Equal(t, 0, retryable)

	_, lookupErr := th.service.getPropertyFieldByNameForObjectType(th.Context, th.CPAGroupID, "", model.PropertyFieldObjectTypeTemplate, "bogus_managed")
	assert.Error(t, lookupErr, "no template should have been created for a field that fails create-time attrs validation")
}

func TestMigrateCPAFieldsToGlobalAttributes_RefusesToReuseAnUnsafeMarkedTemplate(t *testing.T) {
	// A marker-tagged template isn't automatically safe to link to --
	// lookupReusableTemplate must reproduce the protected/plugin/owner/type
	// checks the link-write itself bypasses.
	t.Run("protected marked template is not reused", func(t *testing.T) {
		th := setupMigrationTestHelper(t)

		unsafeTemplate := seedTemplate(t, th, "protected_template", model.PropertyFieldTypeText, model.StringInterface{
			model.PropertyAttrsMigratedToGlobal: true,
			model.PropertyAttrsProtected:        true,
		})

		seeded := seedCPAField(t, th, "protected_template", nil)

		migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 0, migrated)
		assert.Equal(t, 1, skipped)
		assert.Equal(t, 0, retryable)

		untouched, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
		require.NoError(t, err)
		assert.Nil(t, untouched.LinkedFieldID)

		unchangedTemplate, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, unsafeTemplate.ID)
		require.NoError(t, err)
		assert.Equal(t, unsafeTemplate.UpdateAt, unchangedTemplate.UpdateAt)
	})

	t.Run("type-mismatched marked template is not reused", func(t *testing.T) {
		th := setupMigrationTestHelper(t)

		mismatchedTemplate := seedTemplate(t, th, "type_mismatch", model.PropertyFieldTypeSelect, model.StringInterface{
			model.PropertyAttrsMigratedToGlobal: true,
		})

		// The CPA field is a text field, but the marker-tagged template with a
		// matching name is a select field — simulating a template whose type
		// changed after an earlier crashed run left it orphaned.
		seeded := seedCPAField(t, th, "type_mismatch", nil)

		migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 0, migrated)
		assert.Equal(t, 1, skipped)
		assert.Equal(t, 0, retryable)

		untouched, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
		require.NoError(t, err)
		assert.Nil(t, untouched.LinkedFieldID)

		unchangedTemplate, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, mismatchedTemplate.ID)
		require.NoError(t, err)
		assert.Equal(t, mismatchedTemplate.UpdateAt, unchangedTemplate.UpdateAt)
	})

	t.Run("marked template already linked from another field is not reused", func(t *testing.T) {
		// Reproduces the "ambiguous sibling" state access_control_masking.go
		// documents as having no DB-level uniqueness guard: two independent
		// CPA fields must never end up linked to the same template. A name
		// collision plus the ID-suffixed fallback can otherwise manufacture
		// this if a second, unrelated field happens to already be named
		// exactly like the first field's disambiguated fallback name.
		th := setupMigrationTestHelper(t)

		// Unrelated, unmarked -- forces the "budget" CPA field below into a
		// disambiguated fallback name.
		unrelated := seedTemplate(t, th, "budget", model.PropertyFieldTypeText, nil)

		budget := seedCPAField(t, th, "budget", nil)

		migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		require.Equal(t, 1, migrated)
		require.Equal(t, 0, skipped)
		require.Equal(t, 0, retryable)

		disambiguatedName := "budget_" + budget.ID
		disambiguated := templateByName(t, th, disambiguatedName)
		updatedBudget, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, budget.ID)
		require.NoError(t, err)
		require.Equal(t, disambiguated.ID, *updatedBudget.LinkedFieldID)

		// A second, independent CPA field that happens to share the exact
		// name budget's disambiguated template landed at.
		collidingField := seedCPAField(t, th, disambiguatedName, nil)

		migrated, skipped, retryable, err = th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 0, migrated, "must not silently link a second field to a template another field already claimed")
		assert.Equal(t, 2, skipped, "budget is now ineligible (already linked) and the colliding field is permanently skipped")
		assert.Equal(t, 0, retryable)

		untouchedColliding, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, collidingField.ID)
		require.NoError(t, err)
		assert.Nil(t, untouchedColliding.LinkedFieldID, "must not link to a template another field already claimed")

		unchangedUnrelated, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, unrelated.ID)
		require.NoError(t, err)
		assert.Nil(t, unchangedUnrelated.LinkedFieldID, "the original unrelated template must be left untouched")
	})
}

func TestMigrateLinkCPAFieldToGlobalAttributeTemplate_ConcurrentEditIsNotClobbered(t *testing.T) {
	th := setupMigrationTestHelper(t)

	seeded := seedCPAField(t, th, "department", nil)

	template := seedTemplate(t, th, "department", model.PropertyFieldTypeText, model.StringInterface{
		model.PropertyAttrsMigratedToGlobal: true,
	})

	realStore := th.service.fieldStore
	th.service.fieldStore = &raceInjectingFieldStore{
		PropertyFieldStore: realStore,
		fieldID:            seeded.ID,
		trigger: func() {
			// Simulate another HA node committing an admin edit to this same
			// field in the window between this node's read (just above) and
			// its own link-write below.
			//
			// UpdateAt is model.GetMillis() (1ms). Wait until it differs from
			// the value Get just read, otherwise OCC cannot observe the write.
			for model.GetMillis() <= seeded.UpdateAt {
				time.Sleep(time.Millisecond)
			}
			concurrentEdit := *seeded
			concurrentEdit.Name = "department_renamed_concurrently"
			_, updateErr := realStore.Update(th.CPAGroupID, []*model.PropertyField{&concurrentEdit}, nil)
			require.NoError(t, updateErr)
		},
	}

	_, linkErr := th.service.MigrateLinkCPAFieldToGlobalAttributeTemplate(th.Context, th.CPAGroupID, seeded.ID, template.ID)
	assert.Error(t, linkErr, "a concurrent write between the read and the link-write must surface as an error, not be silently overwritten")

	reloaded, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
	require.NoError(t, err)
	assert.Equal(t, "department_renamed_concurrently", reloaded.Name, "the concurrent edit must survive the failed link attempt")
	assert.Nil(t, reloaded.LinkedFieldID, "the field must not end up linked when the write lost the race")
}

func TestMigrateCPAFieldsToGlobalAttributes_ConcurrentEditIsRetryableAndSelfHeals(t *testing.T) {
	th := setupMigrationTestHelper(t)

	seeded := seedCPAField(t, th, "department", model.StringInterface{
		model.PropertyFieldAttrLDAP: "dept",
	})

	realStore := th.service.fieldStore
	th.service.fieldStore = &raceInjectingFieldStore{
		PropertyFieldStore: realStore,
		fieldID:            seeded.ID,
		trigger: func() {
			// Simulate a concurrent admin edit racing the migration's
			// link-write for this field, on its first attempt only.
			concurrentEdit := *seeded
			concurrentEdit.Name = "department_renamed_concurrently"
			_, updateErr := realStore.Update(th.CPAGroupID, []*model.PropertyField{&concurrentEdit}, nil)
			require.NoError(t, updateErr)
		},
	}

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 0, migrated, "a field that loses the concurrency race must not count as migrated")
	assert.Equal(t, 0, skipped, "a concurrency conflict is transient, not a permanent skip")
	assert.Equal(t, 1, retryable)

	raced, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
	require.NoError(t, err)
	assert.Nil(t, raced.LinkedFieldID, "the field must remain unlinked after losing the race")

	// Restore the real store: the race only fires once, so a later restart
	// (another call with no concurrent writer) must succeed.
	th.service.fieldStore = realStore

	migrated, skipped, retryable, err = th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, migrated, "the field must self-heal on a later restart once nothing races it")
	assert.Equal(t, 0, skipped)
	assert.Equal(t, 0, retryable)

	healed, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, seeded.ID)
	require.NoError(t, err)
	require.NotNil(t, healed.LinkedFieldID)

	template := templateByName(t, th, "department_renamed_concurrently")
	assert.Equal(t, template.ID, *healed.LinkedFieldID, "must migrate under the name the concurrent edit left in place")
}

func TestIsPermanentPropertyFieldFailure(t *testing.T) {
	appErr := model.NewAppError("PropertyField.IsValid", "model.property_field.is_valid.app_error", nil, "", 400)

	tests := []struct {
		name      string
		err       error
		permanent bool
	}{
		{"an AppError wrapped with fmt.Errorf is permanent", fmt.Errorf("failed to link field: %w", appErr), true},
		{"an AppError wrapped with pkg/errors.Wrap (the store layer's own wrapping) is permanent", errors.Wrap(appErr, "property_field_update_isvalid"), true},
		{"ErrGroupFieldLimitReached is permanent", ErrGroupFieldLimitReached, true},
		{"a plain store.ErrConflict is transient", store.NewErrConflict("PropertyField", nil, "concurrent modification detected"), false},
		{"a plain store.ErrNotFound is transient", store.NewErrNotFound("PropertyField", "some-id"), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.permanent, isPermanentPropertyFieldFailure(tc.err))
		})
	}
}

func TestMigrateLinkCPAFieldToGlobalAttributeTemplate_DeterministicallyInvalidFieldIsPermanentFailure(t *testing.T) {
	th := setupMigrationTestHelper(t)

	seeded := seedCPAField(t, th, "department", nil)
	template := seedTemplate(t, th, "department", model.PropertyFieldTypeText, model.StringInterface{
		model.PropertyAttrsMigratedToGlobal: true,
	})

	th.service.fieldStore = &invalidFieldReturningStore{
		PropertyFieldStore: th.service.fieldStore,
		fieldID:            seeded.ID,
	}

	_, linkErr := th.service.MigrateLinkCPAFieldToGlobalAttributeTemplate(th.Context, th.CPAGroupID, seeded.ID, template.ID)
	require.Error(t, linkErr)
	assert.True(t, isPermanentPropertyFieldFailure(linkErr), "an IsValid() AppError must classify as permanent, not retried forever")
}

func TestMigrateCPAFieldsToGlobalAttributes_DeterministicLinkFailureIsPermanentlySkipped(t *testing.T) {
	th := setupMigrationTestHelper(t)

	seeded := seedCPAField(t, th, "department", nil)

	th.service.fieldStore = &invalidFieldReturningStore{
		PropertyFieldStore: th.service.fieldStore,
		fieldID:            seeded.ID,
	}

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 0, migrated)
	assert.Equal(t, 1, skipped, "a deterministically-invalid link write must be a permanent skip, not retried forever")
	assert.Equal(t, 0, retryable)
}

// TestMigrateCPAFieldsToGlobalAttributes_RerunClearsAlreadyLinkedFieldDuplicatedOptions
// covers the actual remediation story for an install that already ran a
// version of this migration that left an already-linked field's own option
// rows in place (doubling every option it serves, since optionOwnerIDs unions
// a linked field's own rows with its template's): clearing this same
// migration's own existing System-key marker and running it again must clean
// up that field too, not just link anything still unlinked. No separate
// migration or marker for it.
func TestMigrateCPAFieldsToGlobalAttributes_RerunClearsAlreadyLinkedFieldDuplicatedOptions(t *testing.T) {
	tests := []struct {
		name    string
		optType model.PropertyFieldType
		options []map[string]any
	}{
		{
			name:    "select",
			optType: model.PropertyFieldTypeSelect,
			options: []map[string]any{{"name": "a"}, {"name": "b"}},
		},
		{
			name:    "multiselect",
			optType: model.PropertyFieldTypeMultiselect,
			options: []map[string]any{{"name": "a"}, {"name": "b"}},
		},
		{
			name:    "rank",
			optType: model.PropertyFieldTypeRank,
			options: []map[string]any{{"name": "a", "rank": 1}, {"name": "b", "rank": 2}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th := setupMigrationTestHelper(t)

			template := seedTemplate(t, th, "roles", tc.optType, model.StringInterface{
				model.PropertyFieldAttributeOptions: tc.options,
			})

			// Simulates the pre-fix broken state directly: a field already
			// linked to its template, still carrying the own option rows the
			// old migration never cleared after linking.
			linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID:       th.CPAGroupID,
				Name:          "roles_linked",
				Type:          tc.optType,
				ObjectType:    model.PropertyFieldObjectTypeUser,
				TargetType:    string(model.PropertyFieldTargetLevelSystem),
				LinkedFieldID: &template.ID,
				Attrs: model.StringInterface{
					model.PropertyFieldAttributeOptions: tc.options,
				},
			})

			// Simulates clearing the migration's own existing marker and
			// letting it run again -- the template is ObjectType=Template, so
			// this migration's own search (ObjectType=User) never sees it and
			// it is left alone regardless.
			migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
			require.NoError(t, err)
			assert.Equal(t, 0, migrated)
			assert.Equal(t, 1, skipped, "already linked, so not re-migrated, but still reached for cleanup")
			assert.Equal(t, 0, retryable)

			names := servedOptionNames(t, th, linked.ID)
			assert.ElementsMatch(t, []string{"a", "b"}, names, "options must now come solely from the template, not doubled by the field's own cleared rows")

			// The template's own options must survive the cleanup: only the
			// linked field's rows are in scope, never the template's.
			assert.Len(t, servedOptionNames(t, th, template.ID), 2)
		})
	}
}

// TestMigrateCPAFieldsToGlobalAttributes_RerunSkipsAlreadyLinkedOptionlessField
// covers the guard on the same rerun path: a linked field of a type that
// carries no options (e.g. text) must not have PermanentDeleteOwnedOptions attempted
// against it at all.
func TestMigrateCPAFieldsToGlobalAttributes_RerunSkipsAlreadyLinkedOptionlessField(t *testing.T) {
	th := setupMigrationTestHelper(t)

	template := seedTemplate(t, th, "department", model.PropertyFieldTypeText, nil)
	linkedText := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:       th.CPAGroupID,
		Name:          "linked_text",
		Type:          model.PropertyFieldTypeText,
		ObjectType:    model.PropertyFieldObjectTypeUser,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &template.ID,
	})

	spy := &optionsCleanupSpyStore{PropertyFieldStore: th.service.fieldStore}
	th.service.fieldStore = spy

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 0, migrated)
	assert.Equal(t, 1, skipped)
	assert.Equal(t, 0, retryable)
	assert.Empty(t, spy.calledFor, "a text field carries no options and must not have PermanentDeleteOwnedOptions attempted against it at all")

	updatedLinkedText, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, linkedText.ID)
	require.NoError(t, err)
	require.NotNil(t, updatedLinkedText.LinkedFieldID)
}

// TestMigrateCPAFieldsToGlobalAttributes_RerunCleanupFailureIsRetryableNotSkipped
// covers the fix for the asymmetry found in review: a PermanentDeleteOwnedOptions
// failure on an already-linked field must count toward retryable, the same way
// the forward-link path already does, so a transient failure doesn't let the
// caller persist the "done" marker with this field's duplication still unfixed.
func TestMigrateCPAFieldsToGlobalAttributes_RerunCleanupFailureIsRetryableNotSkipped(t *testing.T) {
	th := setupMigrationTestHelper(t)

	template := seedTemplate(t, th, "roles", model.PropertyFieldTypeSelect, model.StringInterface{
		model.PropertyFieldAttributeOptions: []map[string]any{{"name": "a"}, {"name": "b"}},
	})
	linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:       th.CPAGroupID,
		Name:          "roles_linked",
		Type:          model.PropertyFieldTypeSelect,
		ObjectType:    model.PropertyFieldObjectTypeUser,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &template.ID,
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: []map[string]any{{"name": "a"}, {"name": "b"}},
		},
	})

	th.service.fieldStore = &optionsCleanupSpyStore{PropertyFieldStore: th.service.fieldStore, failForFieldID: linked.ID}

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 0, migrated)
	assert.Equal(t, 0, skipped, "a failed cleanup must not be counted as skipped -- that would let the caller mark the migration done")
	assert.Equal(t, 1, retryable)
}

// TestMigrateCPAFieldsToGlobalAttributes_RerunLeavesPluginManagedLinkedFieldAlone
// covers a field that is already linked AND excluded from migration for an
// unrelated reason (plugin-managed here; protected and owner-managed are the
// same shape via isPlainCPAField): being linked and ineligible at the same
// time does not mean this migration linked it, so its own options are not
// this migration's to clear.
func TestMigrateCPAFieldsToGlobalAttributes_RerunLeavesPluginManagedLinkedFieldAlone(t *testing.T) {
	th := setupMigrationTestHelper(t)

	template := seedTemplate(t, th, "roles", model.PropertyFieldTypeSelect, model.StringInterface{
		model.PropertyFieldAttributeOptions: []map[string]any{{"name": "a"}, {"name": "b"}},
	})
	linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:       th.CPAGroupID,
		Name:          "roles_plugin_linked",
		Type:          model.PropertyFieldTypeSelect,
		ObjectType:    model.PropertyFieldObjectTypeUser,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &template.ID,
		Attrs: model.StringInterface{
			model.PropertyAttrsSourcePluginID:   "com.mattermost.some-plugin",
			model.PropertyFieldAttributeOptions: []map[string]any{{"name": "x"}, {"name": "y"}},
		},
	})

	spy := &optionsCleanupSpyStore{PropertyFieldStore: th.service.fieldStore}
	th.service.fieldStore = spy

	migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 0, migrated)
	assert.Equal(t, 1, skipped)
	assert.Equal(t, 0, retryable)
	assert.NotContains(t, spy.calledFor, linked.ID, "a plugin-managed field must never have its own options cleared, even if it happens to already be linked")

	// The field is (incidentally, for this fixture) also linked, so its
	// effective option set includes the template's inherited "a"/"b" too --
	// the assertion above (PermanentDeleteOwnedOptions never called for this
	// field) is what actually proves its own rows were left alone.
	names := servedOptionNames(t, th, linked.ID)
	assert.Subset(t, names, []string{"x", "y"}, "the plugin-owned field's own options must survive untouched")
}

// TestCPAMigrationAfterBackfillMatchesLinkFirst covers an unlicensed first
// boot: the CPA migration skips without its marker, the permissions backfill
// converts the still-unlinked field, and a later licensed boot links a field
// that already carries permissions. The result must match the licensed order,
// where the backfill converts the field already linked to its template.
func TestCPAMigrationAfterBackfillMatchesLinkFirst(t *testing.T) {
	member := model.PermissionLevelMember
	sysadmin := model.PermissionLevelSysadmin
	options := []map[string]any{{"name": "a"}, {"name": "b"}}

	tests := []struct {
		name    string
		optType model.PropertyFieldType
		attrs   model.StringInterface
	}{
		{"plain select", model.PropertyFieldTypeSelect, model.StringInterface{}},
		{"plain multiselect", model.PropertyFieldTypeMultiselect, model.StringInterface{}},
		{"ldap-synced text", model.PropertyFieldTypeText, model.StringInterface{model.PropertyFieldAttrLDAP: "dept"}},
		{"saml-synced text", model.PropertyFieldTypeText, model.StringInterface{model.PropertyFieldAttrSAML: "dept"}},
		{"admin-managed text", model.PropertyFieldTypeText, model.StringInterface{model.PropertyFieldAttrManaged: "admin"}},
	}

	linkedPermissions := func(t *testing.T, optType model.PropertyFieldType, attrs model.StringInterface, backfillFirst bool) *model.Permissions {
		th := setupMigrationTestHelper(t)
		seededAttrs := maps.Clone(attrs)
		if optType.SupportsOptions() {
			seededAttrs[model.PropertyFieldAttributeOptions] = options
		}
		seeded := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:           th.CPAGroupID,
			Name:              "roles",
			Type:              optType,
			ObjectType:        model.PropertyFieldObjectTypeUser,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			PermissionField:   &sysadmin,
			PermissionValues:  &member,
			PermissionOptions: &sysadmin,
			Attrs:             seededAttrs,
		})

		if backfillFirst {
			_, _, _, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
			require.NoError(t, err)
		}
		migrated, _, _, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		require.Equal(t, 1, migrated)
		_, _, _, err = th.service.MigrateBackfillPropertyPermissions(th.Context)
		require.NoError(t, err)

		linked, err := th.service.getPropertyField(th.Context, th.CPAGroupID, seeded.ID)
		require.NoError(t, err)
		require.NotNil(t, linked.LinkedFieldID)
		require.NotNil(t, linked.Permissions)
		return linked.Permissions
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			linkFirst := linkedPermissions(t, tc.optType, tc.attrs, false)
			backfillFirst := linkedPermissions(t, tc.optType, tc.attrs, true)
			assert.Equal(t, linkFirst, backfillFirst)
		})
	}

	t.Run("permissions changed since the backfill are left unlinked", func(t *testing.T) {
		th := setupMigrationTestHelper(t)
		seeded := seedCPAField(t, th, "department", model.StringInterface{})
		_, _, _, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
		require.NoError(t, err)

		authored, err := th.service.getPropertyField(th.Context, th.CPAGroupID, seeded.ID)
		require.NoError(t, err)
		authored.Permissions.Restrictions.Value.Read = model.PermissionLevelAdmin
		_, _, _, err = th.service.updatePropertyFields(th.Context, th.CPAGroupID, []*model.PropertyField{authored})
		require.NoError(t, err)

		migrated, skipped, retryable, err := th.service.MigrateCPAFieldsToGlobalAttributes(th.Context)
		require.NoError(t, err)
		assert.Equal(t, 0, migrated)
		assert.Equal(t, 1, skipped)
		assert.Equal(t, 0, retryable)

		stored, err := th.service.getPropertyField(th.Context, th.CPAGroupID, seeded.ID)
		require.NoError(t, err)
		assert.Nil(t, stored.LinkedFieldID)
		assert.Equal(t, model.PermissionLevelAdmin, stored.Permissions.Restrictions.TierFor(model.PropertyActionValueRead))
	})
}

// servedOptionNames lists fieldID's options as a member reads them at runtime:
// after the permissions backfill, which startup runs straight after this
// migration, has converted the fields the migration left without one.
func servedOptionNames(t *testing.T, th *TestHelper, fieldID string) []string {
	t.Helper()
	_, _, _, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
	require.NoError(t, err)

	page, err := th.service.GetFieldOptions(RequestContextWithCallerID(th.Context, model.NewId()), th.CPAGroupID, fieldID, 0, "", 100)
	require.NoError(t, err)
	names := make([]string, 0, len(page.Options))
	for _, option := range page.Options {
		names = append(names, option.Name)
	}
	return names
}

// createLegacyPropertyField creates field through the service and then strips
// off the Permissions the create path now defaults onto every PSAv2/v3 field,
// leaving a legacy-shaped row for convertBatch/MigrateBackfillPropertyPermissions
// to convert. Routing the strip back through CreatePropertyField would just
// re-default it, so this writes the stripped field straight through the store
// instead; a nil expectedUpdateAts skips the optimistic-concurrency check, so
// this is a plain overwrite.
func createLegacyPropertyField(t *testing.T, th *TestHelper, rctx request.CTX, field *model.PropertyField) *model.PropertyField {
	t.Helper()
	created, err := th.service.CreatePropertyField(rctx, field)
	require.NoError(t, err)

	created.Permissions = nil
	_, err = th.service.fieldStore.Update(created.GroupID, []*model.PropertyField{created}, nil)
	require.NoError(t, err)

	return created
}

// requireWarnLogged flushes th's logger and asserts buffer holds a warn entry
// whose message contains substr.
func requireWarnLogged(t *testing.T, th *TestHelper, buffer *mlog.Buffer, substr string) {
	t.Helper()
	logger, ok := th.Context.Logger().(*mlog.Logger)
	require.True(t, ok)
	require.NoError(t, logger.Flush())

	logOutput := buffer.String()
	found := false
	for _, e := range testlib.ParseLogEntries(t, strings.NewReader(logOutput)) {
		if strings.Contains(e.Msg, substr) {
			found = true
			break
		}
	}
	assert.True(t, found, "expected a warn log entry containing %q, got: %s", substr, logOutput)
}

func TestPermissionsBackfillConvertBatch(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	accessControlGroupID := th.CPAGroupID

	t.Run("a field already carrying Permissions is left alone", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "already-converted",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{
					Field:  model.WriteOnly{Write: model.PermissionLevelAdmin},
					Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelAdmin},
					Value:  model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelMember},
				},
				Grants: []model.Grant{},
			},
		})
		require.NoError(t, err)
		before := field.Permissions

		b := newPermissionsBackfill(th.service, accessControlGroupID)
		converted, failed := b.convertBatch(th.Context, []*model.PropertyField{field})
		require.Zero(t, failed)
		assert.Empty(t, converted)
		assert.Equal(t, before, field.Permissions)
	})

	t.Run("access_control shared_only with a source plugin converts to masked; the same attrs elsewhere convert write levels only", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "test-plugin" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
		rctxPlugin := RequestContextWithCallerID(th.Context, "test-plugin")

		acField := createLegacyPropertyField(t, th, rctxPlugin, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "masked-field",
			Type:       model.PropertyFieldTypeSelect,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyAttrsAccessMode: model.PropertyAccessModeSharedOnly,
				model.PropertyAttrsProtected:  true,
			},
		})

		otherGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		adminLevel := model.PermissionLevelAdmin
		memberLevel := model.PermissionLevelMember
		// Straight to the store, not through the service: shared_only paired with
		// a member-writable permission_values is a combination the legacy
		// access-mode validator refuses, and that validator reaches this group
		// now. Rows in exactly that shape predate the validator and are what the
		// backfill exists to convert, so the fixture has to be able to hold one.
		// A direct write also leaves Permissions nil, so nothing needs stripping.
		otherField := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:           otherGroup.ID,
			Name:              "shared-only-elsewhere",
			Type:              model.PropertyFieldTypeSelect,
			ObjectType:        model.PropertyFieldObjectTypeUser,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			PermissionField:   &adminLevel,
			PermissionValues:  &memberLevel,
			PermissionOptions: &memberLevel,
			// Attrs were never enforced outside access_control, so the same
			// shared_only + protected + source plugin combination here must not
			// produce a masked object or narrow a read.
			Attrs: model.StringInterface{
				model.PropertyAttrsAccessMode:     model.PropertyAccessModeSharedOnly,
				model.PropertyAttrsProtected:      true,
				model.PropertyAttrsSourcePluginID: "test-plugin",
			},
		})

		b := newPermissionsBackfill(th.service, accessControlGroupID)
		converted, failed := b.convertBatch(th.Context, []*model.PropertyField{acField, otherField})
		require.Zero(t, failed)
		require.Len(t, converted, 2)

		require.NotNil(t, acField.Permissions)
		require.NotNil(t, acField.Permissions.Masking)
		assert.Contains(t, acField.Permissions.Masking.Except, model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "test-plugin"})

		require.NotNil(t, otherField.Permissions)
		assert.Nil(t, otherField.Permissions.Masking)
		assert.Equal(t, model.PermissionLevelEveryone, otherField.Permissions.Restrictions.Value.Read)
		assert.Equal(t, model.PermissionLevelEveryone, otherField.Permissions.Restrictions.Option.Read)
		assert.Equal(t, model.PermissionLevelAdmin, otherField.Permissions.Restrictions.Field.Write)
		assert.Equal(t, model.PermissionLevelMember, otherField.Permissions.Restrictions.Value.Write)
		assert.Equal(t, model.PermissionLevelMember, otherField.Permissions.Restrictions.Option.Write)
		// Neither the source plugin nor the protected attr becomes a grant here;
		// only the wildcard every plugin already had access through.
		assert.Equal(t, []model.Grant{{
			Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "*"},
			Allow:    []string{model.PropertyActionFieldWrite, model.PropertyActionOptionRead, model.PropertyActionOptionWrite, model.PropertyActionValueRead, model.PropertyActionValueWrite},
		}}, otherField.Permissions.Grants)
	})

	t.Run("two fields linked to one template read that template once", func(t *testing.T) {
		template, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "shared-template",
			Type:       model.PropertyFieldTypeSelect,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		require.NoError(t, err)

		newLinked := func(name string) *model.PropertyField {
			return createLegacyPropertyField(t, th, th.Context, &model.PropertyField{
				GroupID:       th.CPAGroupID,
				Name:          name,
				Type:          model.PropertyFieldTypeText,
				ObjectType:    model.PropertyFieldObjectTypeUser,
				TargetType:    string(model.PropertyFieldTargetLevelSystem),
				LinkedFieldID: &template.ID,
			})
		}
		linked1 := newLinked("linked-1")
		linked2 := newLinked("linked-2")

		counter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = counter
		t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })

		b := newPermissionsBackfill(th.service, accessControlGroupID)
		converted, failed := b.convertBatch(th.Context, []*model.PropertyField{linked1, linked2})
		require.Zero(t, failed)
		assert.Len(t, converted, 2)
		assert.Equal(t, 1, counter.gets)
	})

	t.Run("a linked field whose template is unmasked but which is itself shared_only closes read access, with one warn line", func(t *testing.T) {
		template, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "unmasked-template",
			Type:       model.PropertyFieldTypeSelect,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		require.NoError(t, err)

		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "test-plugin" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
		rctxPlugin := RequestContextWithCallerID(th.Context, "test-plugin")

		linked := createLegacyPropertyField(t, th, rctxPlugin, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "linked-shared-only",
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &template.ID,
			Attrs: model.StringInterface{
				// The template is unprotected, so validateAndInheritLinkedFieldSecurity
				// leaves these alone rather than overwriting them from the template.
				model.PropertyAttrsAccessMode: model.PropertyAccessModeSharedOnly,
				model.PropertyAttrsProtected:  true,
			},
		})

		buffer := captureMaskingFailureLog(t, th)

		b := newPermissionsBackfill(th.service, accessControlGroupID)
		converted, failed := b.convertBatch(th.Context, []*model.PropertyField{linked})
		require.Zero(t, failed)
		require.Len(t, converted, 1)

		require.NotNil(t, linked.Permissions)
		assert.Nil(t, linked.Permissions.Masking)
		assert.Equal(t, model.PermissionLevelNone, linked.Permissions.Restrictions.Value.Read)
		assert.Equal(t, model.PermissionLevelNone, linked.Permissions.Restrictions.Option.Read)

		requireWarnLogged(t, th, buffer, "shared_only access mode to no read access")
	})
}

// TestWarnIfMaskedTemplateHasWritableHoldings covers the backfill's warning
// for a masked template whose holdings field its members can already write.
func TestWarnIfMaskedTemplateHasWritableHoldings(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)

	template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:    th.CPAGroupID,
		Name:       "MaskedTemplate-" + model.NewId(),
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeTemplate,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	template.Permissions = &model.Permissions{Masking: &model.Masking{}}
	updated, err := th.dbStore.PropertyField().Update(th.CPAGroupID, []*model.PropertyField{template}, nil)
	require.NoError(t, err)
	template = updated[0]

	// A member-writable holdings field, seeded straight through the store -- the
	// service's create/update gates would refuse it, which is the whole point.
	linkedID := template.ID
	th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:       th.CPAGroupID,
		Name:          "WritableHoldings-" + model.NewId(),
		Type:          model.PropertyFieldTypeText,
		ObjectType:    model.PropertyFieldObjectTypeUser,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &linkedID,
		Permissions: &model.Permissions{
			Restrictions: &model.Restrictions{Value: model.ReadWrite{Write: model.PermissionLevelMember}},
		},
	})

	buffer := captureMaskingFailureLog(t, th)
	b := newPermissionsBackfill(th.service, th.CPAGroupID)
	b.warnAboutMaskedTemplate(th.Context, template, template.Permissions, true)
	requireWarnLogged(t, th, buffer, "widen their own masked view")
}

// requireWarnNotLogged flushes th's logger and asserts buffer holds no warn
// entry whose message contains substr.
func requireWarnNotLogged(t *testing.T, th *TestHelper, buffer *mlog.Buffer, substr string) {
	t.Helper()
	logger, ok := th.Context.Logger().(*mlog.Logger)
	require.True(t, ok)
	require.NoError(t, logger.Flush())

	logOutput := buffer.String()
	for _, e := range testlib.ParseLogEntries(t, strings.NewReader(logOutput)) {
		assert.NotContains(t, e.Msg, substr, "unexpected warn log entry, full log: %s", logOutput)
	}
}

func TestWarnIfMaskedTemplateHoldingsTheBackfillCloses(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)

	template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:    th.CPAGroupID,
		Name:       "MaskedTemplate-" + model.NewId(),
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeTemplate,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	template.Permissions = &model.Permissions{Masking: &model.Masking{}}
	updated, err := th.dbStore.PropertyField().Update(th.CPAGroupID, []*model.PropertyField{template}, nil)
	require.NoError(t, err)
	template = updated[0]

	// A holdings field the backfill has not reached yet: no Permissions object,
	// so the store keeps the legacy column exactly as submitted, and the
	// protected attr is what drives the conversion's value.write to none.
	linkedID := template.ID
	member := model.PermissionLevelMember
	th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:          th.CPAGroupID,
		Name:             "ProtectedHoldings-" + model.NewId(),
		Type:             model.PropertyFieldTypeText,
		ObjectType:       model.PropertyFieldObjectTypeUser,
		TargetType:       string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID:    &linkedID,
		Attrs:            model.StringInterface{model.PropertyAttrsProtected: true},
		PermissionValues: &member,
	})

	buffer := captureMaskingFailureLog(t, th)
	b := newPermissionsBackfill(th.service, th.CPAGroupID)
	b.warnAboutMaskedTemplate(th.Context, template, template.Permissions, true)
	requireWarnNotLogged(t, th, buffer, "widen their own masked view")
}

// TestMigrateBackfillPropertyPermissions_Paging covers the driver on top of
// convertBatch: paging across groups with one cursor, and idempotency on a
// second run.
func TestMigrateBackfillPropertyPermissions_Paging(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	otherGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)

	// Small enough that four fields need several pages, so a bug that only
	// walks the first page would still fail this test.
	orig := propertyPermissionsBackfillPageSize
	propertyPermissionsBackfillPageSize = 1
	t.Cleanup(func() { propertyPermissionsBackfillPageSize = orig })

	newField := func(groupID, name string) *model.PropertyField {
		return createLegacyPropertyField(t, th, th.Context, &model.PropertyField{
			GroupID:    groupID,
			Name:       name,
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
	}

	fields := []*model.PropertyField{
		newField(th.CPAGroupID, "cpa-one"),
		newField(th.CPAGroupID, "cpa-two"),
		newField(otherGroup.ID, "other-one"),
		newField(otherGroup.ID, "other-two"),
	}

	converted, skipped, _, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
	require.NoError(t, err)
	assert.Equal(t, len(fields), converted)
	assert.Equal(t, 0, skipped)

	for _, field := range fields {
		updated, getErr := th.service.GetPropertyField(th.Context, field.GroupID, field.ID)
		require.NoError(t, getErr)
		assert.NotNil(t, updated.Permissions)
	}

	stored := map[string]int64{}
	for _, field := range fields {
		updated, getErr := th.dbStore.PropertyField().Get(th.Context, field.GroupID, field.ID)
		require.NoError(t, getErr)
		stored[field.ID] = updated.UpdateAt
	}

	// A re-run must not even read a field already converted, let alone revert
	// or reconvert it.
	converted, skipped, _, err = th.service.MigrateBackfillPropertyPermissions(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 0, converted)
	assert.Equal(t, 0, skipped)

	for _, field := range fields {
		updated, getErr := th.dbStore.PropertyField().Get(th.Context, field.GroupID, field.ID)
		require.NoError(t, getErr)
		assert.Equal(t, stored[field.ID], updated.UpdateAt, "a converted field must not be written again")
	}
}

// TestMigrateBackfillPropertyPermissions_OversizedOptions pins the same
// regression as TestOptionsOmitted_DisplayNameBackfill for this backfill: it
// writes every field it touches back to the store, so it is the one place a
// lost withheld-options marker would show up as deleted options.
func TestMigrateBackfillPropertyPermissions_OversizedOptions(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)

	field := createLegacyPropertyField(t, th, th.Context, &model.PropertyField{
		GroupID:    th.CPAGroupID,
		Name:       "oversized_select",
		Type:       model.PropertyFieldTypeSelect,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: oversizedOptions(false),
		},
	})
	// A field with no permissions object is refused at the hook, so read
	// through the store accessor the backfill itself uses to see what was
	// persisted, same as the check after MigrateBackfillPropertyPermissions.
	before, err := th.service.getPropertyField(th.Context, th.CPAGroupID, field.ID)
	require.NoError(t, err)
	requireOptionsWithheld(t, before)

	converted, skipped, _, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, converted)
	assert.Equal(t, 0, skipped)

	// After conversion the field carries Permissions, so a hooked read
	// withholds options via HideOptions — a different reason than the one
	// under test. Read through the store accessor the backfill uses to see
	// what was persisted.
	updated, err := th.service.getPropertyField(th.Context, th.CPAGroupID, field.ID)
	require.NoError(t, err)
	assert.NotNil(t, updated.Permissions)
	requireOptionsWithheld(t, updated)
}

// TestMigrateBackfillPropertyPermissions_LinkedFieldInheritsTemplateMasking
// converts a template and a field linked to it in the same run, which writes
// both through one updatePropertyFields call for their shared group. That is
// the path where a linked field's own row could be stomped by whatever the
// store propagates from the template's row changing alongside it.
func TestMigrateBackfillPropertyPermissions_LinkedFieldInheritsTemplateMasking(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)

	th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "test-plugin" })
	t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
	rctxPlugin := RequestContextWithCallerID(th.Context, "test-plugin")

	template := createLegacyPropertyField(t, th, rctxPlugin, &model.PropertyField{
		GroupID:    th.CPAGroupID,
		Name:       "masked-template",
		Type:       model.PropertyFieldTypeSelect,
		ObjectType: model.PropertyFieldObjectTypeTemplate,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyAttrsAccessMode: model.PropertyAccessModeSharedOnly,
			model.PropertyAttrsProtected:  true,
		},
	})

	// Created straight through the store, bypassing the service: template has
	// already been stripped back to a legacy-shaped row with no Permissions,
	// which the create-time gate on a linked field can only read as "nothing
	// declared yet" -- not yet backfilled is not a state any caller's create
	// request can reach in production, since the startup backfill always runs
	// first, so there is nothing for the gate to authorize against here either.
	linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:       th.CPAGroupID,
		Name:          "linked-field",
		Type:          model.PropertyFieldTypeText,
		ObjectType:    model.PropertyFieldObjectTypeUser,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &template.ID,
	})

	converted, skipped, _, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 2, converted)
	assert.Equal(t, 0, skipped)

	updatedTemplate, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, template.ID)
	require.NoError(t, err)
	require.NotNil(t, updatedTemplate.Permissions)
	assert.NotNil(t, updatedTemplate.Permissions.Masking)

	updatedLinked, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, linked.ID)
	require.NoError(t, err)
	require.NotNil(t, updatedLinked.Permissions)
	assert.Nil(t, updatedLinked.Permissions.Masking)
}

func grantAllowFor(t *testing.T, p *model.Permissions, ownerType, ownerID string) []string {
	t.Helper()
	require.NotNil(t, p)
	for _, grant := range p.Grants {
		if grant.Type == ownerType && grant.ID == ownerID {
			return grant.Allow
		}
	}
	require.FailNowf(t, "missing grant", "no grant for %s %s", ownerType, ownerID)
	return nil
}

// TestMigrateBackfillPropertyPermissions_LinkedFieldDropsOptionReadGrant
// is the startup write: a linked field cannot grant read of the template's
// option scheme, and PropertyField.IsValid refuses the row if conversion
// leaves option.read on that grant. A model unit test would miss that write.
func TestMigrateBackfillPropertyPermissions_LinkedFieldDropsOptionReadGrant(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)

	// A plugin owner: a user owner converts to no grant at all.
	const ownerID = "owner-plugin"
	owners := []model.PropertyOwner{{Type: model.PropertyOwnerTypePlugin, ID: ownerID}}

	template := createLegacyPropertyField(t, th, th.Context, &model.PropertyField{
		GroupID:    th.CPAGroupID,
		Name:       "owned-template",
		Type:       model.PropertyFieldTypeSelect,
		ObjectType: model.PropertyFieldObjectTypeTemplate,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyAttrsOwners: owners,
		},
	})

	// The template is a stripped legacy-shaped row with no Permissions. The
	// create-time gate on a linked field reads that as nothing declared yet,
	// which no production create can reach — the startup backfill always
	// runs first — so there is nothing for the gate to authorize against.
	linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:       th.CPAGroupID,
		Name:          "owned-linked-field",
		Type:          model.PropertyFieldTypeText,
		ObjectType:    model.PropertyFieldObjectTypeUser,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &template.ID,
		Attrs: model.StringInterface{
			model.PropertyAttrsOwners: owners,
		},
	})

	converted, skipped, _, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 2, converted)
	assert.Equal(t, 0, skipped)

	updatedTemplate, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, template.ID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{
		model.PropertyActionFieldWrite,
		model.PropertyActionOptionRead,
		model.PropertyActionOptionWrite,
		model.PropertyActionValueRead,
		model.PropertyActionValueWrite,
	}, grantAllowFor(t, updatedTemplate.Permissions, model.PropertyOwnerTypePlugin, ownerID))

	updatedLinked, err := th.service.GetPropertyField(th.Context, th.CPAGroupID, linked.ID)
	require.NoError(t, err)
	linkedAllow := grantAllowFor(t, updatedLinked.Permissions, model.PropertyOwnerTypePlugin, ownerID)
	assert.NotContains(t, linkedAllow, model.PropertyActionOptionRead)
	assert.ElementsMatch(t, []string{
		model.PropertyActionFieldWrite,
		model.PropertyActionOptionWrite,
		model.PropertyActionValueRead,
		model.PropertyActionValueWrite,
	}, linkedAllow)
}

// TestMigrateBackfillPropertyPermissionsSkipsFieldsThatFailToConvert covers
// data the conversion can't turn into a valid permissions object. Each such
// field is logged and left without one, which the hook treats as refusing
// everyone, and the run carries on: a field beside it in the same group and
// page still converts.
func TestMigrateBackfillPropertyPermissionsSkipsFieldsThatFailToConvert(t *testing.T) {
	member := model.PermissionLevelMember
	none := model.PermissionLevelNone
	pluginOwnedSharedOnly := func() model.StringInterface {
		return model.StringInterface{
			model.PropertyAttrsProtected:      true,
			model.PropertyAttrsSourcePluginID: "some-plugin",
			model.PropertyAttrsAccessMode:     model.PropertyAccessModeSharedOnly,
		}
	}

	tests := []struct {
		name string
		// seed stores the fields under test and returns the ones that may be
		// left unconverted; wantFailed of them must be.
		seed       func(t *testing.T, th *TestHelper) []string
		wantFailed int
	}{
		{
			name: "a protected shared_only channel field, which has no field to mask by",
			seed: func(t *testing.T, th *TestHelper) []string {
				field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
					GroupID: th.CPAGroupID, Name: "Channel-" + model.NewId(), Type: model.PropertyFieldTypeText,
					ObjectType: model.PropertyFieldObjectTypeChannel, TargetType: string(model.PropertyFieldTargetLevelSystem),
					Protected: true, PermissionField: &none, PermissionValues: &none, PermissionOptions: &none,
					Attrs: pluginOwnedSharedOnly(),
				})
				return []string{field.ID}
			},
			wantFailed: 1,
		},
		{
			name: "a linked field whose template was soft-deleted",
			seed: func(t *testing.T, th *TestHelper) []string {
				template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
					GroupID: th.CPAGroupID, Name: "Template-" + model.NewId(), Type: model.PropertyFieldTypeText,
					ObjectType: model.PropertyFieldObjectTypeTemplate, TargetType: string(model.PropertyFieldTargetLevelSystem),
					PermissionField: &member, PermissionValues: &member, PermissionOptions: &member,
				})
				linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
					GroupID: th.CPAGroupID, Name: "Linked-" + model.NewId(), Type: model.PropertyFieldTypeText,
					ObjectType: model.PropertyFieldObjectTypeUser, TargetType: string(model.PropertyFieldTargetLevelSystem),
					LinkedFieldID: &template.ID, PermissionField: &member, PermissionValues: &member, PermissionOptions: &member,
				})
				require.NoError(t, th.dbStore.PropertyField().Delete(th.CPAGroupID, template.ID))
				return []string{linked.ID}
			},
			wantFailed: 1,
		},
		{
			name: "a linked field whose template no longer exists",
			seed: func(t *testing.T, th *TestHelper) []string {
				missing := model.NewId()
				linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
					GroupID: th.CPAGroupID, Name: "Linked-" + model.NewId(), Type: model.PropertyFieldTypeText,
					ObjectType: model.PropertyFieldObjectTypeUser, TargetType: string(model.PropertyFieldTargetLevelSystem),
					LinkedFieldID: &missing, PermissionField: &member, PermissionValues: &member, PermissionOptions: &member,
				})
				return []string{linked.ID}
			},
			wantFailed: 1,
		},
		{
			// Whichever of the two is written second is refused: the template's
			// masking would read holdings from a field its members can write.
			name: "a member-writable linked field under a template that became shared_only",
			seed: func(t *testing.T, th *TestHelper) []string {
				template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
					GroupID: th.CPAGroupID, Name: "Template-" + model.NewId(), Type: model.PropertyFieldTypeText,
					ObjectType: model.PropertyFieldObjectTypeTemplate, TargetType: string(model.PropertyFieldTargetLevelSystem),
					Protected: true, PermissionField: &none, PermissionValues: &none, PermissionOptions: &none,
					Attrs: pluginOwnedSharedOnly(),
				})
				linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
					GroupID: th.CPAGroupID, Name: "Linked-" + model.NewId(), Type: model.PropertyFieldTypeText,
					ObjectType: model.PropertyFieldObjectTypeUser, TargetType: string(model.PropertyFieldTargetLevelSystem),
					LinkedFieldID: &template.ID, PermissionField: &member, PermissionValues: &member, PermissionOptions: &member,
					Attrs: model.StringInterface{model.PropertyAttrsSourcePluginID: "some-plugin"},
				})
				return []string{template.ID, linked.ID}
			},
			wantFailed: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			th := Setup(t).RegisterCPAPropertyGroup(t)
			candidates := tt.seed(t, th)
			healthy := th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID: th.CPAGroupID, Name: "Healthy-" + model.NewId(), Type: model.PropertyFieldTypeText,
				ObjectType: model.PropertyFieldObjectTypeUser, TargetType: string(model.PropertyFieldTargetLevelSystem),
				PermissionField: &member, PermissionValues: &member, PermissionOptions: &member,
			})

			_, _, failed, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
			require.NoError(t, err)
			assert.Equal(t, tt.wantFailed, failed)

			unconverted := 0
			for _, id := range candidates {
				stored, getErr := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, id)
				require.NoError(t, getErr)
				if stored.Permissions == nil {
					unconverted++
				}
			}
			assert.Equal(t, tt.wantFailed, unconverted, "each failed field must be left without a permissions object")

			stored, getErr := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, healthy.ID)
			require.NoError(t, getErr)
			assert.NotNil(t, stored.Permissions, "a field beside a failing one must still convert")

			// The failures are retried on the next run and fail the same way,
			// without stopping it.
			_, _, failedAgain, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
			require.NoError(t, err)
			assert.Equal(t, tt.wantFailed, failedAgain)
		})
	}
}

// TestMigrateBackfillPropertyPermissionsLeavesVersion1GroupsAlone covers a
// database created by 11.7: a group that existed then is at version 1 after
// the upgrade, but a plugin could have put fields with an ObjectType in it.
// Converting one would fail the group version check on every startup, and the
// hook doesn't enforce the group anyway, so the backfill doesn't read it.
func TestMigrateBackfillPropertyPermissionsLeavesVersion1GroupsAlone(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	v1Group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)
	member := model.PermissionLevelMember

	v1Field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID: v1Group.ID, Name: "V1-" + model.NewId(), Type: model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser, TargetType: string(model.PropertyFieldTargetLevelSystem),
		PermissionField: &member, PermissionValues: &member, PermissionOptions: &member,
	})
	require.Nil(t, v1Field.Permissions)
	v2Field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID: th.CPAGroupID, Name: "V2-" + model.NewId(), Type: model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser, TargetType: string(model.PropertyFieldTargetLevelSystem),
		PermissionField: &member, PermissionValues: &member, PermissionOptions: &member,
	})

	converted, skipped, failed, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, converted)
	assert.Equal(t, 0, skipped, "a field in a version 1 group must not be read at all")
	assert.Equal(t, 0, failed)

	storedV1, err := th.dbStore.PropertyField().Get(th.Context, v1Group.ID, v1Field.ID)
	require.NoError(t, err)
	assert.Nil(t, storedV1.Permissions)
	assert.Equal(t, v1Field.UpdateAt, storedV1.UpdateAt, "the version 1 field must not be written")

	storedV2, err := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, v2Field.ID)
	require.NoError(t, err)
	assert.NotNil(t, storedV2.Permissions, "a field in a version 2 group in the same run must still convert")
}

// fetchedFieldsSpyStore wraps a real store.PropertyFieldStore and records the
// ID of every field a listing the backfill could page through returns.
type fetchedFieldsSpyStore struct {
	store.PropertyFieldStore
	fetched map[string]bool
}

func (s *fetchedFieldsSpyStore) record(fields []*model.PropertyField) {
	for _, field := range fields {
		s.fetched[field.ID] = true
	}
}

func (s *fetchedFieldsSpyStore) SearchPropertyFields(rctx request.CTX, opts model.PropertyFieldSearchOpts) ([]*model.PropertyField, error) {
	fields, err := s.PropertyFieldStore.SearchPropertyFields(rctx, opts)
	s.record(fields)
	return fields, err
}

func (s *fetchedFieldsSpyStore) GetFieldsMissingPermissions(rctx request.CTX, cursor model.PropertyFieldSearchCursor, perPage int) ([]*model.PropertyField, error) {
	fields, err := s.PropertyFieldStore.GetFieldsMissingPermissions(rctx, cursor, perPage)
	s.record(fields)
	return fields, err
}

// TestMigrateBackfillPropertyPermissions_ReadsOnlyFieldsMissingPermissions
// pins the selection the backfill runs on every startup: a field that already
// carries a permissions object is not read, so a startup with nothing to
// convert does not page through every field.
func TestMigrateBackfillPropertyPermissions_ReadsOnlyFieldsMissingPermissions(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)

	alreadyConverted, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    th.CPAGroupID,
		Name:       "already-converted",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	require.NoError(t, err)
	require.NotNil(t, alreadyConverted.Permissions)

	unconverted := createLegacyPropertyField(t, th, th.Context, &model.PropertyField{
		GroupID:    th.CPAGroupID,
		Name:       "unconverted",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})

	spy := &fetchedFieldsSpyStore{PropertyFieldStore: th.service.fieldStore, fetched: map[string]bool{}}
	th.service.fieldStore = spy

	converted, skipped, failed, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, converted)
	assert.Equal(t, 0, skipped)
	assert.Equal(t, 0, failed)

	assert.True(t, spy.fetched[unconverted.ID], "the field with no permissions object must be read")
	assert.False(t, spy.fetched[alreadyConverted.ID], "a field that already carries a permissions object must not be read")

	stored, err := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, alreadyConverted.ID)
	require.NoError(t, err)
	assert.Equal(t, alreadyConverted.UpdateAt, stored.UpdateAt, "a field that already carries a permissions object must not be written")

	stored, err = th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, unconverted.ID)
	require.NoError(t, err)
	assert.NotNil(t, stored.Permissions)
}

// editBeforeReReadStore wraps a real store.PropertyFieldStore and, the first
// time GetMany is asked for a specific field ID, fires a caller-supplied
// trigger before the read -- simulating a node still on a release that
// predates the permissions object committing a legacy edit to that row after
// the backfill scanned it, but before the write re-reads it.
type editBeforeReReadStore struct {
	store.PropertyFieldStore
	fieldID string
	trigger func()
	fired   bool
}

func (s *editBeforeReReadStore) GetMany(rctx request.CTX, groupID string, ids []string) ([]*model.PropertyField, error) {
	if !s.fired && slices.Contains(ids, s.fieldID) {
		s.fired = true
		s.trigger()
	}
	return s.PropertyFieldStore.GetMany(rctx, groupID, ids)
}

// TestMigrateBackfillPropertyPermissions_ConcurrentLegacyEditIsNotOverwritten
// covers a rolling upgrade: an old node edits a field the backfill has already
// read. Writing the conversion of the copy it read would revert that edit, so
// the field is left unconverted, and the next startup converts what the edit
// left in place.
func TestMigrateBackfillPropertyPermissions_ConcurrentLegacyEditIsNotOverwritten(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)

	raced := createLegacyPropertyField(t, th, th.Context, &model.PropertyField{
		GroupID:    th.CPAGroupID,
		Name:       "raced",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	// In the same group and page, so it is written in the same batch as the
	// raced field, which the conflict must not hold back.
	neighbour := createLegacyPropertyField(t, th, th.Context, &model.PropertyField{
		GroupID:    th.CPAGroupID,
		Name:       "neighbour",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})

	realStore := th.service.fieldStore
	th.service.fieldStore = &editBeforeReReadStore{
		PropertyFieldStore: realStore,
		fieldID:            raced.ID,
		trigger: func() {
			// UpdateAt has millisecond resolution: an edit in the same
			// millisecond as the row it replaces is indistinguishable from it.
			time.Sleep(2 * time.Millisecond)
			current, getErr := realStore.Get(th.Context, th.CPAGroupID, raced.ID)
			require.NoError(t, getErr)
			require.Nil(t, current.Permissions)
			current.Name = "raced_renamed_by_old_node"
			_, updateErr := realStore.Update(th.CPAGroupID, []*model.PropertyField{current}, nil)
			require.NoError(t, updateErr)
		},
	}

	buffer := captureMaskingFailureLog(t, th)
	converted, skipped, failed, err := th.service.MigrateBackfillPropertyPermissions(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, converted, "the neighbour must still convert")
	assert.Equal(t, 1, skipped, "a field that changed since it was read is left for the next startup")
	assert.Equal(t, 0, failed, "a field that changed since it was read has not failed to convert")
	requireWarnLogged(t, th, buffer, "changed since it was read")

	stored, err := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, raced.ID)
	require.NoError(t, err)
	assert.Equal(t, "raced_renamed_by_old_node", stored.Name, "the concurrent edit must not be overwritten")
	assert.Nil(t, stored.Permissions, "the field must be left unconverted for the next startup")

	stored, err = th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, neighbour.ID)
	require.NoError(t, err)
	assert.NotNil(t, stored.Permissions)

	// The edit only races the first run; the next startup converts the field
	// as the edit left it.
	th.service.fieldStore = realStore

	converted, skipped, failed, err = th.service.MigrateBackfillPropertyPermissions(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, converted)
	assert.Equal(t, 0, skipped)
	assert.Equal(t, 0, failed)

	stored, err = th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, raced.ID)
	require.NoError(t, err)
	assert.Equal(t, "raced_renamed_by_old_node", stored.Name)
	assert.NotNil(t, stored.Permissions)
}

// seedChangePolicyField writes an access_control field the way an upgraded
// database holds one: straight to the store, with change_policy in its attrs
// and no mutability or bounds.
func seedChangePolicyField(t *testing.T, th *TestHelper, objectType string, fieldType model.PropertyFieldType, attrs model.StringInterface) *model.PropertyField {
	t.Helper()
	if fieldType == model.PropertyFieldTypeRank {
		attrs[model.PropertyFieldAttributeOptions] = []any{
			map[string]any{"id": "optlow", "name": "LOW", "rank": 1},
			map[string]any{"id": "opthigh", "name": "HIGH", "rank": 2},
		}
	}
	return th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:    th.CPAGroupID,
		Name:       strings.ToLower(objectType) + model.NewId()[:8],
		Type:       fieldType,
		ObjectType: objectType,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs:      attrs,
	})
}

func TestMigrateChangePolicyToBounds(t *testing.T) {
	selfAbove := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceSelf}}
	selfBelow := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceSelf}}
	never := model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever, model.PropertyFieldAttrEditable: false}

	tests := []struct {
		name       string
		objectType string
		fieldType  model.PropertyFieldType
		attrs      model.StringInterface
		mutability model.PropertyFieldMutability
		wantMut    model.PropertyFieldMutability
		wantBounds model.PropertyBounds
		wantAttrs  model.StringInterface
	}{
		{"rank raise_only", model.PropertyFieldObjectTypeChannel, model.PropertyFieldTypeRank,
			model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly},
			"", "", selfAbove, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly}},
		{"rank lower_only", model.PropertyFieldObjectTypeChannel, model.PropertyFieldTypeRank,
			model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyLowerOnly},
			"", "", selfBelow, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyLowerOnly}},
		{"text never", model.PropertyFieldObjectTypeChannel, model.PropertyFieldTypeText,
			model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever, model.PropertyFieldAttrEditable: false},
			"", model.PropertyFieldMutabilityWriteOnce, nil, never},
		{"text editable false only", model.PropertyFieldObjectTypeChannel, model.PropertyFieldTypeText,
			model.StringInterface{model.PropertyFieldAttrEditable: false},
			"", model.PropertyFieldMutabilityWriteOnce, nil, never},
		{"write_once with a stale raise_only", model.PropertyFieldObjectTypeChannel, model.PropertyFieldTypeRank,
			model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly},
			model.PropertyFieldMutabilityWriteOnce, model.PropertyFieldMutabilityWriteOnce, nil, never},
		{"raise_only on a text field was never enforced", model.PropertyFieldObjectTypeChannel, model.PropertyFieldTypeText,
			model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly},
			"", "", nil, model.StringInterface{}},
		{"user field never is dropped", model.PropertyFieldObjectTypeUser, model.PropertyFieldTypeText,
			model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever, model.PropertyFieldAttrEditable: false},
			"", "", nil, model.StringInterface{}},
		{"template never is dropped, other attrs stay", model.PropertyFieldObjectTypeTemplate, model.PropertyFieldTypeText,
			model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever, model.PropertyFieldAttrEditable: true, model.PropertyFieldAttrRequired: true},
			"", "", nil, model.StringInterface{model.PropertyFieldAttrEditable: true, model.PropertyFieldAttrRequired: true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th := Setup(t).RegisterCPAPropertyGroup(t)
			field := seedChangePolicyField(t, th, tc.objectType, tc.fieldType, tc.attrs)
			if tc.mutability != "" {
				field.Mutability = tc.mutability
				_, err := th.service.fieldStore.Update(th.CPAGroupID, []*model.PropertyField{field}, nil)
				require.NoError(t, err)
			}
			buffer := captureMaskingFailureLog(t, th)

			converted, failed, err := th.service.MigrateChangePolicyToBounds(th.Context)
			require.NoError(t, err)
			assert.Equal(t, 1, converted)
			assert.Equal(t, 0, failed)

			stored, err := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, field.ID)
			require.NoError(t, err)
			assert.Equal(t, tc.wantMut, stored.Mutability)
			assert.True(t, model.PropertyBoundsEqual(tc.wantBounds, stored.Bounds), "got %v want %v", stored.Bounds, tc.wantBounds)
			for _, key := range []string{model.PropertyFieldAttrChangePolicy, model.PropertyFieldAttrEditable, model.PropertyFieldAttrRequired} {
				assert.Equal(t, tc.wantAttrs[key], stored.Attrs[key], key)
			}
			if tc.objectType != model.PropertyFieldObjectTypeChannel || tc.name == "raise_only on a text field was never enforced" {
				requireWarnLogged(t, th, buffer, "Removed an old change_policy setting")
			}
		})
	}
}

func TestMigrateChangePolicyToBounds_DeletedOption(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	field := seedChangePolicyField(t, th, model.PropertyFieldObjectTypeChannel, model.PropertyFieldTypeRank,
		model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever, model.PropertyFieldAttrEditable: false})
	_, err := th.dbStore.PropertyValue().Upsert([]*model.PropertyValue{{
		GroupID: th.CPAGroupID, FieldID: field.ID, TargetType: model.PropertyValueTargetTypeChannel, TargetID: model.NewId(), Value: json.RawMessage(`"opthigh"`),
	}})
	require.NoError(t, err)
	require.NoError(t, th.dbStore.PropertyField().DeleteOptions(th.CPAGroupID, field.ID, 0, []string{"opthigh"}))

	converted, failed, err := th.service.MigrateChangePolicyToBounds(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, converted)
	assert.Equal(t, 0, failed)

	stored, err := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, field.ID)
	require.NoError(t, err)
	assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, stored.Mutability)
}

func TestMigrateChangePolicyToBounds_LinkedFieldKeepsOptions(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	template := seedChangePolicyField(t, th, model.PropertyFieldObjectTypeTemplate, model.PropertyFieldTypeRank, model.StringInterface{})
	linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
		GroupID:       th.CPAGroupID,
		Name:          "linked" + model.NewId()[:8],
		Type:          model.PropertyFieldTypeRank,
		ObjectType:    model.PropertyFieldObjectTypeChannel,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &template.ID,
		Attrs:         model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly},
	})
	optionIDs := func() []string {
		field, err := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, linked.ID)
		require.NoError(t, err)
		page, err := th.dbStore.PropertyField().GetFieldOptions(field, 0, "", 100, nil)
		require.NoError(t, err)
		var ids []string
		for _, o := range page.Options {
			ids = append(ids, o.ID)
		}
		return ids
	}
	before := optionIDs()
	require.Len(t, before, 2)

	converted, failed, err := th.service.MigrateChangePolicyToBounds(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, converted)
	assert.Equal(t, 0, failed)

	stored, err := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, linked.ID)
	require.NoError(t, err)
	require.Len(t, stored.Bounds, 1)
	assert.ElementsMatch(t, before, optionIDs())
}

func TestMigrateChangePolicyToBounds_IdempotentAndPaged(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	orig := propertyPermissionsBackfillPageSize
	propertyPermissionsBackfillPageSize = 2
	t.Cleanup(func() { propertyPermissionsBackfillPageSize = orig })

	var fields []*model.PropertyField
	for range 5 {
		fields = append(fields, seedChangePolicyField(t, th, model.PropertyFieldObjectTypeChannel, model.PropertyFieldTypeText,
			model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever, model.PropertyFieldAttrEditable: false}))
	}
	// Already new-format and consistent: never read as a change.
	untouched := seedChangePolicyField(t, th, model.PropertyFieldObjectTypeChannel, model.PropertyFieldTypeText, model.StringInterface{})

	converted, failed, err := th.service.MigrateChangePolicyToBounds(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 5, converted)
	assert.Equal(t, 0, failed)

	updateAts := map[string]int64{}
	for _, f := range append(fields, untouched) {
		stored, getErr := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, f.ID)
		require.NoError(t, getErr)
		updateAts[f.ID] = stored.UpdateAt
		if f.ID != untouched.ID {
			assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, stored.Mutability)
		}
	}
	assert.Equal(t, untouched.UpdateAt, updateAts[untouched.ID], "a field with nothing to convert is not written")

	converted, failed, err = th.service.MigrateChangePolicyToBounds(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 0, converted)
	assert.Equal(t, 0, failed)
	for id, at := range updateAts {
		stored, getErr := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, id)
		require.NoError(t, getErr)
		assert.Equal(t, at, stored.UpdateAt, "the second run must not write")
	}
}

func TestMigrateRemoveUnenforcedChangePolicy(t *testing.T) {
	th := Setup(t)
	v2 := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
	v1 := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)
	// Production's access_control group is version 3 (the test helper registers
	// it as version 2, so it can't stand in).
	v3 := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV3)

	seed := func(groupID, objectType string, attrs model.StringInterface) *model.PropertyField {
		return th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID: groupID, Name: "f" + model.NewId()[:8], Type: model.PropertyFieldTypeText,
			ObjectType: objectType, TargetType: string(model.PropertyFieldTargetLevelSystem), Attrs: attrs,
		})
	}
	stored := func(f *model.PropertyField) *model.PropertyField {
		got, err := th.dbStore.PropertyField().Get(th.Context, f.GroupID, f.ID)
		require.NoError(t, err)
		return got
	}

	locked := seed(v2.ID, model.PropertyFieldObjectTypeChannel, model.StringInterface{
		model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever,
		model.PropertyFieldAttrEditable:     false,
		model.PropertyFieldAttrRequired:     true,
	})
	editableTrue := seed(v2.ID, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrEditable: true})
	plain := seed(v2.ID, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrRequired: true})
	v1Field := seed(v1.ID, "", model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever})
	accessControl := seed(v3.ID, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever})
	buffer := captureMaskingFailureLog(t, th)

	removed, retryable, err := th.service.MigrateRemoveUnenforcedChangePolicy(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 1, removed)
	assert.Equal(t, 0, retryable)

	got := stored(locked)
	assert.NotContains(t, got.Attrs, model.PropertyFieldAttrChangePolicy)
	assert.NotContains(t, got.Attrs, model.PropertyFieldAttrEditable)
	assert.Equal(t, true, got.Attrs[model.PropertyFieldAttrRequired])
	requireWarnLogged(t, th, buffer, "Removed a change_policy setting that was never enforced")

	assert.Equal(t, true, stored(editableTrue).Attrs[model.PropertyFieldAttrEditable], "editable: true is left alone")
	assert.Equal(t, plain.UpdateAt, stored(plain).UpdateAt, "a field with neither key is not written")
	assert.Equal(t, model.PropertyFieldChangePolicyNever, stored(v1Field).Attrs[model.PropertyFieldAttrChangePolicy], "version 1 groups are plugins' own")
	assert.Equal(t, accessControl.UpdateAt, stored(accessControl).UpdateAt, "access_control is converted by MigrateChangePolicyToBounds")
}

func TestMigrateRemoveUnenforcedChangePolicy_Paged(t *testing.T) {
	th := Setup(t)
	orig := propertyPermissionsBackfillPageSize
	propertyPermissionsBackfillPageSize = 2
	t.Cleanup(func() { propertyPermissionsBackfillPageSize = orig })

	groups := []*model.PropertyGroup{
		th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2),
		th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2),
	}
	var fields []*model.PropertyField
	for i := range 5 {
		fields = append(fields, th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID: groups[i%2].ID, Name: "f" + model.NewId()[:8], Type: model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeChannel, TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever},
		}))
	}

	removed, retryable, err := th.service.MigrateRemoveUnenforcedChangePolicy(th.Context)
	require.NoError(t, err)
	assert.Equal(t, 5, removed)
	assert.Equal(t, 0, retryable)

	for _, f := range fields {
		got, getErr := th.dbStore.PropertyField().Get(th.Context, f.GroupID, f.ID)
		require.NoError(t, getErr)
		assert.NotContains(t, got.Attrs, model.PropertyFieldAttrChangePolicy)
	}
}

func TestMigrateRemoveUnenforcedChangePolicy_WriteFailures(t *testing.T) {
	tests := []struct {
		name          string
		updateErr     error
		wantRetryable int
	}{
		{name: "a conflict is retried", updateErr: store.NewErrConflict("PropertyField", errors.New("changed"), ""), wantRetryable: 1},
		{name: "a store error is retried", updateErr: errors.New("db down"), wantRetryable: 1},
		{name: "a validation error is not retried", updateErr: model.NewAppError("Update", "model.property_field.is_valid.app_error", nil, "", http.StatusBadRequest), wantRetryable: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			th := Setup(t)
			group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
			field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID: group.ID, Name: "f" + model.NewId()[:8], Type: model.PropertyFieldTypeText,
				ObjectType: model.PropertyFieldObjectTypeChannel, TargetType: string(model.PropertyFieldTargetLevelSystem),
				Attrs: model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever},
			})
			realStore := th.service.fieldStore
			th.service.fieldStore = &outcomeStore{
				PropertyFieldStore: realStore,
				outcomes:           map[string]error{field.ID: tt.updateErr},
				gotRead:            map[string]int64{},
			}
			t.Cleanup(func() { th.service.fieldStore = realStore })

			removed, retryable, err := th.service.MigrateRemoveUnenforcedChangePolicy(th.Context)
			require.NoError(t, err)
			assert.Equal(t, 0, removed)
			assert.Equal(t, tt.wantRetryable, retryable)

			got, getErr := th.dbStore.PropertyField().Get(th.Context, field.GroupID, field.ID)
			require.NoError(t, getErr)
			assert.Equal(t, model.PropertyFieldChangePolicyNever, got.Attrs[model.PropertyFieldAttrChangePolicy])
		})
	}
}

// groupLookupErrStore fails every GetByID with err. Groups registered through
// the service are cached and never reach it.
type groupLookupErrStore struct {
	store.PropertyGroupStore
	err error
}

func (s *groupLookupErrStore) GetByID(string) (*model.PropertyGroup, error) {
	return nil, s.err
}

func TestMigrateRemoveUnenforcedChangePolicy_GroupLookupFailures(t *testing.T) {
	tests := []struct {
		name          string
		lookupErr     error
		wantRetryable int
	}{
		{name: "a store error is retried", lookupErr: errors.New("db down"), wantRetryable: 1},
		{name: "a missing group is not retried", lookupErr: store.NewErrNotFound("PropertyGroup", "missing"), wantRetryable: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			th := Setup(t)
			field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID: model.NewId(), Name: "f" + model.NewId()[:8], Type: model.PropertyFieldTypeText,
				ObjectType: model.PropertyFieldObjectTypeChannel, TargetType: string(model.PropertyFieldTargetLevelSystem),
				Attrs: model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever},
			})
			realStore := th.service.groupStore
			th.service.groupStore = &groupLookupErrStore{PropertyGroupStore: realStore, err: tt.lookupErr}
			t.Cleanup(func() { th.service.groupStore = realStore })

			removed, retryable, err := th.service.MigrateRemoveUnenforcedChangePolicy(th.Context)
			require.NoError(t, err)
			assert.Equal(t, 0, removed)
			assert.Equal(t, tt.wantRetryable, retryable)

			got, getErr := th.dbStore.PropertyField().Get(th.Context, field.GroupID, field.ID)
			require.NoError(t, getErr)
			assert.Equal(t, model.PropertyFieldChangePolicyNever, got.Attrs[model.PropertyFieldAttrChangePolicy])
		})
	}
}

// outcomeStore fails a multi-field Update when failBatch is set, as a batch is
// all or nothing, and answers a one-field Update from outcomes by field ID
// (nil is success).
type outcomeStore struct {
	store.PropertyFieldStore
	failBatch bool
	outcomes  map[string]error
	gotRead   map[string]int64
}

func (s *outcomeStore) Update(_ string, fields []*model.PropertyField, readUpdateAts map[string]int64) ([]*model.PropertyField, error) {
	if len(fields) != 1 {
		if s.failBatch {
			return nil, errors.New("batch refused")
		}
		return fields, nil
	}
	s.gotRead[fields[0].ID] = readUpdateAts[fields[0].ID]
	return fields, s.outcomes[fields[0].ID]
}

func TestWriteFieldsIfUnchanged(t *testing.T) {
	conflict := store.NewErrConflict("PropertyField", errors.New("changed"), "")
	other := errors.New("boom")
	ok, c, o := &model.PropertyField{ID: "ok"}, &model.PropertyField{ID: "conflict"}, &model.PropertyField{ID: "other"}
	batch := []*model.PropertyField{ok, c, o}
	readUpdateAts := map[string]int64{"ok": 1, "conflict": 2, "other": 3}

	tests := []struct {
		name          string
		failBatch     bool
		wantWritten   []*model.PropertyField
		wantConflicts []*model.PropertyField
		wantFailures  []*model.PropertyField
		wantRead      map[string]int64
	}{
		{name: "batch succeeds", wantWritten: batch, wantRead: map[string]int64{}},
		{
			name: "batch fails and each field is written alone", failBatch: true,
			wantWritten:   []*model.PropertyField{ok},
			wantConflicts: []*model.PropertyField{c},
			wantFailures:  []*model.PropertyField{o},
			wantRead:      readUpdateAts, // each retry carries that field's own read UpdateAt
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &outcomeStore{
				failBatch: tt.failBatch,
				outcomes:  map[string]error{"conflict": conflict, "other": other},
				gotRead:   map[string]int64{},
			}
			ps := &PropertyService{fieldStore: stub}

			written, conflicts, failures := ps.writeFieldsIfUnchanged("g", batch, readUpdateAts)

			assert.Equal(t, tt.wantWritten, written)
			assert.Equal(t, tt.wantRead, stub.gotRead)
			require.Len(t, conflicts, len(tt.wantConflicts))
			for i, f := range tt.wantConflicts {
				assert.Same(t, f, conflicts[i].field)
				assert.Equal(t, conflict, conflicts[i].err)
			}
			require.Len(t, failures, len(tt.wantFailures))
			for i, f := range tt.wantFailures {
				assert.Same(t, f, failures[i].field)
				assert.Equal(t, other, failures[i].err)
			}
		})
	}
}
