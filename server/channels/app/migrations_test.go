// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	"github.com/mattermost/mattermost/server/v8/config"
	einterfacesmocks "github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestDoSetupManagedCategoryProperties(t *testing.T) {
	// The properties API only serves a group that is exactly at
	// PropertyGroupVersionV2 (see PropertyGroup.IsPSAv2 and getV2Group in api4),
	// and the webapp loads the managed category field before it asks for the
	// channel mappings. So every case below asserts the absolute version rather
	// than a delta: any other version takes the sidebar's managed categories down.
	assertGroupServableAtV2 := func(t *testing.T, th *TestHelper) {
		t.Helper()

		group, appErr := th.App.GetPropertyGroup(th.Context, model.ManagedCategoryPropertyGroupName)
		require.Nil(t, appErr)
		require.Equal(t, model.PropertyGroupVersionV2, group.Version)

		// Field writes are version-checked against the property service's cached
		// copy of the group, not the row above.
		cached, err := th.Server.propertyService.GroupByID(group.ID)
		require.NoError(t, err)
		require.Equal(t, model.PropertyGroupVersionV2, cached.Version)

		propertyFields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, propertyFields, 1)
		require.Equal(t, model.ManagedCategoryPropertyFieldName, propertyFields[0].Name)

		// Reading and writing a channel's managed category goes through these
		// cached IDs, so a startup that leaves them empty breaks the feature too.
		require.Equal(t, group.ID, th.Server.Channels().managedCategoryGroupID)
		require.Equal(t, propertyFields[0].ID, th.Server.Channels().managedCategoryFieldID)
	}

	assertSetupFlagAtCurrentVersion := func(t *testing.T, th *TestHelper) {
		t.Helper()

		data, sysErr := th.Store.System().GetByName(managedCategorySetupDoneKey)
		require.NoError(t, sysErr)
		require.Equal(t, managedCategoryMigrationVersion, data.Value)
	}

	// Setup(t) has already cached the IDs, so clear them to make the assertion
	// above answer whether the run under test repopulated them.
	runSetup := func(t *testing.T, th *TestHelper) {
		t.Helper()

		th.Server.Channels().managedCategoryGroupID = ""
		th.Server.Channels().managedCategoryFieldID = ""

		require.NoError(t, th.Server.doSetupManagedCategoryProperties())
	}

	t.Run("should register the property group and field on fresh install", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.ManagedCategoryPropertyGroupName)
		require.Nil(t, appErr)
		require.NotNil(t, group)
		require.Equal(t, model.ManagedCategoryPropertyGroupName, group.Name)

		assertGroupServableAtV2(t, th)
		assertSetupFlagAtCurrentVersion(t, th)
	})

	t.Run("should leave a fresh install at v2 across later startups without rewriting the version", func(t *testing.T) {
		th := Setup(t)
		spy := installSetVersionSpy(t, th)

		// Setup(t) has already run the fresh-install path, so this stands in for
		// the restarts that follow a new deployment.
		for range 2 {
			runSetup(t, th)

			assertGroupServableAtV2(t, th)
			assertSetupFlagAtCurrentVersion(t, th)
			require.Zero(t, spy.calls.Load())
		}
	})

	t.Run("should upgrade a pre-v2 install to v2 and update the system key", func(t *testing.T) {
		th := Setup(t)

		// Simulate the original v1 setup: the legacy "true" marker over a v1 group.
		sysErr := th.Store.System().SaveOrUpdate(&model.System{Name: managedCategorySetupDoneKey, Value: "true"})
		require.NoError(t, sysErr)
		require.NoError(t, th.Store.PropertyGroup().SetVersion(model.ManagedCategoryPropertyGroupName, model.PropertyGroupVersionV1))

		runSetup(t, th)

		assertGroupServableAtV2(t, th)
		assertSetupFlagAtCurrentVersion(t, th)
	})

	t.Run("should upgrade a pre-v2 group even when the system key already reads v2", func(t *testing.T) {
		th := Setup(t)

		// The group's own version decides whether it needs work; the marker only
		// says the migration has run before.
		sysErr := th.Store.System().SaveOrUpdate(&model.System{Name: managedCategorySetupDoneKey, Value: managedCategoryMigrationVersion})
		require.NoError(t, sysErr)
		require.NoError(t, th.Store.PropertyGroup().SetVersion(model.ManagedCategoryPropertyGroupName, model.PropertyGroupVersionV1))

		runSetup(t, th)

		assertGroupServableAtV2(t, th)
		assertSetupFlagAtCurrentVersion(t, th)
	})

	t.Run("should repair an install whose group was pushed past v2", func(t *testing.T) {
		th := Setup(t)

		// Simulate the state a new deployment ends up in after one restart: the
		// legacy "true" marker sent an already-v2 group through an unconditional
		// increment, leaving version 3 behind the "v2" marker.
		sysErr := th.Store.System().SaveOrUpdate(&model.System{Name: managedCategorySetupDoneKey, Value: managedCategoryMigrationVersion})
		require.NoError(t, sysErr)
		require.NoError(t, th.Store.PropertyGroup().SetVersion(model.ManagedCategoryPropertyGroupName, model.PropertyGroupVersionV2+1))

		spy := installSetVersionSpy(t, th)
		runSetup(t, th)

		assertGroupServableAtV2(t, th)
		assertSetupFlagAtCurrentVersion(t, th)
		require.Equal(t, int64(1), spy.calls.Load())

		// The repair must hold on the startup after it, and must not repeat.
		runSetup(t, th)

		assertGroupServableAtV2(t, th)
		require.Equal(t, int64(1), spy.calls.Load())
	})

	t.Run("should pin a drifted group when the setup flag is missing", func(t *testing.T) {
		th := Setup(t)

		// Deleting the setup flag to force the migration to run again is the usual
		// way to remediate one of these, and registering an existing group hands
		// back its row without touching the version, so this arm has to pin it too.
		_, sysErr := th.Store.System().PermanentDeleteByName(managedCategorySetupDoneKey)
		require.NoError(t, sysErr)
		require.NoError(t, th.Store.PropertyGroup().SetVersion(model.ManagedCategoryPropertyGroupName, model.PropertyGroupVersionV2+1))

		runSetup(t, th)

		assertGroupServableAtV2(t, th)
		assertSetupFlagAtCurrentVersion(t, th)
	})

	t.Run("should create the field over a drifted group when the setup flag is missing", func(t *testing.T) {
		th := Setup(t)

		_, sysErr := th.Store.System().PermanentDeleteByName(managedCategorySetupDoneKey)
		require.NoError(t, sysErr)
		require.NoError(t, th.Store.PropertyGroup().SetVersion(model.ManagedCategoryPropertyGroupName, model.PropertyGroupVersionV2+1))
		require.NoError(t, th.Store.PropertyField().Delete(th.Server.Channels().managedCategoryGroupID, th.Server.Channels().managedCategoryFieldID))

		runSetup(t, th)

		assertGroupServableAtV2(t, th)
		assertSetupFlagAtCurrentVersion(t, th)
	})

	t.Run("upgrading a field written before the permissions object existed", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.ManagedCategoryPropertyGroupName)
		require.Nil(t, appErr)

		fields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, fields, 1)

		// Roll the field back to the shape a pre-effort install's row is in:
		// legacy columns only, no permissions object at all. The hook refuses
		// that outright regardless of caller, so doSetupManagedCategoryProperties'
		// own subsequent read would fail here without ConvertSystemOwnedFields
		// running ahead of it.
		expectedUpdateAts := make(map[string]int64, len(fields))
		for _, f := range fields {
			expectedUpdateAts[f.ID] = f.UpdateAt
			f.Permissions = nil
		}
		_, err := th.Store.PropertyField().Update(group.ID, fields, expectedUpdateAts)
		require.NoError(t, err)

		require.NoError(t, th.Server.doSetupManagedCategoryProperties())

		after, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, after, 1)
		for _, f := range after {
			require.NotNil(t, f.Permissions, "field %q must be converted", f.Name)
			require.NotNil(t,
				f.Permissions.MatchingGrant(model.PropertyOwnerTypeService, model.ManagedCategoryPropertyGroupName, "", model.PropertyActionFieldWrite),
				"field %q must carry the managed_category service grant", f.Name)
		}
	})

	t.Run("upgrading from a pre-v2 setup whose field predates the permissions object", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.ManagedCategoryPropertyGroupName)
		require.Nil(t, appErr)

		fields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, fields, 1)

		// Roll back to the state an older install leaves behind: the group at
		// version 1, its field with no permissions object, and the legacy
		// "true" marker. Converting the field is only valid once the group has
		// been pinned to version 2.
		expectedUpdateAts := map[string]int64{fields[0].ID: fields[0].UpdateAt}
		fields[0].Permissions = nil
		_, err := th.Store.PropertyField().Update(group.ID, fields, expectedUpdateAts)
		require.NoError(t, err)

		_, err = th.SQLStore.GetMaster().Exec("UPDATE PropertyGroups SET Version = 1 WHERE Name = ?", model.ManagedCategoryPropertyGroupName)
		require.NoError(t, err)

		sysErr := th.Store.System().SaveOrUpdate(&model.System{Name: managedCategorySetupDoneKey, Value: "true"})
		require.NoError(t, sysErr)

		require.NoError(t, th.Server.doSetupManagedCategoryProperties())

		stored, appErr := th.App.GetPropertyGroup(th.Context, model.ManagedCategoryPropertyGroupName)
		require.Nil(t, appErr)
		require.Equal(t, model.PropertyGroupVersionV2, stored.Version)

		cached, err := th.Server.propertyService.Group(model.ManagedCategoryPropertyGroupName)
		require.NoError(t, err)
		require.Equal(t, model.PropertyGroupVersionV2, cached.Version, "the service must not keep serving the version 1 group")

		after, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, after, 1)
		require.NotNil(t, after[0].Permissions, "field must be converted")
		require.NotNil(t,
			after[0].Permissions.MatchingGrant(model.PropertyOwnerTypeService, model.ManagedCategoryPropertyGroupName, "", model.PropertyActionFieldWrite),
			"field must carry the managed_category service grant")

		data, sysErr := th.Store.System().GetByName(managedCategorySetupDoneKey)
		require.NoError(t, sysErr)
		require.Equal(t, managedCategoryMigrationVersion, data.Value)
	})

	t.Run("recovering from a crash between creating the field and saving the flag at version 1", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.ManagedCategoryPropertyGroupName)
		require.Nil(t, appErr)

		fields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, fields, 1)

		// Roll back to what an older install leaves behind when it stops after
		// creating the field but before saving the flag: the group at version
		// 1, its field with no permissions object, and no flag at all.
		expectedUpdateAts := map[string]int64{fields[0].ID: fields[0].UpdateAt}
		fields[0].Permissions = nil
		_, err := th.Store.PropertyField().Update(group.ID, fields, expectedUpdateAts)
		require.NoError(t, err)

		_, err = th.SQLStore.GetMaster().Exec("UPDATE PropertyGroups SET Version = 1 WHERE Name = ?", model.ManagedCategoryPropertyGroupName)
		require.NoError(t, err)

		_, err = th.Store.System().PermanentDeleteByName(managedCategorySetupDoneKey)
		require.NoError(t, err)

		// The same boot pins the group at version 2, converts the field and
		// saves the current flag, and the boot after it has nothing left to do.
		for range 2 {
			require.NoError(t, th.Server.doSetupManagedCategoryProperties())

			stored, appErr := th.App.GetPropertyGroup(th.Context, model.ManagedCategoryPropertyGroupName)
			require.Nil(t, appErr)
			require.Equal(t, model.PropertyGroupVersionV2, stored.Version)

			after, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
			require.Nil(t, appErr)
			require.Len(t, after, 1)
			require.NotNil(t, after[0].Permissions, "field must be converted")
			require.NotNil(t,
				after[0].Permissions.MatchingGrant(model.PropertyOwnerTypeService, model.ManagedCategoryPropertyGroupName, "", model.PropertyActionFieldWrite),
				"field must carry the managed_category service grant")

			data, sysErr := th.Store.System().GetByName(managedCategorySetupDoneKey)
			require.NoError(t, sysErr)
			require.Equal(t, managedCategoryMigrationVersion, data.Value)
		}
	})

	t.Run("subsequent boot after admin revokes service grant does not put it back", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.ManagedCategoryPropertyGroupName)
		require.Nil(t, appErr)

		fields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, fields, 1)

		field := fields[0]
		revoked := *field.Permissions
		revoked.Grants = nil
		field.Permissions = &revoked
		expectedUpdateAts := map[string]int64{field.ID: field.UpdateAt}
		_, err := th.Store.PropertyField().Update(group.ID, []*model.PropertyField{field}, expectedUpdateAts)
		require.NoError(t, err)

		require.NoError(t, th.Server.doSetupManagedCategoryProperties())

		after, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, after, 1)
		require.Nil(t,
			after[0].Permissions.MatchingGrant(model.PropertyOwnerTypeService, model.ManagedCategoryPropertyGroupName, "", model.PropertyActionFieldWrite),
			"subsequent boot must not re-add a revoked service grant")
	})
}

// setVersionSpyGroupStore counts the property group version writes a migration
// makes. Pinning v2 onto a group that is already there leaves the same row
// behind, so the write count is the only way to tell a repair from a redundant
// write on every startup. It only sees writes routed through Server.Store(); a
// future version write made through the property service would go uncounted.
type setVersionSpyGroupStore struct {
	store.PropertyGroupStore

	calls atomic.Int64
}

func (s *setVersionSpyGroupStore) SetVersion(name string, version int) error {
	s.calls.Add(1)
	return s.PropertyGroupStore.SetVersion(name, version)
}

type setVersionSpyStore struct {
	store.Store

	groups *setVersionSpyGroupStore
}

func (s *setVersionSpyStore) PropertyGroup() store.PropertyGroupStore {
	return s.groups
}

func installSetVersionSpy(t *testing.T, th *TestHelper) *setVersionSpyGroupStore {
	t.Helper()

	original := th.Server.Store()
	spy := &setVersionSpyGroupStore{PropertyGroupStore: original.PropertyGroup()}
	th.Server.SetStore(&setVersionSpyStore{Store: original, groups: spy})
	t.Cleanup(func() { th.Server.SetStore(original) })

	return spy
}

func TestDoSetupContentFlaggingProperties(t *testing.T) {
	t.Run("should register property group and fields", func(t *testing.T) {
		//we need to call the Setup method and run the full setup instead of
		//just creating a new server via NewServer() because the Setup method
		//also takes care of using the correct database DSN based on environment,
		//settings, setting up the store and initializing services used in store such as property services.
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.ContentFlaggingGroupName)
		require.Nil(t, appErr)
		require.NotNil(t, group)
		require.Equal(t, model.ContentFlaggingGroupName, group.Name)

		propertyFields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, propertyFields, 11)

		data, sysErr := th.Store.System().GetByName(contentFlaggingSetupDoneKey)
		require.NoError(t, sysErr)
		require.Equal(t, "v5", data.Value)
	})

	t.Run("the migration is idempotent", func(t *testing.T) {
		th := Setup(t)

		// Now we will remove the migration done key from systems table to allow the data migration to run again
		_, err := th.Store.System().PermanentDeleteByName(contentFlaggingSetupDoneKey)
		require.NoError(t, err)

		// Run the content flagging data migration again
		err = th.Server.doSetupContentFlaggingProperties()
		require.NoError(t, err)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.ContentFlaggingGroupName)
		require.Nil(t, appErr)
		require.Equal(t, model.ContentFlaggingGroupName, group.Name)

		propertyFields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, propertyFields, 11)

		data, sysErr := th.Store.System().GetByName(contentFlaggingSetupDoneKey)
		require.NoError(t, sysErr)
		require.Equal(t, "v5", data.Value)
	})

	t.Run("concurrent runs tolerate update conflicts", func(t *testing.T) {
		t.Skip("Skipped due to flakiness — tracked in https://mattermost.atlassian.net/browse/MM-71223")
		// Reproduce the CI failure: two server instances both read the same
		// UpdateAt timestamps for the existing fields, then race to update them.
		// The store's optimistic concurrency control means only one wins; the
		// other must tolerate ErrConflict rather than crashing fatally.
		th := Setup(t)

		// Fields are already created by Setup. Clear the done key so both
		// goroutines enter the migration body and take the update path.
		_, err := th.Store.System().PermanentDeleteByName(contentFlaggingSetupDoneKey)
		require.NoError(t, err)

		const runners = 5
		errs := make([]error, runners)
		var wg sync.WaitGroup
		wg.Add(runners)
		for i := range runners {
			go func() {
				defer wg.Done()
				errs[i] = th.Server.doSetupContentFlaggingProperties()
			}()
		}
		wg.Wait()

		for i, err := range errs {
			require.NoError(t, err, "runner %d must not fail on concurrent update", i)
		}

		group, appErr := th.App.GetPropertyGroup(th.Context, model.ContentFlaggingGroupName)
		require.Nil(t, appErr)
		propertyFields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, propertyFields, 11)

		data, sysErr := th.Store.System().GetByName(contentFlaggingSetupDoneKey)
		require.NoError(t, sysErr)
		require.Equal(t, contentFlaggingMigrationVersion, data.Value)
	})
}

// clearCPABackfillMarker removes the System-key marker for the CPA display_name backfill
// so the migration body actually executes when called from a test. Setup(t) runs
// doAppMigrations which now includes the backfill; without clearing, the System key is
// already present and doSetupCPADisplayNameBackfill short-circuits at the idempotency check
// — the test would then pass for the wrong reason.
func clearCPABackfillMarker(t *testing.T, th *TestHelper) {
	t.Helper()
	_, err := th.Store.System().PermanentDeleteByName(cpaDisplayNameBackfillKey)
	require.NoError(t, err, "failed to clear CPA backfill marker for test isolation")
}

func TestCPADisplayNameBackfill_NoExistingFields(t *testing.T) {
	th := Setup(t)

	clearCPABackfillMarker(t, th)

	err := th.Server.doSetupCPADisplayNameBackfill(th.Context)
	require.NoError(t, err)

	data, sysErr := th.Store.System().GetByName(cpaDisplayNameBackfillKey)
	require.NoError(t, sysErr)
	require.NotNil(t, data)
	require.Equal(t, "true", data.Value)
}

func TestCPADisplayNameBackfill_BackfillsMissing(t *testing.T) {
	th := Setup(t)
	// LicenseCheckHook gates writes to the access_control group on an
	// Enterprise license; the seed CreatePropertyField calls below would
	// otherwise be rejected with app.property.license_error.
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	clearCPABackfillMarker(t, th)

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	// fieldA exercises the "display_name absent / empty in JSONB" case — the
	// true idempotency boundary the migration is designed to fix.
	fieldA, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    group.ID,
		Name:       "department",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	}, false, "")
	require.Nil(t, appErr)
	require.Empty(t, fieldA.Attrs[model.CustomProfileAttributesPropertyAttrsDisplayName],
		"seed invariant: fieldA must have empty display_name")

	fieldB, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    group.ID,
		Name:       "job_title",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.CustomProfileAttributesPropertyAttrsDisplayName: "Job Title",
		},
	}, false, "")
	require.Nil(t, appErr)
	require.Equal(t, "Job Title", fieldB.Attrs[model.CustomProfileAttributesPropertyAttrsDisplayName],
		"seed invariant: fieldB must have display_name set")

	err := th.Server.doSetupCPADisplayNameBackfill(th.Context)
	require.NoError(t, err)

	updatedFieldA, appErr := th.App.GetPropertyField(th.Context, group.ID, fieldA.ID)
	require.Nil(t, appErr)
	require.Equal(t, "department", updatedFieldA.Attrs[model.CustomProfileAttributesPropertyAttrsDisplayName],
		"fieldA: display_name must be backfilled to field name")

	updatedFieldB, appErr := th.App.GetPropertyField(th.Context, group.ID, fieldB.ID)
	require.Nil(t, appErr)
	require.Equal(t, "Job Title", updatedFieldB.Attrs[model.CustomProfileAttributesPropertyAttrsDisplayName],
		"fieldB: display_name must not be overwritten when already set")

	data, sysErr := th.Store.System().GetByName(cpaDisplayNameBackfillKey)
	require.NoError(t, sysErr)
	require.NotNil(t, data)
	require.Equal(t, "true", data.Value)
}

func TestCPADisplayNameBackfill_Idempotent(t *testing.T) {
	th := Setup(t)
	// LicenseCheckHook gates writes to the access_control group on an
	// Enterprise license; the seed CreatePropertyField call below would
	// otherwise be rejected with app.property.license_error.
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	clearCPABackfillMarker(t, th)

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	seeded, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    group.ID,
		Name:       "location",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	}, false, "")
	require.Nil(t, appErr)

	err := th.Server.doSetupCPADisplayNameBackfill(th.Context)
	require.NoError(t, err)

	data1, sysErr := th.Store.System().GetByName(cpaDisplayNameBackfillKey)
	require.NoError(t, sysErr)
	require.Equal(t, "true", data1.Value)

	updatedAfterFirst, appErr := th.App.GetPropertyField(th.Context, group.ID, seeded.ID)
	require.Nil(t, appErr)
	require.Equal(t, "location", updatedAfterFirst.Attrs[model.CustomProfileAttributesPropertyAttrsDisplayName])

	// Snapshot UpdateAt before the second run so we can prove the second run is a no-op
	// at the DB-write level. PropertyField.UpdateAt is set to model.GetMillis() on every
	// write, so a re-run would change it. (model.System exposes only Name + Value, so the
	// System key cannot be probed the same way; the System-key SaveOrUpdate is gated by
	// the same short-circuit that gates the field write, so the field check is sufficient.)
	firstFieldUpdate := updatedAfterFirst.UpdateAt

	// Second run: idempotency check fires immediately, returns nil without any DB writes.
	err = th.Server.doSetupCPADisplayNameBackfill(th.Context)
	require.NoError(t, err)

	data2, sysErr := th.Store.System().GetByName(cpaDisplayNameBackfillKey)
	require.NoError(t, sysErr)
	require.Equal(t, "true", data2.Value)

	updatedAfterSecond, appErr := th.App.GetPropertyField(th.Context, group.ID, seeded.ID)
	require.Nil(t, appErr)
	require.Equal(t, "location", updatedAfterSecond.Attrs[model.CustomProfileAttributesPropertyAttrsDisplayName],
		"second run must not change display_name")

	require.Equal(t, firstFieldUpdate, updatedAfterSecond.UpdateAt,
		"second run must not re-write the field row")
}

func TestCPADisplayNameBackfill_BackfillsProtectedSourceOnlyField(t *testing.T) {
	th := Setup(t)
	// LicenseCheckHook gates writes to the access_control group on an
	// Enterprise license. The seed below bypasses Create-side hooks via a
	// direct store insert, but the backfill migration calls UpdatePropertyFields
	// (unhooked) which still runs the version-match check; the license is
	// nevertheless required by other CPA paths exercised across the suite.
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	clearCPABackfillMarker(t, th)

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	groupID := group.ID

	// Insert directly via the store so we bypass the property service's
	// access-control routing (which would reject creating a protected
	// source_only field from a non-plugin caller). ObjectType/TargetType are
	// required so the field is recognized as PSAv2 and matches the group's
	// version when the migration's UpdatePropertyFields runs.
	field := &model.PropertyField{
		GroupID:    groupID,
		Name:       "uas_employee_id",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyAttrsProtected:      true,
			model.PropertyAttrsAccessMode:     model.PropertyAccessModeSourceOnly,
			model.PropertyAttrsSourcePluginID: "com.mattermost.uas-plugin",
			// display_name intentionally omitted - this is the state the migration
			// is designed to fix.
		},
	}
	created, err := th.Store.PropertyField().Create(field)
	require.NoError(t, err, "seed: protected source_only field must be insertable directly via the store")

	err = th.Server.doSetupCPADisplayNameBackfill(th.Context)
	require.NoError(t, err, "migration must succeed even when CPA fields are protected and owned by a plugin")

	// Read back via the store directly to avoid any read-access filtering
	// the AC layer might apply for a non-source-plugin caller.
	got, err := th.Store.PropertyField().Get(th.Context, groupID, created.ID)
	require.NoError(t, err)
	require.Equal(t, "uas_employee_id", got.Attrs[model.CustomProfileAttributesPropertyAttrsDisplayName],
		"display_name must be backfilled to the field name even on protected/source_only fields")

	// Confirm the protection metadata was preserved untouched.
	require.Equal(t, true, got.Attrs[model.PropertyAttrsProtected], "protected flag must be preserved")
	require.Equal(t, model.PropertyAccessModeSourceOnly, got.Attrs[model.PropertyAttrsAccessMode], "access_mode must be preserved")
	require.Equal(t, "com.mattermost.uas-plugin", got.Attrs[model.PropertyAttrsSourcePluginID], "source_plugin_id must be preserved")

	data, sysErr := th.Store.System().GetByName(cpaDisplayNameBackfillKey)
	require.NoError(t, sysErr)
	require.NotNil(t, data)
	require.Equal(t, "true", data.Value)
}

// clearCPAToGlobalAttributesMarker removes the System-key marker for the
// CPA-to-Global-Attributes migration so the migration body actually executes
// when called from a test, for the same reason clearCPABackfillMarker exists.
func clearCPAToGlobalAttributesMarker(t *testing.T, th *TestHelper) {
	t.Helper()
	_, err := th.Store.System().PermanentDeleteByName(cpaToGlobalAttributesMigrationKey)
	require.NoError(t, err, "failed to clear CPA-to-Global-Attributes marker for test isolation")
}

func TestCPAToGlobalAttributesMigration_UnlicensedSkipsAndRetriesOnceLicensed(t *testing.T) {
	th := Setup(t)
	clearCPAToGlobalAttributesMarker(t, th)

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	// Seed directly via the store: the server is unlicensed at this point, and
	// LicenseCheckHook would reject a CreatePropertyField call to this group.
	seeded, err := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:    group.ID,
		Name:       "unlicensed_field",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	require.NoError(t, err)

	err = th.Server.doSetupCPAToGlobalAttributesMigration(th.Context)
	require.NoError(t, err)

	_, sysErr := th.Store.System().GetByName(cpaToGlobalAttributesMigrationKey)
	require.Error(t, sysErr, "marker must not be written when the server is unlicensed")

	untouched, err := th.Store.PropertyField().Get(th.Context, group.ID, seeded.ID)
	require.NoError(t, err)
	assert.Nil(t, untouched.LinkedFieldID, "field must not be migrated while unlicensed")

	// License the server and retry: the migration must now run to completion.
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	err = th.Server.doSetupCPAToGlobalAttributesMigration(th.Context)
	require.NoError(t, err)

	data, sysErr := th.Store.System().GetByName(cpaToGlobalAttributesMigrationKey)
	require.NoError(t, sysErr)
	require.Equal(t, "true", data.Value)

	migratedField, appErr := th.App.GetPropertyField(th.Context, group.ID, seeded.ID)
	require.Nil(t, appErr)
	require.NotNil(t, migratedField.LinkedFieldID, "field must be migrated once licensed")
}

func TestCPAToGlobalAttributesMigration_NoExistingFields(t *testing.T) {
	th := Setup(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	clearCPAToGlobalAttributesMarker(t, th)

	err := th.Server.doSetupCPAToGlobalAttributesMigration(th.Context)
	require.NoError(t, err)

	data, sysErr := th.Store.System().GetByName(cpaToGlobalAttributesMigrationKey)
	require.NoError(t, sysErr)
	require.NotNil(t, data)
	require.Equal(t, "true", data.Value)
}

func TestCPAToGlobalAttributesMigration_MigratesFieldAndSetsMarker(t *testing.T) {
	th := Setup(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	clearCPAToGlobalAttributesMarker(t, th)

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	seeded, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    group.ID,
		Name:       "cost_center",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	}, false, "")
	require.Nil(t, appErr)

	err := th.Server.doSetupCPAToGlobalAttributesMigration(th.Context)
	require.NoError(t, err)

	updated, appErr := th.App.GetPropertyField(th.Context, group.ID, seeded.ID)
	require.Nil(t, appErr)
	require.NotNil(t, updated.LinkedFieldID)

	template, appErr := th.App.GetPropertyField(th.Context, group.ID, *updated.LinkedFieldID)
	require.Nil(t, appErr)
	assert.Equal(t, model.PropertyFieldObjectTypeTemplate, template.ObjectType)
	assert.Equal(t, true, template.Attrs[model.PropertyAttrsMigratedToGlobal])

	data, sysErr := th.Store.System().GetByName(cpaToGlobalAttributesMigrationKey)
	require.NoError(t, sysErr)
	require.Equal(t, "true", data.Value)
}

// TestCPAToGlobalAttributesMigration_RerunClearsAlreadyLinkedFieldDuplicatedOptions
// covers the actual remediation story for an install that already ran a
// version of this migration that left an already-linked field's own option
// rows in place (doubling every option it serves, since optionOwnerIDs unions
// a linked field's own rows with its template's): clearing this same
// migration's own existing marker and letting it run again must clean up that
// field too, not just link anything still unlinked. No separate migration or
// marker for it.
func TestCPAToGlobalAttributesMigration_RerunClearsAlreadyLinkedFieldDuplicatedOptions(t *testing.T) {
	th := Setup(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	clearCPAToGlobalAttributesMarker(t, th)

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	sysadmin := model.PermissionLevelSysadmin
	template, err := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:           group.ID,
		Name:              "roles",
		Type:              model.PropertyFieldTypeSelect,
		ObjectType:        model.PropertyFieldObjectTypeTemplate,
		TargetType:        string(model.PropertyFieldTargetLevelSystem),
		PermissionField:   &sysadmin,
		PermissionValues:  &sysadmin,
		PermissionOptions: &sysadmin,
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: []map[string]any{{"name": "a"}, {"name": "b"}},
		},
	})
	require.NoError(t, err)

	// Simulates the pre-fix broken state: a field already linked to its
	// template, still carrying the own option rows the old migration never
	// cleared after linking.
	linked, err := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:       group.ID,
		Name:          "roles_linked",
		Type:          model.PropertyFieldTypeSelect,
		ObjectType:    model.PropertyFieldObjectTypeUser,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &template.ID,
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: []map[string]any{{"name": "a"}, {"name": "b"}},
		},
	})
	require.NoError(t, err)

	err = th.Server.doSetupCPAToGlobalAttributesMigration(th.Context)
	require.NoError(t, err)

	page, appErr := th.App.GetPropertyFieldOptions(th.Context, group.ID, linked.ID, 0, "", 100)
	require.Nil(t, appErr)
	names := make([]string, 0, len(page.Options))
	for _, option := range page.Options {
		names = append(names, option.Name)
	}
	assert.ElementsMatch(t, []string{"a", "b"}, names, "duplicated options must be cleared down to the template's own set")

	data, sysErr := th.Store.System().GetByName(cpaToGlobalAttributesMigrationKey)
	require.NoError(t, sysErr)
	require.Equal(t, "true", data.Value)

	// A second run must be a no-op (idempotent): the marker short-circuits it,
	// and there is nothing left to clear even if it ran again.
	err = th.Server.doSetupCPAToGlobalAttributesMigration(th.Context)
	require.NoError(t, err)

	pageAgain, appErr := th.App.GetPropertyFieldOptions(th.Context, group.ID, linked.ID, 0, "", 100)
	require.Nil(t, appErr)
	assert.Len(t, pageAgain.Options, 2)
}

func TestPropertyPermissionsBackfill_NoExistingFields(t *testing.T) {
	th := Setup(t)

	err := th.Server.doSetupPropertyPermissionsBackfill(th.Context)
	require.NoError(t, err)
}

func TestPropertyPermissionsBackfill_Idempotent(t *testing.T) {
	th := Setup(t)
	// LicenseCheckHook gates writes to the access_control group on an
	// Enterprise license; the seed CreatePropertyField call below would
	// otherwise be rejected with app.property.license_error.
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	field, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    group.ID,
		Name:       "department",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	}, false, "")
	require.Nil(t, appErr)

	// Create defaults a permissions object onto the row (including the
	// ambient plugin * grant). Strip it so this test is actually exercising
	// the backfill rather than the create path.
	stored, storeErr := th.Store.PropertyField().Get(th.Context, group.ID, field.ID)
	require.NoError(t, storeErr)
	stored.Permissions = nil
	_, storeErr = th.Store.PropertyField().Update(group.ID, []*model.PropertyField{stored}, nil)
	require.NoError(t, storeErr)
	stripped, storeErr := th.Store.PropertyField().Get(th.Context, group.ID, field.ID)
	require.NoError(t, storeErr)
	require.Nil(t, stripped.Permissions, "seed invariant: field must start the backfill with no permissions object")

	err := th.Server.doSetupPropertyPermissionsBackfill(th.Context)
	require.NoError(t, err)

	converted, appErr := th.App.GetPropertyField(th.Context, group.ID, field.ID)
	require.Nil(t, appErr)
	require.NotNil(t, converted.Permissions, "field must carry a permissions object after the backfill runs")
	firstUpdateAt := converted.UpdateAt

	// Second run: the field already carries an object, so the run must neither
	// change it nor rewrite the row.
	err = th.Server.doSetupPropertyPermissionsBackfill(th.Context)
	require.NoError(t, err)

	unchanged, appErr := th.App.GetPropertyField(th.Context, group.ID, field.ID)
	require.Nil(t, appErr)
	require.Equal(t, converted.Permissions, unchanged.Permissions, "second run must not alter the converted permissions object")
	require.Equal(t, firstUpdateAt, unchanged.UpdateAt, "second run must not re-write the field row")
}

func TestChangePolicyConversion_Idempotent(t *testing.T) {
	th := Setup(t)

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	// Past the hooks: an upgraded database holds change_policy and no mutability.
	seeded, storeErr := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:    group.ID,
		Name:       "locked_" + model.NewId()[:8],
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeChannel,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs:      model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever},
	})
	require.NoError(t, storeErr)

	require.NoError(t, th.Server.doSetupChangePolicyConversion(th.Context))
	stored, storeErr := th.Store.PropertyField().Get(th.Context, group.ID, seeded.ID)
	require.NoError(t, storeErr)
	require.Equal(t, model.PropertyFieldMutabilityWriteOnce, stored.Mutability)

	require.NoError(t, th.Server.doSetupChangePolicyConversion(th.Context))
	again, storeErr := th.Store.PropertyField().Get(th.Context, group.ID, seeded.ID)
	require.NoError(t, storeErr)
	require.Equal(t, stored.UpdateAt, again.UpdateAt, "second run must not re-write the field row")
}

func TestPropertyPermissionsBackfillStoredColumns(t *testing.T) {
	th := Setup(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	// Seed with raw SQL because no Go write path stores these columns independently of permissions,
	// so a fixture that routes through the store cannot produce a faithful pre-upgrade row.
	fieldID := model.NewId()
	now := model.GetMillis()
	_, err := th.Store.GetInternalMasterDB().Exec(
		`INSERT INTO PropertyFields
		(ID, GroupID, Name, Type, Attrs, TargetID, TargetType, ObjectType, CreateAt, UpdateAt, DeleteAt, PermissionField, PermissionValues, PermissionOptions)
		VALUES ($1, $2, $3, 'text', '{}'::jsonb, '', 'system', 'user', $4, $5, 0, $6, $7, $8)`,
		fieldID, group.ID, "legacy-columns-field", now, now, "admin", "member", "member",
	)
	require.NoError(t, err)

	require.NoError(t, th.Server.doSetupPropertyPermissionsBackfill(th.Context))

	got, err := th.Store.PropertyField().Get(th.Context, group.ID, fieldID)
	require.NoError(t, err)
	require.NotNil(t, got.Permissions)
	require.NotNil(t, got.Permissions.Restrictions)
	require.Equal(t, model.PermissionLevelAdmin, got.Permissions.Restrictions.Field.Write)
	require.Equal(t, model.PermissionLevelMember, got.Permissions.Restrictions.Value.Write)
	require.Equal(t, model.PermissionLevelMember, got.Permissions.Restrictions.Option.Write)
	require.Equal(t, model.PermissionLevelEveryone, got.Permissions.Restrictions.Value.Read)
	require.Equal(t, model.PermissionLevelEveryone, got.Permissions.Restrictions.Option.Read)
}

func TestPropertyPermissionsBackfillConvertsFieldsWrittenAfterAnEarlierRun(t *testing.T) {
	th := Setup(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	// Setup(t) has already run the backfill once.
	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	// A release that predates the permissions object writes a field without
	// one, as an old node does during a rolling upgrade or while rolled back.
	// Seeded with raw SQL for the same reason as in
	// TestPropertyPermissionsBackfillStoredColumns.
	fieldID := model.NewId()
	now := model.GetMillis()
	_, err := th.Store.GetInternalMasterDB().Exec(
		`INSERT INTO PropertyFields
		(ID, GroupID, Name, Type, Attrs, TargetID, TargetType, ObjectType, CreateAt, UpdateAt, DeleteAt, PermissionField, PermissionValues, PermissionOptions)
		VALUES ($1, $2, $3, 'text', '{}'::jsonb, '', 'system', 'user', $4, $5, 0, $6, $7, $8)`,
		fieldID, group.ID, "written-by-an-older-release", now, now, "sysadmin", "member", "sysadmin",
	)
	require.NoError(t, err)

	require.NoError(t, th.Server.doSetupPropertyPermissionsBackfill(th.Context))

	got, err := th.Store.PropertyField().Get(th.Context, group.ID, fieldID)
	require.NoError(t, err)
	require.NotNil(t, got.Permissions, "a later startup must convert a field written without a permissions object")
	assert.Equal(t, model.PermissionLevelMember, got.Permissions.Restrictions.Value.Write)
}

var expectedOSPlatformOptions = []string{"macos", "windows", "linux", "ios", "android"}

func sessionAttributeFieldByName(t *testing.T, th *TestHelper, groupID, name string) *model.PropertyField {
	t.Helper()

	fields, appErr := th.App.SearchPropertyFields(th.Context, groupID, model.PropertyFieldSearchOpts{PerPage: 100})
	require.Nil(t, appErr)
	for _, field := range fields {
		if field.Name == name {
			return field
		}
	}

	require.FailNowf(t, "session attribute field not found", "field %q was not seeded", name)
	return nil
}

func sessionAttributeOptions(t *testing.T, field *model.PropertyField) model.PropertyOptions[*model.PluginPropertyOption] {
	t.Helper()

	options, err := model.NewPropertyOptionsFromFieldAttrs[*model.PluginPropertyOption](field.Attrs[model.PropertyFieldAttributeOptions])
	require.NoError(t, err)
	return options
}

func sessionAttributeOptionNames(t *testing.T, field *model.PropertyField) []string {
	t.Helper()

	options := sessionAttributeOptions(t, field)
	names := make([]string, 0, len(options))
	for _, option := range options {
		names = append(names, option.GetName())
	}
	return names
}

func schemaSessionAttributeOptionNames(t *testing.T, groupID, name string) []string {
	t.Helper()

	for _, field := range model.SessionAttributeSystemFields(groupID) {
		if field.Name == name {
			return sessionAttributeOptionNames(t, field)
		}
	}

	require.FailNowf(t, "session attribute field not found", "field %q is not declared by the schema", name)
	return nil
}

func sessionAttributeOptionIDsByName(t *testing.T, field *model.PropertyField) map[string]string {
	t.Helper()

	options := sessionAttributeOptions(t, field)
	idsByName := make(map[string]string, len(options))
	for _, option := range options {
		idsByName[option.GetName()] = option.GetID()
	}
	return idsByName
}

func TestDoSetupSessionAttributesProperties(t *testing.T) {
	expectedFieldCount := len(model.SessionAttributeSystemFields("group-id"))

	t.Run("fresh install seeds the group and fields", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
		require.Nil(t, appErr)
		require.NotNil(t, group)
		require.Equal(t, model.SessionAttributesPropertyGroupName, group.Name)

		fields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, fields, expectedFieldCount)

		fieldsByName := make(map[string]*model.PropertyField, len(fields))
		for _, field := range fields {
			fieldsByName[field.Name] = field

			require.Equal(t, model.PropertyFieldObjectTypeSession, field.ObjectType, "field %q object type", field.Name)
			require.Equal(t, string(model.PropertyFieldTargetLevelSystem), field.TargetType, "field %q target type", field.Name)
			require.False(t, field.Protected, "field %q must not be protected", field.Name)
			require.NotNil(t, field.PermissionField)
			require.Equal(t, model.PermissionLevelSysadmin, *field.PermissionField, "field %q permission_field", field.Name)
			require.NotNil(t, field.PermissionValues)
			require.Equal(t, model.PermissionLevelSysadmin, *field.PermissionValues, "field %q permission_values", field.Name)
			require.Equal(t, false, field.Attrs["enabled"], "field %q must seed disabled", field.Name)
			require.NotEmpty(t, field.Attrs[model.SAAttrDisplayName], "field %q must seed a display name", field.Name)
		}

		ipField := fieldsByName[model.SessionAttributesPropertyFieldIPAddress]
		require.NotNil(t, ipField)
		require.Equal(t, model.PropertyFieldTypeText, ipField.Type)

		networkField := fieldsByName[model.SessionAttributesPropertyFieldNetworkInterfaceType]
		require.NotNil(t, networkField)
		require.Equal(t, model.PropertyFieldTypeSelect, networkField.Type)
		require.NotNil(t, networkField.Attrs[model.PropertyFieldAttributeOptions])

		// The typed attrs must survive the DB round trip so the app reads back what it seeded.
		saField, err := model.SAFieldFromPropertyField(networkField)
		require.NoError(t, err)
		require.Equal(t, model.SessionAttributesDisplayNameNetworkInterfaceType, saField.Attrs.DisplayName)
		require.Equal(t, model.SessionAttributeDefaultTTLNetworkIdentity, saField.Attrs.TTLSeconds)
		require.Equal(t, model.SessionAttributeDefaultGraceNetworkIdentity, saField.Attrs.GracePeriodSeconds)
		require.ElementsMatch(t,
			[]string{model.SessionAttributePlatformDesktop, model.SessionAttributePlatformMobile},
			saField.Attrs.Platforms,
		)
	})

	t.Run("os_platform seeds as a select with the known platform values", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
		require.Nil(t, appErr)

		field := sessionAttributeFieldByName(t, th, group.ID, model.SessionAttributesPropertyFieldOSPlatform)
		require.Equal(t, model.PropertyFieldTypeSelect, field.Type)
		require.Equal(t, expectedOSPlatformOptions, sessionAttributeOptionNames(t, field))
		require.True(t, model.IsValidSessionAttributeValue(field, "windows"))
		require.False(t, model.IsValidSessionAttributeValue(field, "darwin"))
	})

	t.Run("converts a legacy text os_platform field into a select", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
		require.Nil(t, appErr)

		// Restore the pre-conversion shape a server upgrade would find: free
		// text with no options. Written with a system-caller context so
		// SessionAttributesHook treats it as a system caller, the same way the
		// seed itself does.
		field := sessionAttributeFieldByName(t, th, group.ID, model.SessionAttributesPropertyFieldOSPlatform)
		field.Type = model.PropertyFieldTypeText
		delete(field.Attrs, model.PropertyFieldAttributeOptions)
		_, _, _, err := th.Server.propertyService.UpdatePropertyFields(RequestContextWithCallerID(th.Context, model.CallerIDSessionAttributesSystem), group.ID, []*model.PropertyField{field})
		require.NoError(t, err)

		require.NoError(t, th.Server.doSetupSessionAttributesProperties())

		converted := sessionAttributeFieldByName(t, th, group.ID, model.SessionAttributesPropertyFieldOSPlatform)
		require.Equal(t, model.PropertyFieldTypeSelect, converted.Type)
		require.Equal(t, expectedOSPlatformOptions, sessionAttributeOptionNames(t, converted))
		require.True(t, model.IsValidSessionAttributeValue(converted, "windows"))
	})

	t.Run("re-seeding preserves select option IDs", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
		require.Nil(t, appErr)

		before := sessionAttributeOptionIDsByName(t, sessionAttributeFieldByName(t, th, group.ID, model.SessionAttributesPropertyFieldOSPlatform))
		require.Len(t, before, len(expectedOSPlatformOptions))

		require.NoError(t, th.Server.doSetupSessionAttributesProperties())

		after := sessionAttributeOptionIDsByName(t, sessionAttributeFieldByName(t, th, group.ID, model.SessionAttributesPropertyFieldOSPlatform))
		require.Equal(t, before, after, "re-seeding must not regenerate option IDs")
	})

	t.Run("adds newly declared options to an already-seeded select", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
		require.Nil(t, appErr)

		// Restore what an upgrading server finds: the field as it was seeded
		// before "Android" joined the schema.
		field := sessionAttributeFieldByName(t, th, group.ID, model.SessionAttributesPropertyFieldUserAgentPlatform)
		persisted := sessionAttributeOptions(t, field)
		trimmed := make([]any, 0, len(persisted))
		for _, option := range persisted {
			if option.GetName() == "Android" {
				continue
			}
			trimmed = append(trimmed, map[string]any{"id": option.GetID(), "name": option.GetName()})
		}
		require.Len(t, trimmed, len(persisted)-1)
		field.Attrs[model.PropertyFieldAttributeOptions] = trimmed
		// System-caller context, same as the seed and the sibling upgrade
		// subtests: SessionAttributesHook otherwise reads the existing field
		// through RequestContextWithMaster, which panics on a nil rctx.
		_, _, _, err := th.Server.propertyService.UpdatePropertyFields(RequestContextWithCallerID(th.Context, model.CallerIDSessionAttributesSystem), group.ID, []*model.PropertyField{field})
		require.NoError(t, err)

		before := sessionAttributeOptionIDsByName(t, sessionAttributeFieldByName(t, th, group.ID, model.SessionAttributesPropertyFieldUserAgentPlatform))
		require.NotContains(t, before, "Android")

		require.NoError(t, th.Server.doSetupSessionAttributesProperties())

		updated := sessionAttributeFieldByName(t, th, group.ID, model.SessionAttributesPropertyFieldUserAgentPlatform)
		require.Equal(t,
			schemaSessionAttributeOptionNames(t, group.ID, model.SessionAttributesPropertyFieldUserAgentPlatform),
			sessionAttributeOptionNames(t, updated),
		)
		require.True(t, model.IsValidSessionAttributeValue(updated, "Android"))

		after := sessionAttributeOptionIDsByName(t, updated)
		require.NotEmpty(t, after["Android"], "the new option must be assigned an ID")
		for name, id := range before {
			require.Equal(t, id, after[name], "option %q must keep its ID", name)
		}
	})

	t.Run("re-running is idempotent", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
		require.Nil(t, appErr)

		before, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, before, expectedFieldCount)

		err := th.Server.doSetupSessionAttributesProperties()
		require.NoError(t, err)

		after, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, after, expectedFieldCount, "re-running must not create duplicate fields")
	})

	t.Run("backfills operators on legacy fields missing attrs.operators", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
		require.Nil(t, appErr)

		field := sessionAttributeFieldByName(t, th, group.ID, model.SessionAttributesPropertyFieldIPAddress)
		delete(field.Attrs, model.NativeAttributeAttrOperators)
		_, _, _, err := th.Server.propertyService.UpdatePropertyFields(RequestContextWithCallerID(th.Context, model.CallerIDSessionAttributesSystem), group.ID, []*model.PropertyField{field})
		require.NoError(t, err)

		require.NoError(t, th.Server.doSetupSessionAttributesProperties())

		updated := sessionAttributeFieldByName(t, th, group.ID, model.SessionAttributesPropertyFieldIPAddress)
		require.NotNil(t, updated.Attrs[model.NativeAttributeAttrOperators])
	})

	t.Run("concurrent runs tolerate update conflicts", func(t *testing.T) {
		th := Setup(t)

		// Fields already exist from Setup. Every goroutine runs the seed body
		// and races on the same UpdateAt timestamps. Only one wins; the rest
		// must tolerate the resulting ErrConflict rather than failing.
		const runners = 5
		errs := make([]error, runners)
		var wg sync.WaitGroup
		wg.Add(runners)
		for i := range runners {
			go func() {
				defer wg.Done()
				errs[i] = th.Server.doSetupSessionAttributesProperties()
			}()
		}
		wg.Wait()

		for i, err := range errs {
			require.NoError(t, err, "runner %d must not fail on concurrent update", i)
		}

		group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
		require.Nil(t, appErr)
		fields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, fields, expectedFieldCount)
	})

	t.Run("upgrading a field written before the permissions object existed", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
		require.Nil(t, appErr)

		fields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, fields, expectedFieldCount)

		// Roll every field back to the shape a pre-effort install's row is in:
		// legacy columns only, no permissions object at all. The hook refuses
		// that outright regardless of caller, so seedSessionAttributeFields'
		// own subsequent search and update would fail here without
		// ConvertSystemOwnedFields running ahead of them.
		expectedUpdateAts := make(map[string]int64, len(fields))
		for _, f := range fields {
			expectedUpdateAts[f.ID] = f.UpdateAt
			f.Permissions = nil
		}
		_, err := th.Store.PropertyField().Update(group.ID, fields, expectedUpdateAts)
		require.NoError(t, err)

		require.NoError(t, th.Server.doSetupSessionAttributesProperties())

		after, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
		require.Nil(t, appErr)
		require.Len(t, after, expectedFieldCount)
		for _, f := range after {
			require.NotNil(t, f.Permissions, "field %q must be converted", f.Name)
			require.NotNil(t,
				f.Permissions.MatchingGrant(model.PropertyOwnerTypeService, model.SessionAttributesPropertyGroupName, "", model.PropertyActionFieldWrite),
				"field %q must carry the session_attributes service grant", f.Name)
		}
	})
}

func TestDoSessionAttributesMinDurationMigration(t *testing.T) {
	setDurations := func(t *testing.T, th *TestHelper, groupID, name string, ttl, grace int) {
		t.Helper()
		field := sessionAttributeFieldByName(t, th, groupID, name)
		field.Attrs[model.SAAttrTTLSeconds] = ttl
		field.Attrs[model.SAAttrGracePeriodSeconds] = grace
		_, _, _, err := th.Server.propertyService.UpdatePropertyFields(RequestContextWithCallerID(th.Context, model.CallerIDSessionAttributesSystem), groupID, []*model.PropertyField{field})
		require.NoError(t, err)
	}

	getDurations := func(t *testing.T, th *TestHelper, groupID, name string) (int, int) {
		t.Helper()
		saField, err := model.SAFieldFromPropertyField(sessionAttributeFieldByName(t, th, groupID, name))
		require.NoError(t, err)
		return saField.Attrs.TTLSeconds, saField.Attrs.GracePeriodSeconds
	}

	t.Run("raises sub-minute TTLs and grace periods to one minute and leaves the rest alone", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
		require.Nil(t, appErr)

		_, err := th.Store.System().PermanentDeleteByName(sessionAttributesMinDurationMigrationKey)
		require.NoError(t, err)

		setDurations(t, th, group.ID, model.SessionAttributesPropertyFieldIPAddress, 15, 15)
		setDurations(t, th, group.ID, model.SessionAttributesPropertyFieldVPNActive, 30, 3600)
		setDurations(t, th, group.ID, model.SessionAttributesPropertyFieldSSID, 3600, 30)
		setDurations(t, th, group.ID, model.SessionAttributesPropertyFieldOSVersion, 3600, 300)

		require.NoError(t, th.Server.doSessionAttributesMinDurationMigration())

		ttl, grace := getDurations(t, th, group.ID, model.SessionAttributesPropertyFieldIPAddress)
		require.Equal(t, model.SessionAttributeMinDurationSeconds, ttl)
		require.Equal(t, model.SessionAttributeMinDurationSeconds, grace)

		ttl, grace = getDurations(t, th, group.ID, model.SessionAttributesPropertyFieldVPNActive)
		require.Equal(t, model.SessionAttributeMinDurationSeconds, ttl)
		require.Equal(t, 3600, grace)

		ttl, grace = getDurations(t, th, group.ID, model.SessionAttributesPropertyFieldSSID)
		require.Equal(t, 3600, ttl)
		require.Equal(t, model.SessionAttributeMinDurationSeconds, grace)

		ttl, grace = getDurations(t, th, group.ID, model.SessionAttributesPropertyFieldOSVersion)
		require.Equal(t, 3600, ttl)
		require.Equal(t, 300, grace)

		ttl, grace = getDurations(t, th, group.ID, model.SessionAttributesPropertyFieldHardwareID)
		require.Equal(t, model.SessionAttributeDefaultTTLIdentity, ttl)
		require.Equal(t, model.SessionAttributeDefaultGraceIdentity, grace)

		data, sysErr := th.Store.System().GetByName(sessionAttributesMinDurationMigrationKey)
		require.NoError(t, sysErr)
		require.Equal(t, "true", data.Value)
	})

	t.Run("does not run again once marked complete", func(t *testing.T) {
		th := Setup(t)

		group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
		require.Nil(t, appErr)

		setDurations(t, th, group.ID, model.SessionAttributesPropertyFieldIPAddress, 15, 15)

		require.NoError(t, th.Server.doSessionAttributesMinDurationMigration())

		ttl, grace := getDurations(t, th, group.ID, model.SessionAttributesPropertyFieldIPAddress)
		require.Equal(t, 15, ttl)
		require.Equal(t, 15, grace)
	})
}

// lockToMasterSpyStore records when doAppMigrations locks and unlocks the store
// relative to the store access the migrations themselves make.
type lockToMasterSpyStore struct {
	store.Store

	mu     sync.Mutex
	events []string
}

func (s *lockToMasterSpyStore) record(event string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
}

func (s *lockToMasterSpyStore) snapshot() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.events...)
}

func (s *lockToMasterSpyStore) LockToMaster() {
	s.record("lock")
	s.Store.LockToMaster()
}

func (s *lockToMasterSpyStore) UnlockFromMaster() {
	s.record("unlock")
	s.Store.UnlockFromMaster()
}

func (s *lockToMasterSpyStore) System() store.SystemStore {
	s.record("system")
	return s.Store.System()
}

func TestDoRestrictUnauthenticatedWebappPluginsConfigMigration(t *testing.T) {
	mainHelper.Parallel(t)

	setup := func(t *testing.T, migrationDone bool, userCount int64) (*TestHelper, *mocks.SystemStore) {
		th := SetupWithStoreMock(t)
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.RestrictUnauthenticatedWebappPlugins = true
		})

		mockStore := th.App.Srv().Store().(*mocks.Store)
		mockSystemStore := mocks.SystemStore{}
		if migrationDone {
			mockSystemStore.On("GetByName", restrictUnauthenticatedWebappPluginsMigrationKey).Return(&model.System{Name: restrictUnauthenticatedWebappPluginsMigrationKey, Value: "true"}, nil)
		} else {
			mockSystemStore.On("GetByName", restrictUnauthenticatedWebappPluginsMigrationKey).Return(nil, store.NewErrNotFound("System", restrictUnauthenticatedWebappPluginsMigrationKey))
			mockSystemStore.On("SaveOrUpdate", &model.System{Name: restrictUnauthenticatedWebappPluginsMigrationKey, Value: "true"}).Return(nil)
		}
		mockUserStore := mocks.UserStore{}
		mockUserStore.On("Count", model.UserCountOptions{IncludeDeleted: true, IncludeBotAccounts: true}).Return(userCount, nil)
		mockStore.On("System").Return(&mockSystemStore)
		mockStore.On("User").Return(&mockUserStore)

		// Config listeners triggered by the config update compute the client config.
		mockUserStore.On("Count", mock.Anything).Return(userCount, nil).Maybe()
		mockPostStore := mocks.PostStore{}
		mockPostStore.On("GetMaxPostSize").Return(model.PostMessageMaxBytesV2, nil).Maybe()
		mockStore.On("Post").Return(&mockPostStore).Maybe()
		mockSystemStore.On("GetByName", mock.Anything).Return(&model.System{Value: "10"}, nil).Maybe()
		mockStore.On("GetDBSchemaVersion").Return(1, nil).Maybe()

		return th, &mockSystemStore
	}

	t.Run("new installation keeps the restriction enabled", func(t *testing.T) {
		th, mockSystemStore := setup(t, false, 0)

		require.NoError(t, th.App.Srv().doRestrictUnauthenticatedWebappPluginsConfigMigration())

		assert.True(t, *th.App.Config().PluginSettings.RestrictUnauthenticatedWebappPlugins)
		mockSystemStore.AssertCalled(t, "SaveOrUpdate", mock.Anything)
	})

	t.Run("existing installation disables the restriction", func(t *testing.T) {
		th, mockSystemStore := setup(t, false, 5)

		require.NoError(t, th.App.Srv().doRestrictUnauthenticatedWebappPluginsConfigMigration())

		assert.False(t, *th.App.Config().PluginSettings.RestrictUnauthenticatedWebappPlugins)
		mockSystemStore.AssertCalled(t, "SaveOrUpdate", mock.Anything)
	})

	t.Run("completed migration does not override the admin's choice", func(t *testing.T) {
		th, mockSystemStore := setup(t, true, 5)

		require.NoError(t, th.App.Srv().doRestrictUnauthenticatedWebappPluginsConfigMigration())

		assert.True(t, *th.App.Config().PluginSettings.RestrictUnauthenticatedWebappPlugins)
		mockSystemStore.AssertNotCalled(t, "SaveOrUpdate", mock.Anything)
	})
}

// Guard, not a reproduction: storetest configures no replicas, so GetReplica already
// returns master and the race cannot be staged here. It pins that doAppMigrations
// brackets its work in the master lock; it does not exercise the routing of individual
// reads, as propertyService holds store handles captured before the spy wraps them.
func TestDoAppMigrationsRunsLockedToMaster(t *testing.T) {
	th := Setup(t)

	spy := &lockToMasterSpyStore{Store: th.Server.Store()}
	th.Server.SetStore(spy)
	t.Cleanup(func() { th.Server.SetStore(spy.Store) })

	th.Server.doAppMigrations()

	events := spy.snapshot()
	require.GreaterOrEqual(t, len(events), 3, "expected migrations to access the store between lock and unlock")
	require.Equal(t, "lock", events[0], "migrations must lock to master before touching the store")
	require.Equal(t, "unlock", events[len(events)-1], "migrations must release the lock once finished")
	require.Contains(t, events[1:len(events)-1], "system", "migration store access must happen while locked to master")
}

func TestChangePolicyRemoval_RunsOnce(t *testing.T) {
	th := Setup(t)
	group, regErr := th.Server.propertyService.RegisterPropertyGroup(&model.PropertyGroup{Name: model.NewId(), Version: model.PropertyGroupVersionV2})
	require.NoError(t, regErr)
	seed := func() *model.PropertyField {
		field, err := th.Store.PropertyField().Create(&model.PropertyField{
			GroupID: group.ID, Name: "f" + model.NewId()[:8], Type: model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeChannel, TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever},
		})
		require.NoError(t, err)
		return field
	}
	_, err := th.Store.System().PermanentDeleteByName(changePolicyRemovalKey)
	require.NoError(t, err)
	first := seed()

	require.NoError(t, th.Server.doSetupChangePolicyRemoval(th.Context))
	got, err := th.Store.PropertyField().Get(th.Context, group.ID, first.ID)
	require.NoError(t, err)
	require.NotContains(t, got.Attrs, model.PropertyFieldAttrChangePolicy)
	data, err := th.Store.System().GetByName(changePolicyRemovalKey)
	require.NoError(t, err)
	require.Equal(t, "true", data.Value)

	second := seed()
	require.NoError(t, th.Server.doSetupChangePolicyRemoval(th.Context))
	got, err = th.Store.PropertyField().Get(th.Context, group.ID, second.ID)
	require.NoError(t, err)
	require.Equal(t, model.PropertyFieldChangePolicyNever, got.Attrs[model.PropertyFieldAttrChangePolicy], "a second call must not read fields")
}

func TestDoFirstAdminSetupCompleteMigration(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	runMigration := func(t *testing.T) bool {
		t.Helper()
		_, err := th.App.Srv().Store().System().PermanentDeleteByName(FirstAdminSetupCompleteKey)
		require.NoError(t, err)

		require.NoError(t, th.Server.doFirstAdminSetupCompleteMigration())

		_, err = th.App.Srv().Store().System().GetByName(FirstAdminSetupCompleteKey)
		return err == nil
	}

	// createPostsUntil adds posts until Posts holds total rows.
	createPostsUntil := func(t *testing.T, total int64) {
		t.Helper()
		count, err := th.App.Srv().Store().Post().AnalyticsPostCount(&model.PostCountOptions{})
		require.NoError(t, err)
		require.LessOrEqual(t, count, total)
		for ; count < total; count++ {
			th.CreatePost(t, th.BasicChannel)
		}
	}

	t.Run("no teams", func(t *testing.T) {
		assert.False(t, runMigration(t))
	})

	th.InitBasic(t)

	t.Run("fewer posts than an existing installation has", func(t *testing.T) {
		createPostsUntil(t, 9)
		assert.False(t, runMigration(t))
	})

	t.Run("as many posts as an existing installation has", func(t *testing.T) {
		createPostsUntil(t, 10)
		assert.True(t, runMigration(t))
	})
}

type failingSetBackingStore struct {
	config.BackingStore
	setErr error
}

func (f *failingSetBackingStore) Set(cfg *model.Config) error {
	return f.setErr
}

func TestDoRestrictUnauthenticatedWebappPluginsConfigMigrationClusterConsistency(t *testing.T) {
	t.Run("peer loaded before migration reloads migrated false when skipping marked migration", func(t *testing.T) {
		th := Setup(t)
		th.CreateUser(t)

		_, err := th.Store.System().PermanentDeleteByName(restrictUnauthenticatedWebappPluginsMigrationKey)
		require.NoError(t, err)

		dsn := *th.App.Config().SqlSettings.DataSource
		baseCfg := th.App.Config().Clone()
		*baseCfg.ClusterSettings.Enable = false
		raw, err := json.MarshalIndent(baseCfg, "", "    ")
		require.NoError(t, err)
		var doc map[string]any
		require.NoError(t, json.Unmarshal(raw, &doc))
		delete(doc["PluginSettings"].(map[string]any), "RestrictUnauthenticatedWebappPlugins")
		stripped, err := json.MarshalIndent(doc, "", "    ")
		require.NoError(t, err)

		seedStore, err := config.NewDatabaseStore(dsn)
		require.NoError(t, err)
		t.Cleanup(func() { _ = seedStore.Close() })

		sum := sha256.Sum256(stripped)
		master := th.SQLStore.GetMaster()
		_, err = master.Exec("UPDATE Configurations SET Active = NULL WHERE Active")
		require.NoError(t, err)
		_, err = master.Exec(
			"INSERT INTO Configurations (Id, Value, CreateAt, Active, SHA) VALUES ($1, $2, $3, TRUE, $4)",
			model.NewId(), string(stripped), model.GetMillis(), hex.EncodeToString(sum[:]),
		)
		require.NoError(t, err)

		backing1, err := config.NewDatabaseStore(dsn)
		require.NoError(t, err)
		t.Cleanup(func() { _ = backing1.Close() })
		store1, err := config.NewStoreFromBacking(backing1, nil, false)
		require.NoError(t, err)

		backing2, err := config.NewDatabaseStore(dsn)
		require.NoError(t, err)
		t.Cleanup(func() { _ = backing2.Close() })
		store2, err := config.NewStoreFromBacking(backing2, nil, false)
		require.NoError(t, err)

		// Both pods booted before the migration ran: nil -> SetDefaults -> true.
		require.True(t, *store1.Get().PluginSettings.RestrictUnauthenticatedWebappPlugins)
		require.True(t, *store2.Get().PluginSettings.RestrictUnauthenticatedWebappPlugins)

		newPeer := func(cfgStore *config.Store) (*Server, *einterfacesmocks.ClusterInterface) {
			srv, srvErr := NewServer(
				ConfigStore(cfgStore),
				StoreOverride(th.Store),
				SkipPostInitialization(),
				DisableGlobalLogger(),
			)
			require.NoError(t, srvErr)
			t.Cleanup(srv.Shutdown)

			clusterSpy := &einterfacesmocks.ClusterInterface{}
			clusterSpy.On("ConfigChanged", mock.Anything, mock.Anything, true).Return(nil).Maybe()
			clusterSpy.On("SendClusterMessage", mock.Anything).Return().Maybe()
			clusterSpy.On("StopInterNodeCommunication").Return().Maybe()
			clusterSpy.On("Shutdown").Return().Maybe()
			clusterSpy.On("IsLeader").Return(true).Maybe()
			srv.Platform().SetCluster(clusterSpy)
			return srv, clusterSpy
		}

		s1, cluster1 := newPeer(store1)
		s2, _ := newPeer(store2)

		// Pod 1 runs the migration: persists false, notifies cluster, and records marker.
		require.NoError(t, s1.doRestrictUnauthenticatedWebappPluginsConfigMigration())
		cluster1.AssertCalled(t, "ConfigChanged", mock.Anything, mock.Anything, true)

		// Pod 2 sees the marker and reloads from DB instead of keeping stale true.
		require.NoError(t, s2.doRestrictUnauthenticatedWebappPluginsConfigMigration())

		assert.False(t, *s1.Config().PluginSettings.RestrictUnauthenticatedWebappPlugins)
		assert.False(t, *s2.Config().PluginSettings.RestrictUnauthenticatedWebappPlugins)
	})

	t.Run("failed config persist returns error and does not mark migration complete", func(t *testing.T) {
		th := Setup(t)
		th.CreateUser(t)

		_, err := th.Store.System().PermanentDeleteByName(restrictUnauthenticatedWebappPluginsMigrationKey)
		require.NoError(t, err)

		baseCfg := th.App.Config().Clone()
		*baseCfg.PluginSettings.RestrictUnauthenticatedWebappPlugins = true
		memStore, err := config.NewMemoryStoreWithOptions(&config.MemoryStoreOptions{InitialConfig: baseCfg})
		require.NoError(t, err)
		cfgStore, err := config.NewStoreFromBacking(&failingSetBackingStore{
			BackingStore: memStore,
			setErr:       errors.New("simulated persist failure"),
		}, nil, false)
		require.NoError(t, err)

		srv, err := NewServer(
			ConfigStore(cfgStore),
			StoreOverride(th.Store),
			SkipPostInitialization(),
			DisableGlobalLogger(),
		)
		require.NoError(t, err)
		t.Cleanup(srv.Shutdown)

		err = srv.doRestrictUnauthenticatedWebappPluginsConfigMigration()
		require.Error(t, err)

		_, getErr := th.Store.System().GetByName(restrictUnauthenticatedWebappPluginsMigrationKey)
		_, isNotFound := errors.AsType[*store.ErrNotFound](getErr)
		assert.True(t, isNotFound, "migration marker must not be written when persisting config fails")
	})
}

func TestConfigMigrationsReloadOnSkipAndPersistFail(t *testing.T) {
	tests := []struct {
		name      string
		markerKey string
		setFalse  func(*model.Config)
		setTrue   func(*model.Config)
		getVal    func(*model.Config) bool
		run       func(*Server) error
	}{
		{
			name:      "content extraction",
			markerKey: ContentExtractionConfigDefaultTrueMigrationKey,
			setFalse:  func(c *model.Config) { c.FileSettings.ExtractContent = new(false) },
			setTrue:   func(c *model.Config) { c.FileSettings.ExtractContent = new(true) },
			getVal:    func(c *model.Config) bool { return *c.FileSettings.ExtractContent },
			run:       func(s *Server) error { return s.doContentExtractionConfigDefaultTrueMigration() },
		},
		{
			name:      "post priority",
			markerKey: postPriorityConfigDefaultTrueMigrationKey,
			setFalse:  func(c *model.Config) { c.ServiceSettings.PostPriority = new(false) },
			setTrue:   func(c *model.Config) { c.ServiceSettings.PostPriority = new(true) },
			getVal:    func(c *model.Config) bool { return *c.ServiceSettings.PostPriority },
			run:       func(s *Server) error { return s.doPostPriorityConfigDefaultTrueMigration() },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name+"/reload on skip", func(t *testing.T) {
			th := Setup(t)

			baseCfg := th.App.Config().Clone()
			tc.setFalse(baseCfg)
			memStore, err := config.NewMemoryStoreWithOptions(&config.MemoryStoreOptions{InitialConfig: baseCfg})
			require.NoError(t, err)
			cfgStore, err := config.NewStoreFromBacking(memStore, nil, false)
			require.NoError(t, err)

			srv, err := NewServer(
				ConfigStore(cfgStore),
				StoreOverride(th.Store),
				SkipPostInitialization(),
				DisableGlobalLogger(),
			)
			require.NoError(t, err)
			t.Cleanup(srv.Shutdown)

			// Simulate a peer having persisted the migrated value and written the completion marker.
			migratedCfg := baseCfg.Clone()
			tc.setTrue(migratedCfg)
			require.NoError(t, memStore.Set(migratedCfg))
			require.NoError(t, th.Store.System().SaveOrUpdate(&model.System{Name: tc.markerKey, Value: "true"}))

			require.False(t, tc.getVal(srv.Config()))
			require.NoError(t, tc.run(srv))
			assert.True(t, tc.getVal(srv.Config()))
		})

		t.Run(tc.name+"/persist fail does not write marker", func(t *testing.T) {
			th := Setup(t)

			_, err := th.Store.System().PermanentDeleteByName(tc.markerKey)
			require.NoError(t, err)

			baseCfg := th.App.Config().Clone()
			tc.setFalse(baseCfg)
			memStore, err := config.NewMemoryStoreWithOptions(&config.MemoryStoreOptions{InitialConfig: baseCfg})
			require.NoError(t, err)
			cfgStore, err := config.NewStoreFromBacking(&failingSetBackingStore{
				BackingStore: memStore,
				setErr:       errors.New("simulated persist failure"),
			}, nil, false)
			require.NoError(t, err)

			srv, err := NewServer(
				ConfigStore(cfgStore),
				StoreOverride(th.Store),
				SkipPostInitialization(),
				DisableGlobalLogger(),
			)
			require.NoError(t, err)
			t.Cleanup(srv.Shutdown)

			require.Error(t, tc.run(srv))

			_, getErr := th.Store.System().GetByName(tc.markerKey)
			_, isNotFound := errors.AsType[*store.ErrNotFound](getErr)
			assert.True(t, isNotFound, "migration marker must not be written when persisting config fails")
		})
	}
}
