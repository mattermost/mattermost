// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// maskingFailureLogMessage is logMaskingFailure's message in masking.go --
// duplicated here rather than exported, since a test asserting the exact
// wording is what would catch that message silently drifting from what an
// operator actually sees in the log.
const maskingFailureLogMessage = "Hiding a masked property value because what the caller may see of it could not be established"

// captureMaskingFailureLog attaches a buffer to th's logger so a test can
// prove logMaskingFailure actually ran, rather than only observing the value
// it hides -- a broken filter and a caller who holds nothing both hide the
// value, and only the log line tells them apart.
func captureMaskingFailureLog(t *testing.T, th *TestHelper) *mlog.Buffer {
	t.Helper()
	logger, ok := th.Context.Logger().(*mlog.Logger)
	require.True(t, ok, "test context logger must be a concrete *mlog.Logger to attach a capture target")
	// Logging is asynchronous: records an earlier step queued but the logger has
	// not dispatched yet would otherwise reach the new target.
	require.NoError(t, logger.Flush())
	buffer := &mlog.Buffer{}
	require.NoError(t, mlog.AddWriterTarget(logger, buffer, true, mlog.StdAll...))
	return buffer
}

// requireMaskingFailureLogged flushes th's logger and asserts buffer holds
// exactly one masking-failure log entry naming fieldID and valueID.
func requireMaskingFailureLogged(t *testing.T, th *TestHelper, buffer *mlog.Buffer, fieldID, valueID string) {
	t.Helper()
	logger, ok := th.Context.Logger().(*mlog.Logger)
	require.True(t, ok)
	require.NoError(t, logger.Flush())

	logOutput := buffer.String()
	found := false
	for _, e := range testlib.ParseLogEntries(t, strings.NewReader(logOutput)) {
		if e.Msg == maskingFailureLogMessage {
			found = true
			break
		}
	}
	assert.True(t, found, "expected a masking-failure log entry with message %q, got: %s", maskingFailureLogMessage, logOutput)
	assert.Contains(t, logOutput, fieldID)
	assert.Contains(t, logOutput, valueID)
}

// countingPropertyFieldStore wraps a store.PropertyFieldStore and counts
// calls to Get and GetLinkedFields, so a test can assert a batch resolution
// loaded a template once rather than once per field it was asked about, or
// that a dependents query ran only when a template's option.read tier
// tightened, not on every update.
type countingPropertyFieldStore struct {
	store.PropertyFieldStore
	gets         int
	linkedFields int
	rankReads    int
}

func (c *countingPropertyFieldStore) GetOptionRanks(field *model.PropertyField, optionIDs []string) (map[string]int64, error) {
	c.rankReads++
	return c.PropertyFieldStore.GetOptionRanks(field, optionIDs)
}

func (c *countingPropertyFieldStore) Get(rctx request.CTX, groupID, id string) (*model.PropertyField, error) {
	c.gets++
	return c.PropertyFieldStore.Get(rctx, groupID, id)
}

func (c *countingPropertyFieldStore) GetLinkedFields(fieldIDs, excludeIDs []string) ([]*model.PropertyField, error) {
	c.linkedFields++
	return c.PropertyFieldStore.GetLinkedFields(fieldIDs, excludeIDs)
}

// countingOptionPageStore counts the option pages read from the store, so a
// test can assert a listing the hook refused never reached it.
type countingOptionPageStore struct {
	store.PropertyFieldStore
	pages int
}

func (c *countingOptionPageStore) GetFieldOptions(field *model.PropertyField, cursorCreateAt int64, cursorID string, perPage int, filter *model.PropertyFieldOptionPageFilter) (*model.PropertyFieldOptionPage, error) {
	c.pages++
	return c.PropertyFieldStore.GetFieldOptions(field, cursorCreateAt, cursorID, perPage, filter)
}

func TestResolveFieldMasking(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	h := th.service.accessControlHookForTests()
	require.NotNil(t, h)

	// newTemplate creates a real link-source template: object_type:template,
	// the only object type CreatePropertyField accepts as a link source.
	newTemplate := func(name string) *model.PropertyField {
		created, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       name,
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		require.NoError(t, err)
		return created
	}

	// newUserField creates a standalone object_type:user field with no link.
	newUserField := func(name string) *model.PropertyField {
		created, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       name,
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		require.NoError(t, err)
		return created
	}

	// newLinkedField links to a real template through the service, the way a
	// linked field (and a template's mask_by_field_id holdings field, which
	// must link back to its template) is created in production.
	newLinkedField := func(name string, templateID string) *model.PropertyField {
		created, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          name,
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &templateID,
		})
		require.NoError(t, err)
		return created
	}

	// newLinkedFieldDirect is newLinkedField, but straight through the store:
	// for a link created after its template is already masked, the service's
	// create-time gate requires a caller holding field.write on the template,
	// which none of these fixtures models -- these tests are about how a read
	// resolves masking, not about who may create the link, so it is bypassed
	// the same way CreatePropertyFieldDirect always is.
	newLinkedFieldDirect := func(name string, templateID string) *model.PropertyField {
		return th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          name,
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &templateID,
		})
	}

	// setMasking persists masking directly through the store rather than the
	// service, for a template or an unlinked field -- the two object shapes
	// PropertyField.IsValid allows to carry masking. A linked field's own
	// masking is set on the in-memory struct instead, without going through this
	// helper; see the subtests that do that for why.
	setMasking := func(field *model.PropertyField, masking *model.Masking) *model.PropertyField {
		field.Permissions = &model.Permissions{Masking: masking}
		updated, err := th.dbStore.PropertyField().Update(field.GroupID, []*model.PropertyField{field}, nil)
		require.NoError(t, err)
		return updated[0]
	}

	t.Run("unmasked field with an unmasked template resolves to nothing", func(t *testing.T) {
		template := newTemplate("Template-Unmasked")
		linked := newLinkedField("Linked-Unmasked", template.ID)

		fm, err := h.resolveFieldMasking(th.Context, linked)
		require.NoError(t, err)
		assert.Nil(t, fm.masking)
	})

	t.Run("field with its own empty masking and no template: holdings are itself", func(t *testing.T) {
		field := setMasking(newUserField("Standalone-Masked"), &model.Masking{})

		fm, err := h.resolveFieldMasking(th.Context, field)
		require.NoError(t, err)
		require.NotNil(t, fm.masking)
		assert.Equal(t, field.ID, fm.holdingsFieldID)
	})

	t.Run("linked field with no masking of its own whose template is masked: holdings come from the template's mask_by_field_id", func(t *testing.T) {
		template := newTemplate("Template-MaskByFieldID")
		holdings := newLinkedField("Holdings-ForTemplate", template.ID)
		template = setMasking(template, &model.Masking{MaskByFieldID: holdings.ID})
		linked := newLinkedFieldDirect("Linked-UsesTemplateHoldings", template.ID)

		fm, err := h.resolveFieldMasking(th.Context, linked)
		require.NoError(t, err)
		require.NotNil(t, fm.masking)
		assert.Equal(t, holdings.ID, fm.holdingsFieldID)
	})

	// object_type:template always requires mask_by_field_id when masked
	// (Masking.isValid), so a masked template with none can only exist by
	// reaching the field it masks through something other than an
	// object_type:template link source -- which is exactly the case this
	// package's "resolution is flat" rule has to handle regardless of how the
	// linked-to field got its masking. Built by going straight to the store,
	// bypassing the service's "can only link to template fields" business
	// rule the way CreatePropertyFieldDirect always does, since the model
	// itself imposes no such restriction.
	t.Run("linked field whose masked template sets no mask_by_field_id: holdings come from the field itself", func(t *testing.T) {
		source := setMasking(newUserField("Source-NoHoldings"), &model.Masking{})
		linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "Linked-FallsBackToSelf",
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &source.ID,
		})

		fm, err := h.resolveFieldMasking(th.Context, linked)
		require.NoError(t, err)
		require.NotNil(t, fm.masking)
		assert.Equal(t, linked.ID, fm.holdingsFieldID)
	})

	t.Run("linked field carrying its own masking, linked to a masked template: the template's object applies and the field's own is ignored", func(t *testing.T) {
		template := newTemplate("Template-Ceiling")
		holdings := newLinkedField("Holdings-ForCeiling", template.ID)
		template = setMasking(template, &model.Masking{
			MaskByFieldID: holdings.ID,
			Except:        []model.Identity{{Type: model.PropertyOwnerTypeUser, ID: model.NewId()}},
		})
		linked := newLinkedFieldDirect("Linked-OwnMaskingIgnored", template.ID)
		// PropertyField.IsValid rejects a linked field's own masking, so this
		// sets it on the in-memory struct without persisting: resolveFieldMasking
		// reads a linked field's masking off the struct it is handed and only
		// fetches the template from the store, so this proves the read path
		// ignores it regardless of what a save would allow.
		linked.Permissions = &model.Permissions{Masking: &model.Masking{}}

		fm, err := h.resolveFieldMasking(th.Context, linked)
		require.NoError(t, err)
		require.NotNil(t, fm.masking)
		assert.Equal(t, template.Permissions.Masking, fm.masking)
		assert.Equal(t, holdings.ID, fm.holdingsFieldID)
	})

	t.Run("linked field carrying its own masking, linked to an unmasked template: not masked", func(t *testing.T) {
		template := newTemplate("Template-UnmaskedCeiling")
		linked := newLinkedField("Linked-OwnMaskingOnUnmaskedTemplate", template.ID)
		linked.Permissions = &model.Permissions{Masking: &model.Masking{}}

		fm, err := h.resolveFieldMasking(th.Context, linked)
		require.NoError(t, err)
		assert.Nil(t, fm.masking)
	})

	t.Run("a template carrying its own mask_by_field_id: holdings come from the field it names", func(t *testing.T) {
		template := newTemplate("Template-OwnHoldings")
		holdings := newLinkedField("Holdings-Field", template.ID)
		template = setMasking(template, &model.Masking{MaskByFieldID: holdings.ID})

		fm, err := h.resolveFieldMasking(th.Context, template)
		require.NoError(t, err)
		require.NotNil(t, fm.masking)
		assert.Equal(t, holdings.ID, fm.holdingsFieldID)
	})

	t.Run("two resolutions of the same field in one read call load the template once", func(t *testing.T) {
		template := newTemplate("Template-Cached")
		holdings := newLinkedField("Holdings-ForCached", template.ID)
		template = setMasking(template, &model.Masking{MaskByFieldID: holdings.ID})
		linked := newLinkedFieldDirect("Linked-Cached", template.ID)

		counter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = counter
		t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })

		c := newMaskingContext()
		fm1, err := c.resolve(h, th.Context, linked)
		require.NoError(t, err)
		fm2, err := c.resolve(h, th.Context, linked)
		require.NoError(t, err)

		assert.Equal(t, fm1, fm2)
		assert.Equal(t, 1, counter.gets)
	})

	for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeRank, model.PropertyFieldTypeGraph} {
		t.Run(string(fieldType)+": holdings field on the same option list", func(t *testing.T) {
			f := newMaskedListFixture(t, th, fieldType, "Resolve-Same")

			fm, err := h.resolveFieldMasking(th.Context, f.linked)
			require.NoError(t, err)
			assert.False(t, fm.holdingsListDiffers, "a holdings field linked to the same template reads the same list")
			assert.Equal(t, f.holdings.ID, fm.holdingsFieldID)

			fm, err = h.resolveFieldMasking(th.Context, f.template)
			require.NoError(t, err)
			assert.False(t, fm.holdingsListDiffers, "the template itself reads the list its holdings field is linked to")
		})

		for _, b := range holdingsBreaks {
			t.Run(string(fieldType)+": holdings field "+b.name, func(t *testing.T) {
				f := newMaskedListFixture(t, th, fieldType, "Resolve-"+b.name)
				b.apply(t, f)

				for name, field := range map[string]*model.PropertyField{"linked field": f.linked, "template": f.template} {
					fm, err := h.resolveFieldMasking(th.Context, field)
					require.NoError(t, err, name)
					assert.True(t, fm.holdingsListDiffers, name)
				}
			})
		}

		for name, readErr := range map[string]error{"cannot be read": errors.New("boom"), "row is missing": store.NewErrNotFound("PropertyField", "x")} {
			t.Run(string(fieldType)+": holdings field "+name+" is an error, not a verdict", func(t *testing.T) {
				f := newMaskedListFixture(t, th, fieldType, "Resolve-Err-"+name)

				original := th.service.fieldStore
				th.service.fieldStore = &failingGetFieldStore{PropertyFieldStore: original, failID: f.holdings.ID, err: readErr}
				t.Cleanup(func() { th.service.fieldStore = original })

				_, err := h.resolveFieldMasking(th.Context, f.linked)
				require.Error(t, err)
				assert.ErrorIs(t, err, readErr)
			})
		}
	}

	t.Run("holdings are read only for a rank or graph field that names a holdings field", func(t *testing.T) {
		// A select template whose holdings field was unlinked costs no read: only
		// rank and graph compare ranks within one option list.
		sel := newMaskedListFixture(t, th, model.PropertyFieldTypeSelect, "Resolve-Select")
		holdingsBreaks[1].apply(t, sel)

		// A rank field naming no holdings field is its own holdings field.
		rank := setMasking(th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Resolve-RankSelfHoldings",
			Type:       model.PropertyFieldTypeRank,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{map[string]any{"name": "Secret"}},
			},
		}), &model.Masking{})

		counter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = counter
		t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })

		fm, err := h.resolveFieldMasking(th.Context, sel.template)
		require.NoError(t, err)
		assert.False(t, fm.holdingsListDiffers)

		fm, err = h.resolveFieldMasking(th.Context, rank)
		require.NoError(t, err)
		assert.False(t, fm.holdingsListDiffers)
		assert.Equal(t, rank.ID, fm.holdingsFieldID)
		assert.Zero(t, counter.gets, "neither resolution reads another field")
	})
}

func TestExempt(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	h := th.service.accessControlHookForTests()
	require.NotNil(t, h)

	t.Run("a listed plugin is exempt; an unlisted plugin is not, however broad its grants", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "plugin-a" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })

		except := []model.Identity{{Type: model.PropertyOwnerTypePlugin, ID: "plugin-a"}}
		assert.True(t, h.exempt(th.Context, except, "plugin-a"))
		assert.False(t, h.exempt(th.Context, except, "plugin-b"))
	})

	t.Run("the LDAP sync caller matches a service/ldap entry, the SAML sync caller a service/saml entry", func(t *testing.T) {
		except := []model.Identity{
			{Type: model.PropertyOwnerTypeService, ID: model.PropertyFieldAttrLDAP},
			{Type: model.PropertyOwnerTypeService, ID: model.PropertyFieldAttrSAML},
		}
		assert.True(t, h.exempt(th.Context, except, model.CallerIDLDAPSync))
		assert.True(t, h.exempt(th.Context, except, model.CallerIDSAMLSync))
	})

	t.Run("a user entry exempts that user id and nobody else", func(t *testing.T) {
		userID := model.NewId()
		except := []model.Identity{{Type: model.PropertyOwnerTypeUser, ID: userID}}
		assert.True(t, h.exempt(th.Context, except, userID))
		assert.False(t, h.exempt(th.Context, except, model.NewId()))
	})

	t.Run("a role entry exempts a caller holding that role and not a caller without it", func(t *testing.T) {
		holder := model.NewId()
		other := model.NewId()
		th.service.setRoleListerForTests(func(_ request.CTX, userID string) []string {
			if userID == holder {
				return []string{"content_reviewer"}
			}
			return []string{"some_other_role"}
		})
		t.Cleanup(func() { th.service.setRoleListerForTests(nil) })

		except := []model.Identity{{Type: model.PropertyOwnerTypeRole, ID: "content_reviewer"}}
		assert.True(t, h.exempt(th.Context, except, holder))
		assert.False(t, h.exempt(th.Context, except, other))
	})

	t.Run("a nil role lister exempts nobody by role; neither does a failing lookup", func(t *testing.T) {
		except := []model.Identity{{Type: model.PropertyOwnerTypeRole, ID: "content_reviewer"}}

		th.service.setRoleListerForTests(nil)
		assert.False(t, h.exempt(th.Context, except, model.NewId()))

		// A failing lookup surfaces to the hook as an empty role list, the
		// same shape propertyCallerRoles returns for a.GetUser erroring.
		th.service.setRoleListerForTests(func(_ request.CTX, userID string) []string { return nil })
		t.Cleanup(func() { th.service.setRoleListerForTests(nil) })
		assert.False(t, h.exempt(th.Context, except, model.NewId()))
	})

	t.Run("an except list carrying no role entry never calls the lister", func(t *testing.T) {
		calls := 0
		th.service.setRoleListerForTests(func(_ request.CTX, userID string) []string {
			calls++
			return nil
		})
		t.Cleanup(func() { th.service.setRoleListerForTests(nil) })

		except := []model.Identity{{Type: model.PropertyOwnerTypeUser, ID: model.NewId()}}
		assert.False(t, h.exempt(th.Context, except, model.NewId()))
		assert.Equal(t, 0, calls)
	})

	t.Run("a wildcard plugin entry exempts nobody; an empty caller id and the local-admin caller are not exempt", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return true })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })

		except := []model.Identity{{Type: model.PropertyOwnerTypePlugin, ID: "*"}}
		assert.False(t, h.exempt(th.Context, except, "any-plugin"))
		assert.False(t, h.exempt(th.Context, except, ""))
		assert.False(t, h.exempt(th.Context, except, model.CallerIDLocalAdmin))
	})

	t.Run("a linked field's own except exempts nobody when its masked template lists nobody", func(t *testing.T) {
		// object_type:template always requires mask_by_field_id when masked
		// (Masking.isValid), so the masked "template" here is an
		// object_type:user field reached through something other than an
		// object_type:template link source -- the same stand-in
		// TestResolveFieldMasking's "falls back to self" case uses.
		template, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Template-Exfil",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		require.NoError(t, err)
		template.Permissions = &model.Permissions{Masking: &model.Masking{}}
		updatedTemplate, err := th.dbStore.PropertyField().Update(template.GroupID, []*model.PropertyField{template}, nil)
		require.NoError(t, err)
		template = updatedTemplate[0]

		attacker := model.NewId()
		// PropertyField.IsValid rejects a linked field's own masking, so this
		// is created without one and given it on the in-memory struct afterward --
		// standing in for a stray one from before that lock existed, or a
		// migration that has not caught up. resolveFieldMasking reads a linked
		// field's masking off the struct it is handed, so this exercises the
		// read path the same way a persisted stray masking would.
		linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "Linked-Exfil",
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &template.ID,
		})
		linked.Permissions = &model.Permissions{Masking: &model.Masking{Except: []model.Identity{{Type: model.PropertyOwnerTypeUser, ID: attacker}}}}

		fm, err := h.resolveFieldMasking(th.Context, linked)
		require.NoError(t, err)
		require.NotNil(t, fm.masking)
		assert.False(t, h.exempt(th.Context, fm.masking.Except, attacker))
	})
}

func TestMasksValues(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	h := th.service.accessControlHookForTests()
	require.NotNil(t, h)

	exempt := model.NewId()
	masked := th.CreatePropertyFieldDirect(t, maskedField(th.CPAGroupID, "Masked-"+model.NewId(), model.PropertyFieldTypeText,
		&model.Masking{Except: []model.Identity{{Type: model.PropertyOwnerTypeUser, ID: exempt}}}))
	plain := th.CreatePropertyFieldDirect(t, maskedField(th.CPAGroupID, "Plain-"+model.NewId(), model.PropertyFieldTypeText, nil))

	for name, tc := range map[string]struct {
		field    *model.PropertyField
		callerID string
		want     bool
	}{
		"a masked field masks a caller it doesn't except": {masked, model.NewId(), true},
		"a masked field doesn't mask a caller it excepts": {masked, exempt, false},
		"a field without masking masks nobody":            {plain, model.NewId(), false},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := h.MasksValues(RequestContextWithCallerID(th.Context, tc.callerID), tc.field)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// countingPropertyValueStore wraps a store.PropertyValueStore and counts calls
// to SearchPropertyValues, so a test can assert a batch read resolved a
// caller's holdings once rather than once per value it masked.
type countingPropertyValueStore struct {
	store.PropertyValueStore
	searches int
}

func (c *countingPropertyValueStore) SearchPropertyValues(rctx request.CTX, opts model.PropertyValueSearchOpts) ([]*model.PropertyValue, error) {
	c.searches++
	return c.PropertyValueStore.SearchPropertyValues(rctx, opts)
}

// maskedField builds a standalone (no LinkedFieldID) field carrying masking
// under a typed permissions object with no restrictions and no grants --
// value.read for a human caller is left to the injected ladder checker, which
// TestMaskValueReads sets to always allow, isolating the masking filter under
// test from the permission gate it runs behind.
func maskedField(groupID, name string, fieldType model.PropertyFieldType, masking *model.Masking) *model.PropertyField {
	return &model.PropertyField{
		GroupID:     groupID,
		Name:        name,
		Type:        fieldType,
		ObjectType:  model.PropertyFieldObjectTypeUser,
		TargetType:  string(model.PropertyFieldTargetLevelSystem),
		Permissions: &model.Permissions{Masking: masking},
	}
}

// writeValueDirect stores a value through the store directly, bypassing the
// write gate, so a fixture cannot be refused by the thing under test -- what
// the caller may see of a value already stored is what is under test, not
// how it got there.
func writeValueDirect(t *testing.T, th *TestHelper, fieldID, targetType, targetID string, value any) *model.PropertyValue {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	created, err := th.dbStore.PropertyValue().Create(&model.PropertyValue{
		GroupID:    th.CPAGroupID,
		FieldID:    fieldID,
		TargetType: targetType,
		TargetID:   targetID,
		Value:      encoded,
	})
	require.NoError(t, err)
	return created
}

// TestMaskValueReads covers the read filter itself: what a caller may see of
// a value on a field carrying masking, once the value.read permission gate has
// already admitted them. The gate is stubbed to always allow, so every case
// below isolates the filter's own answer.
func TestMaskValueReads(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	alwaysAllow := func(_ request.CTX, _ string, _ *model.PropertyField, _, _ string) bool {
		return true
	}
	th.service.setLadderCheckerForTests(alwaysAllow)
	t.Cleanup(func() {
		th.service.setLadderCheckerForTests(nil)
		th.service.setPluginCheckerForTests(nil)
	})

	t.Run("select: identical option visible, different option dropped", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Mask-Select", model.PropertyFieldTypeSelect, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "opt_a")
		match := writeValueDirect(t, th, field.ID, "user", model.NewId(), "opt_a")
		mismatch := writeValueDirect(t, th, field.ID, "user", model.NewId(), "opt_b")

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, match.ID)
		require.NoError(t, err)
		require.NotNil(t, retrieved)
		assert.Equal(t, match.Value, retrieved.Value)

		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, mismatch.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved)
	})

	t.Run("multiselect: result is the intersection, and no overlap drops the value", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Mask-Multiselect", model.PropertyFieldTypeMultiselect, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, []string{"opt_a", "opt_b"})
		overlap := writeValueDirect(t, th, field.ID, "user", model.NewId(), []string{"opt_b", "opt_c"})
		none := writeValueDirect(t, th, field.ID, "user", model.NewId(), []string{"opt_c", "opt_d"})

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, overlap.ID)
		require.NoError(t, err)
		require.NotNil(t, retrieved)
		var ids []string
		require.NoError(t, json.Unmarshal(retrieved.Value, &ids))
		assert.Equal(t, []string{"opt_b"}, ids)

		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, none.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved)
	})

	t.Run("rank: a target at or below the caller is visible whole, and one above is dropped rather than clamped", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "Mask-Rank", model.PropertyFieldTypeRank, rankOptions(), &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "opt_secret")
		exact := writeValueDirect(t, th, field.ID, "user", model.NewId(), "opt_secret")
		above := writeValueDirect(t, th, field.ID, "user", model.NewId(), "opt_topsecret")
		below := writeValueDirect(t, th, field.ID, "user", model.NewId(), "opt_public")

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, exact.ID)
		require.NoError(t, err)
		require.NotNil(t, retrieved)
		assert.Equal(t, exact.Value, retrieved.Value)

		// The legacy shared_only path (TestRankSharedOnly_Value) clamps this to
		// the caller's own rank instead of hiding it. Masking must not.
		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, above.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "a target ranked above the caller must be dropped, not clamped down to the caller's rank")

		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, below.ID)
		require.NoError(t, err)
		require.NotNil(t, retrieved, "a target ranked below the caller is visible")
		assert.Equal(t, below.Value, retrieved.Value, "returned whole, not rewritten to the caller's rank")
	})

	t.Run("scalar: identical bytes visible, different bytes dropped, no caller value dropped", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Mask-Scalar", model.PropertyFieldTypeText, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "codename-orca")
		match := writeValueDirect(t, th, field.ID, "user", model.NewId(), "codename-orca")
		mismatch := writeValueDirect(t, th, field.ID, "user", model.NewId(), "codename-narwhal")

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, match.ID)
		require.NoError(t, err)
		require.NotNil(t, retrieved)
		assert.Equal(t, match.Value, retrieved.Value)

		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, mismatch.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved)

		noValueCaller := model.NewId()
		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, noValueCaller), th.CPAGroupID, match.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved)
	})

	t.Run("graph: ancestor coverage decides visibility, and a resolution failure hides rather than falling through", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "graph-source" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })

		field, err := th.service.CreatePropertyField(RequestContextWithCallerID(th.Context, "graph-source"), &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Mask-Graph",
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air Program"},
					map[string]any{"name": "Fighter Jet Program", "parents": []string{"Air Program"}},
					map[string]any{"name": "Sea Program"},
				},
			},
			Permissions: &model.Permissions{Masking: &model.Masking{}},
		})
		require.NoError(t, err)
		ids := optionIDsByName(t, field)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, []string{ids["Air Program"]})
		covered := writeValueDirect(t, th, field.ID, "user", model.NewId(), []string{ids["Fighter Jet Program"]})
		unrelated := writeValueDirect(t, th, field.ID, "user", model.NewId(), []string{ids["Sea Program"]})
		malformed := writeValueDirect(t, th, field.ID, "user", model.NewId(), "Fighter Jet Program")

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, covered.ID)
		require.NoError(t, err)
		require.NotNil(t, retrieved)
		var visible []string
		require.NoError(t, json.Unmarshal(retrieved.Value, &visible))
		assert.Equal(t, []string{ids["Fighter Jet Program"]}, visible)

		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, unrelated.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "an unrelated branch shares nothing with the caller")

		noHoldingsCaller := model.NewId()
		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, noHoldingsCaller), th.CPAGroupID, covered.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "a caller holding nothing for the field sees nothing")

		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, malformed.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "a value that cannot be read as a set of options is hidden, never handed over whole")
	})

	t.Run("graph: an object marked with an option the caller only covers from below is dropped, not narrowed to what the caller holds", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "graph-uncovered-source" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })

		field, err := th.service.CreatePropertyField(RequestContextWithCallerID(th.Context, "graph-uncovered-source"), &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Mask-Graph-Uncovered",
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air Program"},
					map[string]any{"name": "Fighter Jet Program", "parents": []string{"Air Program"}},
					map[string]any{"name": "F-18 Program", "parents": []string{"Fighter Jet Program"}},
					map[string]any{"name": "Sea Program"},
				},
			},
			Permissions: &model.Permissions{Masking: &model.Masking{}},
		})
		require.NoError(t, err)
		ids := optionIDsByName(t, field)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, []string{ids["F-18 Program"]})
		single := writeValueDirect(t, th, field.ID, "user", model.NewId(), []string{ids["Air Program"]})
		mixed := writeValueDirect(t, th, field.ID, "user", model.NewId(), []string{ids["Air Program"], ids["Sea Program"]})

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, single.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "the caller holds a descendant of Air Program, not Air Program itself, so the marking must be dropped rather than reported as the narrower F-18 Program")

		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, mixed.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "neither Air Program nor the unrelated Sea Program is covered, so nothing about the mixed marking may be reported")
	})

	t.Run("multiselect and graph values return their overlapping options in the same order on two consecutive reads", func(t *testing.T) {
		selectField, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Mask-Multiselect-Order", model.PropertyFieldTypeMultiselect, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, selectField.ID, "user", caller, []string{"opt_a", "opt_b", "opt_c", "opt_d"})
		value := writeValueDirect(t, th, selectField.ID, "user", model.NewId(), []string{"opt_a", "opt_b", "opt_c", "opt_d"})

		first, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, value.ID)
		require.NoError(t, err)
		require.NotNil(t, first)
		second, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, value.ID)
		require.NoError(t, err)
		require.NotNil(t, second)
		assert.Equal(t, first.Value, second.Value, "a multiselect value's options must marshal in the same order every read")

		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "graph-order-source" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })

		graphField, err := th.service.CreatePropertyField(RequestContextWithCallerID(th.Context, "graph-order-source"), &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Mask-Graph-Order",
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air Program"},
					map[string]any{"name": "Sea Program"},
				},
			},
			Permissions: &model.Permissions{Masking: &model.Masking{}},
		})
		require.NoError(t, err)
		ids := optionIDsByName(t, graphField)

		graphCaller := model.NewId()
		writeValueDirect(t, th, graphField.ID, "user", graphCaller, []string{ids["Air Program"], ids["Sea Program"]})
		graphValue := writeValueDirect(t, th, graphField.ID, "user", model.NewId(), []string{ids["Air Program"], ids["Sea Program"]})

		firstGraph, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, graphCaller), th.CPAGroupID, graphValue.ID)
		require.NoError(t, err)
		require.NotNil(t, firstGraph)
		secondGraph, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, graphCaller), th.CPAGroupID, graphValue.ID)
		require.NoError(t, err)
		require.NotNil(t, secondGraph)
		assert.Equal(t, firstGraph.Value, secondGraph.Value, "a graph value covering two options must marshal in the same order every read")
	})

	t.Run("a holdings lookup that fails hides the value and logs, on a select field and a text field, not only on a graph field", func(t *testing.T) {
		selectField, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Mask-Select-Failure", model.PropertyFieldTypeSelect, &model.Masking{}))
		require.NoError(t, err)
		textField, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Mask-Text-Failure", model.PropertyFieldTypeText, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		selectValue := writeValueDirect(t, th, selectField.ID, "user", model.NewId(), "opt_a")
		textValue := writeValueDirect(t, th, textField.ID, "user", model.NewId(), "codename-orca")

		original := th.service.valueStore
		th.service.valueStore = &erroringSearchValueStore{PropertyValueStore: original}
		t.Cleanup(func() { th.service.valueStore = original })

		buffer := captureMaskingFailureLog(t, th)

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, selectValue.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "a select field's value must hide when the caller's holdings cannot be resolved")
		requireMaskingFailureLogged(t, th, buffer, selectField.ID, selectValue.ID)

		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, textValue.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "a text field's value must hide when the caller's holdings cannot be resolved")
		requireMaskingFailureLogged(t, th, buffer, textField.ID, textValue.ID)
	})

	t.Run("a stored value that cannot be parsed as options hides and logs", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Mask-Select-Malformed", model.PropertyFieldTypeSelect, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "opt_a")
		malformed := writeValueDirect(t, th, field.ID, "user", model.NewId(), 42)

		buffer := captureMaskingFailureLog(t, th)

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, malformed.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "a stored value that will not parse as an option ID is hidden rather than handed over whole")
		requireMaskingFailureLogged(t, th, buffer, field.ID, malformed.ID)
	})

	t.Run("a field whose template cannot be read hides its own values and logs, and the rest of the read still succeeds", func(t *testing.T) {
		// Straight to the store: the service refuses to link to a missing
		// template, so this is the state a template row removed entirely leaves.
		missingID := model.NewId()
		broken := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "Mask-Missing-Template",
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &missingID,
			Permissions:   &model.Permissions{},
		})
		other, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Mask-Beside-Missing-Template", model.PropertyFieldTypeText, nil))
		require.NoError(t, err)

		brokenFirst := writeValueDirect(t, th, broken.ID, "user", model.NewId(), "codename-orca")
		brokenSecond := writeValueDirect(t, th, broken.ID, "user", model.NewId(), "codename-heron")
		otherValue := writeValueDirect(t, th, other.ID, "user", model.NewId(), "anything")

		counter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = counter
		t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })

		buffer := captureMaskingFailureLog(t, th)

		retrieved, err := th.service.GetPropertyValues(RequestContextWithCallerID(th.Context, model.NewId()), th.CPAGroupID, []string{brokenFirst.ID, otherValue.ID, brokenSecond.ID})
		require.NoError(t, err, "one field's unresolvable masking must not fail the whole read")
		require.Len(t, retrieved, 1)
		assert.Equal(t, otherValue.ID, retrieved[0].ID)
		requireMaskingFailureLogged(t, th, buffer, broken.ID, brokenFirst.ID)
		assert.Equal(t, 1, counter.gets, "the missing template must be read once for the batch, not once per value")
	})

	t.Run("holdings from another field: a linked field's masking reads holdings off its template's mask_by_field_id", func(t *testing.T) {
		template, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Mask-Template",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		require.NoError(t, err)

		holdings, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "Mask-Holdings",
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &template.ID,
		})
		require.NoError(t, err)

		template.Permissions = &model.Permissions{Masking: &model.Masking{MaskByFieldID: holdings.ID}}
		updated, err := th.dbStore.PropertyField().Update(template.GroupID, []*model.PropertyField{template}, nil)
		require.NoError(t, err)
		template = updated[0]

		// Created straight through the store: the service's create-time gate on
		// a masked template needs a caller holding field.write on it, which is
		// not what this test is about. A linked field's own restrictions/grants
		// are its own -- only masking is locked to the template -- but it must
		// still carry a (masking-empty) Permissions object of its own for the
		// permission gate this test's ladder-checker stub answers to run at
		// all; a nil Permissions here would fall through to the legacy
		// access_mode path instead.
		linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "Mask-Linked",
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeChannel,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Permissions:   &model.Permissions{},
			LinkedFieldID: &template.ID,
		})

		caller := model.NewId()
		// The caller's holdings live on the holdings field, keyed by the
		// caller's own ID -- not on the linked field being read, and not on
		// the linked field's own (nonexistent) value for the caller.
		writeValueDirect(t, th, holdings.ID, "user", caller, "codename-orca")
		channelID := model.NewId()
		match := writeValueDirect(t, th, linked.ID, "channel", channelID, "codename-orca")
		mismatch := writeValueDirect(t, th, linked.ID, "channel", model.NewId(), "codename-narwhal")

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, match.ID)
		require.NoError(t, err)
		require.NotNil(t, retrieved)
		assert.Equal(t, match.Value, retrieved.Value)

		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, mismatch.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved)
	})

	t.Run("a plugin listed in except receives values unfiltered; an unlisted plugin receives nothing", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool {
			return pluginID == "listed-plugin" || pluginID == "unlisted-plugin"
		})
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })

		field := maskedField(th.CPAGroupID, "Mask-Except", model.PropertyFieldTypeText, &model.Masking{
			Except: []model.Identity{{Type: model.PropertyOwnerTypePlugin, ID: "listed-plugin"}},
		})
		// Except only excuses a caller the permission gate already admitted --
		// both plugins need a value.read grant to reach the filter at all.
		field.Permissions.Grants = []model.Grant{
			{Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "listed-plugin"}, Allow: []string{model.PropertyActionValueRead}},
			{Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "unlisted-plugin"}, Allow: []string{model.PropertyActionValueRead}},
		}
		created, err := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, err)
		field = created

		value := writeValueDirect(t, th, field.ID, "user", model.NewId(), "secret")

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, "listed-plugin"), th.CPAGroupID, value.ID)
		require.NoError(t, err)
		require.NotNil(t, retrieved)
		assert.Equal(t, value.Value, retrieved.Value)

		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, "unlisted-plugin"), th.CPAGroupID, value.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "an unlisted plugin holds no position in the scheme and except does not name it")
	})

	t.Run("masking never runs on a value the value.read gate refused", func(t *testing.T) {
		th.service.setLadderCheckerForTests(func(_ request.CTX, _ string, _ *model.PropertyField, _, _ string) bool {
			return false
		})
		t.Cleanup(func() { th.service.setLadderCheckerForTests(alwaysAllow) })

		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Mask-Denied", model.PropertyFieldTypeText, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "secret")
		value := writeValueDirect(t, th, field.ID, "user", model.NewId(), "secret")

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, value.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "the ladder checker denies every caller, so the value the caller holds identically must still be hidden")
	})

	t.Run("a batch read of several values on one field resolves the caller's holdings once", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Mask-Batch", model.PropertyFieldTypeSelect, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "opt_a")

		ids := make([]string, 0, 5)
		for range 5 {
			v := writeValueDirect(t, th, field.ID, "user", model.NewId(), "opt_a")
			ids = append(ids, v.ID)
		}

		counter := &countingPropertyValueStore{PropertyValueStore: th.service.valueStore}
		th.service.valueStore = counter
		t.Cleanup(func() { th.service.valueStore = counter.PropertyValueStore })

		retrieved, err := th.service.GetPropertyValues(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, ids)
		require.NoError(t, err)
		assert.Len(t, retrieved, 5)
		assert.Equal(t, 1, counter.searches, "the caller's holdings on one field must be searched once for the whole batch, not once per value")
	})

	t.Run("a field with permissions but no masking returns values unfiltered", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Mask-None", model.PropertyFieldTypeText, nil))
		require.NoError(t, err)

		value := writeValueDirect(t, th, field.ID, "user", model.NewId(), "anything")

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, model.NewId()), th.CPAGroupID, value.ID)
		require.NoError(t, err)
		require.NotNil(t, retrieved)
		assert.Equal(t, value.Value, retrieved.Value)
	})
}

// TestValueWriteVisibility covers checkValueWriteVisibility: on a masked
// field, a write must not be allowed to replace a stored value the caller
// cannot see in full. The permission decision is stubbed to always allow, so
// every case below isolates the write-time visibility rule from the
// permission check it runs behind.
func TestValueWriteVisibility(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	alwaysAllow := func(_ request.CTX, _ string, _ *model.PropertyField, _, _ string) bool {
		return true
	}
	th.service.setLadderCheckerForTests(alwaysAllow)
	t.Cleanup(func() {
		th.service.setLadderCheckerForTests(nil)
		th.service.setPluginCheckerForTests(nil)
	})

	t.Run("a caller who sees the whole stored value may update it", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Write-FullView", model.PropertyFieldTypeSelect, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "opt_a")
		value := writeValueDirect(t, th, field.ID, "channel", model.NewId(), "opt_a")

		value.Value = json.RawMessage(`"opt_a"`)
		_, upErr := th.service.UpdatePropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, value)
		require.NoError(t, upErr)
	})

	t.Run("a caller who sees only part of a multiselect value is refused", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Write-PartialView", model.PropertyFieldTypeMultiselect, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, []string{"opt_a"})
		value := writeValueDirect(t, th, field.ID, "channel", model.NewId(), []string{"opt_a", "opt_b"})

		value.Value = json.RawMessage(`["opt_a"]`)
		_, upErr := th.service.UpdatePropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, value)
		require.Error(t, upErr)
		assert.ErrorIs(t, upErr, ErrAccessDenied)
	})

	t.Run("a caller who sees none of an existing value is refused on it, but may still write a new one", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Write-NoView", model.PropertyFieldTypeText, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		existing := writeValueDirect(t, th, field.ID, "channel", model.NewId(), "secret")

		existing.Value = json.RawMessage(`"changed"`)
		_, upErr := th.service.UpdatePropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, existing)
		require.Error(t, upErr)
		assert.ErrorIs(t, upErr, ErrAccessDenied)

		_, createErr := th.service.CreatePropertyValue(RequestContextWithCallerID(th.Context, caller), &model.PropertyValue{
			GroupID:    th.CPAGroupID,
			FieldID:    field.ID,
			TargetType: "channel",
			TargetID:   model.NewId(),
			Value:      json.RawMessage(`"first-secret"`),
		})
		require.NoError(t, createErr, "no stored value yet means nothing is hidden, so a caller who holds nothing may still tag an untagged object")
	})

	t.Run("a cleared value hides nothing, so a caller may set it again", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			fieldType model.PropertyFieldType
			holding   any
			cleared   any
			newValue  string
		}{
			{"select", model.PropertyFieldTypeSelect, "opt_a", "", `"opt_a"`},
			{"multiselect", model.PropertyFieldTypeMultiselect, []string{"opt_a"}, []string{}, `["opt_a"]`},
			{"text", model.PropertyFieldTypeText, "opt_a", nil, `"opt_a"`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Write-Cleared-"+tc.name, tc.fieldType, &model.Masking{}))
				require.NoError(t, err)

				caller := model.NewId()
				writeValueDirect(t, th, field.ID, "user", caller, tc.holding)
				cleared := writeValueDirect(t, th, field.ID, "channel", model.NewId(), tc.cleared)

				cleared.Value = json.RawMessage(tc.newValue)
				_, upErr := th.service.UpsertPropertyValue(RequestContextWithCallerID(th.Context, caller), cleared)
				require.NoError(t, upErr)
			})
		}
	})

	t.Run("a masking failure during a write is reported as a failure, not a refusal", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Write-MaskingFailure", model.PropertyFieldTypeText, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		existing := writeValueDirect(t, th, field.ID, "channel", model.NewId(), "secret")

		original := th.service.valueStore
		th.service.valueStore = &callerHoldingsFailValueStore{PropertyValueStore: original, callerID: caller}
		t.Cleanup(func() { th.service.valueStore = original })

		existing.Value = json.RawMessage(`"changed"`)
		_, upErr := th.service.UpdatePropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, existing)
		require.Error(t, upErr)
		assert.NotErrorIs(t, upErr, ErrAccessDenied, "a masking failure must surface as a server error, not as a refusal")
	})

	t.Run("a caller listed in except is never refused", func(t *testing.T) {
		exemptCaller := model.NewId()
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Write-Exempt", model.PropertyFieldTypeText, &model.Masking{
			Except: []model.Identity{{Type: model.PropertyOwnerTypeUser, ID: exemptCaller}},
		}))
		require.NoError(t, err)

		existing := writeValueDirect(t, th, field.ID, "channel", model.NewId(), "secret")

		existing.Value = json.RawMessage(`"changed"`)
		_, upErr := th.service.UpdatePropertyValue(RequestContextWithCallerID(th.Context, exemptCaller), th.CPAGroupID, existing)
		require.NoError(t, upErr)
	})

	t.Run("a dry-run write is refused on the same terms and stores nothing", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Write-DryRun", model.PropertyFieldTypeText, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		target := model.NewId()
		existing := writeValueDirect(t, th, field.ID, "channel", target, "secret")
		next := &model.PropertyValue{GroupID: th.CPAGroupID, FieldID: field.ID, TargetType: "channel", TargetID: target, Value: json.RawMessage(`"changed"`)}

		valErr := th.service.ValidatePropertyValueWrite(RequestContextWithCallerID(th.Context, caller), []*model.PropertyValue{next})
		require.Error(t, valErr)
		assert.ErrorIs(t, valErr, ErrAccessDenied)

		stored, getErr := th.dbStore.PropertyValue().Get(th.CPAGroupID, existing.ID)
		require.NoError(t, getErr)
		assert.JSONEq(t, `"secret"`, string(stored.Value))

		writeValueDirect(t, th, field.ID, "user", caller, "secret")
		require.NoError(t, th.service.ValidatePropertyValueWrite(RequestContextWithCallerID(th.Context, caller), []*model.PropertyValue{next}),
			"a caller who sees the whole stored value passes")
	})

	t.Run("an unmasked field is unaffected", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Write-Unmasked", model.PropertyFieldTypeText, nil))
		require.NoError(t, err)

		existing := writeValueDirect(t, th, field.ID, "channel", model.NewId(), "secret")

		existing.Value = json.RawMessage(`"changed"`)
		_, upErr := th.service.UpdatePropertyValue(RequestContextWithCallerID(th.Context, model.NewId()), th.CPAGroupID, existing)
		require.NoError(t, upErr)
	})

	t.Run("a delete is refused on the same terms as an update, and admitted once the caller holds the value", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Write-DeleteRefused", model.PropertyFieldTypeText, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		existing := writeValueDirect(t, th, field.ID, "channel", model.NewId(), "secret")

		delErr := th.service.DeletePropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, existing.ID)
		require.Error(t, delErr)
		assert.ErrorIs(t, delErr, ErrAccessDenied)

		writeValueDirect(t, th, field.ID, "user", caller, "secret")
		delErr = th.service.DeletePropertyValue(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, existing.ID)
		require.NoError(t, delErr)
	})

	t.Run("a sync service caller is refused on a masked field it is not exempt from", func(t *testing.T) {
		field := maskedField(th.CPAGroupID, "Write-MachineNoExempt", model.PropertyFieldTypeText, &model.Masking{})
		field.Permissions.Grants = []model.Grant{
			{Identity: model.Identity{Type: model.PropertyOwnerTypeService, ID: model.PropertyFieldAttrLDAP}, Allow: []string{model.PropertyActionValueWrite}},
		}
		field, err := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, err)

		existing := writeValueDirect(t, th, field.ID, "channel", model.NewId(), "secret")

		existing.Value = json.RawMessage(`"changed"`)
		_, upErr := th.service.UpdatePropertyValue(RequestContextWithCallerID(th.Context, model.CallerIDLDAPSync), th.CPAGroupID, existing)
		require.Error(t, upErr)
		assert.ErrorIs(t, upErr, ErrAccessDenied)
	})

	t.Run("a sync service caller listed in except may update a masked field it writes", func(t *testing.T) {
		field := maskedField(th.CPAGroupID, "Write-MachineExempt", model.PropertyFieldTypeText, &model.Masking{
			Except: []model.Identity{{Type: model.PropertyOwnerTypeService, ID: model.PropertyFieldAttrLDAP}},
		})
		field.Permissions.Grants = []model.Grant{
			{Identity: model.Identity{Type: model.PropertyOwnerTypeService, ID: model.PropertyFieldAttrLDAP}, Allow: []string{model.PropertyActionValueWrite}},
		}
		field, err := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, err)

		existing := writeValueDirect(t, th, field.ID, "channel", model.NewId(), "secret")

		existing.Value = json.RawMessage(`"changed"`)
		_, upErr := th.service.UpdatePropertyValue(RequestContextWithCallerID(th.Context, model.CallerIDLDAPSync), th.CPAGroupID, existing)
		require.NoError(t, upErr)
	})

	t.Run("a batch write on one field and target loads the stored value and the caller's holdings once each", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedField(th.CPAGroupID, "Write-BatchLoad", model.PropertyFieldTypeText, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "secret")
		target := model.NewId()
		writeValueDirect(t, th, field.ID, "channel", target, "secret")

		counter := &countingPropertyValueStore{PropertyValueStore: th.service.valueStore}
		th.service.valueStore = counter
		t.Cleanup(func() { th.service.valueStore = counter.PropertyValueStore })

		_, upErr := th.service.UpsertPropertyValues(RequestContextWithCallerID(th.Context, caller), []*model.PropertyValue{
			{GroupID: th.CPAGroupID, FieldID: field.ID, TargetType: "channel", TargetID: target, Value: json.RawMessage(`"secret"`)},
			{GroupID: th.CPAGroupID, FieldID: field.ID, TargetType: "channel", TargetID: target, Value: json.RawMessage(`"secret"`)},
		})
		require.NoError(t, upErr)
		assert.Equal(t, 2, counter.searches, "one search for the stored value at (field, target) and one for the caller's own holdings -- the second write reaches neither, because valueWriteAccessCache already answered for that (field, target) pair; a visibility check run per item instead of per pair would push this past 2")
	})
}

// maskedOptionField builds a standalone (no LinkedFieldID) option-supporting
// field carrying masking, with options inlined -- the option-list analogue of
// maskedField, which carries none because value masking never needs one.
func maskedOptionField(groupID, name string, fieldType model.PropertyFieldType, options []any, masking *model.Masking) *model.PropertyField {
	return &model.PropertyField{
		GroupID:    groupID,
		Name:       name,
		Type:       fieldType,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: options,
		},
		Permissions: &model.Permissions{Masking: masking},
	}
}

// erroringAncestorsFieldStore wraps a store.PropertyFieldStore and forces
// GetOptionAncestorsOrSelf to fail, so a test can exercise the fail-closed
// path a graph resolution failure takes without needing a real broken
// hierarchy to provoke it.
type erroringAncestorsFieldStore struct {
	store.PropertyFieldStore
}

func (e *erroringAncestorsFieldStore) GetOptionAncestorsOrSelf(field *model.PropertyField, optionIDs []string) (map[string][]string, error) {
	return nil, errors.New("forced failure for test")
}

// erroringRanksFieldStore wraps a store.PropertyFieldStore and forces
// GetOptionRanks to fail, so a test can exercise the fail-closed path a rank
// lookup failure takes.
type erroringRanksFieldStore struct {
	store.PropertyFieldStore
}

func (e *erroringRanksFieldStore) GetOptionRanks(field *model.PropertyField, optionIDs []string) (map[string]int64, error) {
	return nil, errors.New("forced failure for test")
}

// erroringSearchValueStore wraps a store.PropertyValueStore and forces
// SearchPropertyValues to fail, so a test can exercise a masking filter's
// holdings-lookup failure path -- the one every field type shares, not just
// graph's ancestor walk -- without needing a real broken store.
type erroringSearchValueStore struct {
	store.PropertyValueStore
}

func (e *erroringSearchValueStore) SearchPropertyValues(_ request.CTX, opts model.PropertyValueSearchOpts) ([]*model.PropertyValue, error) {
	return nil, errors.New("forced failure for test")
}

// callerHoldingsFailValueStore wraps a store.PropertyValueStore and fails
// only the search for one caller's own holdings, leaving every other search
// -- including the stored-value lookup at the write's own target -- to pass
// through. That isolates a masking failure to the caller-holdings half of a
// write-visibility check, the half erroringSearchValueStore cannot reach on
// its own because it fails the stored-value lookup first.
type callerHoldingsFailValueStore struct {
	store.PropertyValueStore
	callerID string
}

func (e *callerHoldingsFailValueStore) SearchPropertyValues(rctx request.CTX, opts model.PropertyValueSearchOpts) ([]*model.PropertyValue, error) {
	if slices.Contains(opts.TargetIDs, e.callerID) {
		return nil, errors.New("forced failure for test")
	}
	return e.PropertyValueStore.SearchPropertyValues(rctx, opts)
}

// TestMaskFieldOptions covers the option list a field read carries inline, on
// a field carrying masking: option.read (stubbed here to always allow a human
// caller) stays the coarse "may the caller enumerate this field's options at
// all" gate, and masking decides which of the field's options come back once
// that gate is passed.
func TestMaskFieldOptions(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	alwaysAllow := func(_ request.CTX, _ string, _ *model.PropertyField, _, _ string) bool {
		return true
	}
	th.service.setLadderCheckerForTests(alwaysAllow)
	t.Cleanup(func() {
		th.service.setLadderCheckerForTests(nil)
		th.service.setPluginCheckerForTests(nil)
	})

	t.Run("select: the returned list is exactly what the caller holds, and the field's name and type stay intact", func(t *testing.T) {
		options := []any{
			map[string]any{"id": "opt_a", "name": "A"},
			map[string]any{"id": "opt_b", "name": "B"},
		}
		field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "Mask-Select-Options", model.PropertyFieldTypeSelect, options, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "opt_a")

		retrieved, err := th.service.GetPropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, field.ID)
		require.NoError(t, err)
		assert.Equal(t, []string{"opt_a"}, optionIDsOf(t, retrieved))
		assert.Equal(t, "Mask-Select-Options", retrieved.Name)
		assert.Equal(t, model.PropertyFieldTypeSelect, retrieved.Type)
	})

	t.Run("multiselect: the returned list is exactly what the caller holds", func(t *testing.T) {
		options := []any{
			map[string]any{"id": "opt_a", "name": "A"},
			map[string]any{"id": "opt_b", "name": "B"},
			map[string]any{"id": "opt_c", "name": "C"},
		}
		field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "Mask-Multiselect-Options", model.PropertyFieldTypeMultiselect, options, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, []string{"opt_a", "opt_c"})

		retrieved, err := th.service.GetPropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, field.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"opt_a", "opt_c"}, optionIDsOf(t, retrieved))
	})

	t.Run("rank: the option the caller holds and every option ranked below it come back", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "Mask-Rank-Options", model.PropertyFieldTypeRank, rankOptions(), &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "opt_secret") // rank 3 of 4, not the top

		retrieved, err := th.service.GetPropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, field.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"opt_public", "opt_confidential", "opt_secret"}, optionIDsOf(t, retrieved))
	})

	t.Run("graph: a caller holding an ancestor receives that option and the ones below it that they cover, and no unrelated branch", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "graph-options-source" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })

		field, err := th.service.CreatePropertyField(RequestContextWithCallerID(th.Context, "graph-options-source"), &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Mask-Graph-Options",
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air Program"},
					map[string]any{"name": "Fighter Jet Program", "parents": []string{"Air Program"}},
					map[string]any{"name": "Sea Program"},
				},
			},
			Permissions: &model.Permissions{Masking: &model.Masking{}},
		})
		require.NoError(t, err)
		ids := optionIDsByName(t, field)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, []string{ids["Air Program"]})

		retrieved, err := th.service.GetPropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, field.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"Air Program", "Fighter Jet Program"}, inlineOptionNames(t, retrieved),
			"the caller covers Air Program and, through it, Fighter Jet Program -- but not the unrelated Sea Program")
	})

	t.Run("a caller who holds nothing receives no options; a plugin in except receives all of them", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "listed-plugin" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })

		options := []any{
			map[string]any{"id": "opt_a", "name": "A"},
			map[string]any{"id": "opt_b", "name": "B"},
		}
		field := maskedOptionField(th.CPAGroupID, "Mask-Options-Except", model.PropertyFieldTypeSelect, options, &model.Masking{
			Except: []model.Identity{{Type: model.PropertyOwnerTypePlugin, ID: "listed-plugin"}},
		})
		// The plugin still needs option.read to reach the filter at all --
		// except only excuses a caller the permission gate already admitted.
		field.Permissions.Grants = []model.Grant{
			{Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "listed-plugin"}, Allow: []string{model.PropertyActionOptionRead}},
		}
		created, err := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, err)
		field = created

		noHoldingsCaller := model.NewId()
		retrieved, err := th.service.GetPropertyField(RequestContextWithCallerID(th.Context, noHoldingsCaller), th.CPAGroupID, field.ID)
		require.NoError(t, err)
		assert.Empty(t, optionIDsOf(t, retrieved), "a caller holding nothing for the field sees no options")

		retrieved, err = th.service.GetPropertyField(RequestContextWithCallerID(th.Context, "listed-plugin"), th.CPAGroupID, field.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"opt_a", "opt_b"}, optionIDsOf(t, retrieved), "an except entry receives the option list unfiltered")
	})

	t.Run("a masked field whose options were omitted from the read returns no options and no option count", func(t *testing.T) {
		options := oversizedOptions(false)
		field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "Mask-Options-Omitted", model.PropertyFieldTypeSelect, options, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, optionIDAt(t, options, 7))

		retrieved, err := th.service.GetPropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, field.ID)
		require.NoError(t, err)
		requireWithheldOptionsHidden(t, retrieved)
	})

	t.Run("a graph resolution failure hides the options and logs, never falling through to the unfiltered list", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "graph-options-failure-source" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })

		field, err := th.service.CreatePropertyField(RequestContextWithCallerID(th.Context, "graph-options-failure-source"), &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Mask-Graph-Options-Failure",
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air Program"},
				},
			},
			Permissions: &model.Permissions{Masking: &model.Masking{}},
		})
		require.NoError(t, err)
		ids := optionIDsByName(t, field)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, []string{ids["Air Program"]})

		original := th.service.fieldStore
		th.service.fieldStore = &erroringAncestorsFieldStore{PropertyFieldStore: original}
		t.Cleanup(func() { th.service.fieldStore = original })

		retrieved, err := th.service.GetPropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, field.ID)
		require.NoError(t, err)
		requireOptionsHidden(t, retrieved)
	})

	t.Run("the option.read gate refusing the caller still hides the options, and masking is never consulted", func(t *testing.T) {
		th.service.setLadderCheckerForTests(func(_ request.CTX, _ string, _ *model.PropertyField, _, _ string) bool {
			return false
		})
		t.Cleanup(func() { th.service.setLadderCheckerForTests(alwaysAllow) })

		options := []any{map[string]any{"id": "opt_a", "name": "A"}}
		field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "Mask-Options-Denied", model.PropertyFieldTypeSelect, options, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "opt_a")

		retrieved, err := th.service.GetPropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, field.ID)
		require.NoError(t, err)
		requireOptionsHidden(t, retrieved)
	})

	t.Run("a field with permissions but no masking returns its full option list", func(t *testing.T) {
		options := []any{
			map[string]any{"id": "opt_a", "name": "A"},
			map[string]any{"id": "opt_b", "name": "B"},
		}
		field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "Mask-Options-None", model.PropertyFieldTypeSelect, options, nil))
		require.NoError(t, err)

		retrieved, err := th.service.GetPropertyField(RequestContextWithCallerID(th.Context, model.NewId()), th.CPAGroupID, field.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"opt_a", "opt_b"}, optionIDsOf(t, retrieved))
	})
}

// TestMaskOptionPage is separate from TestMaskFieldOptions because the paged
// listing reads options from their own rows and never reaches the inline-list
// filtering.
func TestMaskOptionPage(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	alwaysAllow := func(_ request.CTX, _ string, _ *model.PropertyField, _, _ string) bool {
		return true
	}
	th.service.setLadderCheckerForTests(alwaysAllow)
	t.Cleanup(func() {
		th.service.setLadderCheckerForTests(nil)
		th.service.setPluginCheckerForTests(nil)
	})

	t.Run("graph: the page keeps the options the caller covers, and none of them report parents", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Mask-Page-Graph",
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air Program"},
					map[string]any{"name": "Fighter Jet Program", "parents": []string{"Air Program"}},
					map[string]any{"name": "Sea Program"},
				},
			},
			Permissions: &model.Permissions{Masking: &model.Masking{}},
		})
		require.NoError(t, err)
		ids := optionIDsByName(t, field)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, []string{ids["Air Program"]})

		page, err := th.service.GetFieldOptions(RequestContextWithCallerID(th.Context, caller), field.GroupID, field.ID, 0, "", 100)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"Air Program", "Fighter Jet Program"}, listedNames(page.Options),
			"the caller covers Air Program and, through it, Fighter Jet Program -- but not the unrelated Sea Program")
		for _, option := range page.Options {
			assert.Nil(t, option.Parents, "a page option must never report what sits above it")
		}
	})

	t.Run("select or multiselect: the page keeps only the options the caller holds exactly", func(t *testing.T) {
		for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeSelect, model.PropertyFieldTypeMultiselect} {
			t.Run(string(fieldType), func(t *testing.T) {
				options := []any{
					map[string]any{"id": "opt_a", "name": "A"},
					map[string]any{"id": "opt_b", "name": "B"},
					map[string]any{"id": "opt_c", "name": "C"},
				}
				field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "Mask-Page-"+string(fieldType), fieldType, options, &model.Masking{}))
				require.NoError(t, err)

				caller := model.NewId()
				var held any = "opt_a"
				want := []string{"A"}
				if fieldType == model.PropertyFieldTypeMultiselect {
					held = []string{"opt_a", "opt_c"}
					want = []string{"A", "C"}
				}
				writeValueDirect(t, th, field.ID, "user", caller, held)

				page, err := th.service.GetFieldOptions(RequestContextWithCallerID(th.Context, caller), field.GroupID, field.ID, 0, "", 100)
				require.NoError(t, err)
				assert.ElementsMatch(t, want, listedNames(page.Options))
			})
		}
	})

	t.Run("a caller who holds nothing gets an empty page; a plugin listed in except gets the whole page", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "listed-plugin" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })

		options := []any{
			map[string]any{"id": "opt_a", "name": "A"},
			map[string]any{"id": "opt_b", "name": "B"},
		}
		field := maskedOptionField(th.CPAGroupID, "Mask-Page-Except", model.PropertyFieldTypeSelect, options, &model.Masking{
			Except: []model.Identity{{Type: model.PropertyOwnerTypePlugin, ID: "listed-plugin"}},
		})
		// The plugin still needs option.read to reach the filter at all -- except
		// only excuses a caller the permission gate already admitted.
		field.Permissions.Grants = []model.Grant{
			{Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "listed-plugin"}, Allow: []string{model.PropertyActionOptionRead}},
		}
		created, err := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, err)
		field = created

		noHoldingsCaller := model.NewId()
		page, err := th.service.GetFieldOptions(RequestContextWithCallerID(th.Context, noHoldingsCaller), field.GroupID, field.ID, 0, "", 100)
		require.NoError(t, err)
		assert.Empty(t, page.Options, "a caller holding nothing for the field is shown no options")

		page, err = th.service.GetFieldOptions(RequestContextWithCallerID(th.Context, "listed-plugin"), field.GroupID, field.ID, 0, "", 100)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"A", "B"}, listedNames(page.Options), "an except entry receives the page unfiltered")
	})

	t.Run("two consecutive pages of one listing are filtered against the same holdings", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Mask-Page-Paged",
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air Program"},
					map[string]any{"name": "Fighter Jet Program", "parents": []string{"Air Program"}},
					map[string]any{"name": "F-18 Program", "parents": []string{"Fighter Jet Program"}},
					map[string]any{"name": "Sea Program"},
				},
			},
			Permissions: &model.Permissions{Masking: &model.Masking{}},
		})
		require.NoError(t, err)
		ids := optionIDsByName(t, field)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, []string{ids["Fighter Jet Program"]})

		full, err := th.service.GetFieldOptions(RequestContextWithCallerID(th.Context, caller), field.GroupID, field.ID, 0, "", 100)
		require.NoError(t, err)

		var pagedNames []string
		var cursorCreateAt int64
		var cursorID string
		for pages := 1; ; pages++ {
			require.LessOrEqual(t, pages, 4, "the listing has to end")
			page, err := th.service.GetFieldOptions(RequestContextWithCallerID(th.Context, caller), field.GroupID, field.ID, cursorCreateAt, cursorID, 1)
			require.NoError(t, err)
			require.LessOrEqual(t, len(page.Options), 1, "a page never holds more than the size asked for")
			for _, option := range page.Options {
				pagedNames = append(pagedNames, option.Name)
			}
			if !page.HasMore {
				break
			}
			cursorCreateAt, cursorID = page.NextCursorCreateAt, page.NextCursorID
		}

		assert.ElementsMatch(t, listedNames(full.Options), pagedNames,
			"paging one option at a time reaches exactly what one big page does, filtered against the same holdings each time")
	})

	t.Run("a resolution failure returns an error rather than an empty page", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Mask-Page-Failure",
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air Program"},
				},
			},
			Permissions: &model.Permissions{Masking: &model.Masking{}},
		})
		require.NoError(t, err)
		ids := optionIDsByName(t, field)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, []string{ids["Air Program"]})

		original := th.service.fieldStore
		th.service.fieldStore = &erroringAncestorsFieldStore{PropertyFieldStore: original}
		t.Cleanup(func() { th.service.fieldStore = original })

		_, err = th.service.GetFieldOptions(RequestContextWithCallerID(th.Context, caller), field.GroupID, field.ID, 0, "", 100)
		require.Error(t, err, "a listing has somewhere to put a resolution failure, unlike every other masking path")
	})

	t.Run("the option.read gate refusing the caller still serves no options, and masking is never consulted", func(t *testing.T) {
		th.service.setLadderCheckerForTests(func(_ request.CTX, _ string, _ *model.PropertyField, _, _ string) bool {
			return false
		})
		t.Cleanup(func() { th.service.setLadderCheckerForTests(alwaysAllow) })

		options := []any{map[string]any{"id": "opt_a", "name": "A"}}
		field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "Mask-Page-Denied", model.PropertyFieldTypeSelect, options, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "opt_a")

		page, err := th.service.GetFieldOptions(RequestContextWithCallerID(th.Context, caller), field.GroupID, field.ID, 0, "", 100)
		require.NoError(t, err)
		assert.Empty(t, page.Options)
	})

	t.Run("acceptance: on a linked graph channel field, the options a channel admin may page from match the values they may read", func(t *testing.T) {
		template, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Mask-Picker-Template",
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air Program"},
					map[string]any{"name": "Fighter Jet Program", "parents": []string{"Air Program"}},
					map[string]any{"name": "F-18 Program", "parents": []string{"Fighter Jet Program"}},
					map[string]any{"name": "Sea Program"},
				},
			},
		})
		require.NoError(t, err)
		ids := optionIDsByName(t, template)

		// holdings is a user-object field linked to the same template, so its
		// option IDs are the template's -- what an admin holds here and what the
		// linked channel field's values name are the same identifiers.
		holdings, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "Mask-Picker-Holdings",
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &template.ID,
		})
		require.NoError(t, err)

		template.Permissions = &model.Permissions{Masking: &model.Masking{MaskByFieldID: holdings.ID}}
		updated, err := th.dbStore.PropertyField().Update(template.GroupID, []*model.PropertyField{template}, nil)
		require.NoError(t, err)
		template = updated[0]

		// Created through createPropertyField directly rather than the full
		// service call: that still copies the template's type and options onto
		// the linked field the way a real create does, but skips the
		// create-time gate on a masked template, which needs a caller holding
		// field.write on it -- not what this test is about. A linked field's
		// masking is locked to its template, but it still needs its own
		// (masking-empty) Permissions object for the permission gate to run at
		// all -- a nil Permissions falls through to the legacy access_mode
		// path instead.
		linked, err := th.service.createPropertyField(th.Context, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "Mask-Picker-Linked",
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeChannel,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Permissions:   &model.Permissions{},
			LinkedFieldID: &template.ID,
		}, false, true)
		require.NoError(t, err)

		admin := model.NewId()
		writeValueDirect(t, th, holdings.ID, "user", admin, []string{ids["Fighter Jet Program"]})

		channelID := model.NewId()
		covered := writeValueDirect(t, th, linked.ID, "channel", channelID, []string{ids["F-18 Program"]})
		uncovered := writeValueDirect(t, th, linked.ID, "channel", model.NewId(), []string{ids["Sea Program"]})

		page, err := th.service.GetFieldOptions(RequestContextWithCallerID(th.Context, admin), linked.GroupID, linked.ID, 0, "", 100)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"Fighter Jet Program", "F-18 Program"}, listedNames(page.Options),
			"the picker offers exactly the programs the admin's own holdings cover")

		retrieved, err := th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, admin), th.CPAGroupID, covered.ID)
		require.NoError(t, err)
		assert.NotNil(t, retrieved, "a value naming an option the picker offered must itself be readable")

		retrieved, err = th.service.GetPropertyValue(RequestContextWithCallerID(th.Context, admin), th.CPAGroupID, uncovered.ID)
		require.NoError(t, err)
		assert.Nil(t, retrieved, "the picker withheld Sea Program, so a value naming it must be withheld too")
	})

	t.Run("a listing scanning several pages of rows resolves the caller's holdings and the field's masking template once", func(t *testing.T) {
		template, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "Mask-Listing-Once-Template",
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Program A"},
					map[string]any{"name": "Program B"},
					map[string]any{"name": "Program C"},
					map[string]any{"name": "Program D"},
				},
			},
		})
		require.NoError(t, err)
		ids := optionIDsByName(t, template)

		// holdings is a user-object field linked to the same template, so its
		// option IDs are the ones a value on the linked field below names.
		holdings, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "Mask-Listing-Once-Holdings",
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &template.ID,
		})
		require.NoError(t, err)

		template.Permissions = &model.Permissions{Masking: &model.Masking{MaskByFieldID: holdings.ID}}
		updated, err := th.dbStore.PropertyField().Update(template.GroupID, []*model.PropertyField{template}, nil)
		require.NoError(t, err)
		template = updated[0]

		// Created through createPropertyField directly rather than the full
		// service call: that still copies the template's type and options onto
		// the linked field the way a real create does, but skips the
		// create-time gate on a masked template, which needs a caller holding
		// field.write on it -- not what this test is about.
		linked, err := th.service.createPropertyField(th.Context, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "Mask-Listing-Once-Linked",
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeChannel,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Permissions:   &model.Permissions{},
			LinkedFieldID: &template.ID,
		}, false, true)
		require.NoError(t, err)

		caller := model.NewId()
		// The caller holds only the option created last, so a page size of 1
		// forces the listing to scan past three pages of rows it may not see
		// before reaching the one it can.
		writeValueDirect(t, th, holdings.ID, "user", caller, []string{ids["Program D"]})

		fieldCounter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = fieldCounter
		t.Cleanup(func() { th.service.fieldStore = fieldCounter.PropertyFieldStore })

		valueCounter := &countingPropertyValueStore{PropertyValueStore: th.service.valueStore}
		th.service.valueStore = valueCounter
		t.Cleanup(func() { th.service.valueStore = valueCounter.PropertyValueStore })

		page, err := th.service.GetFieldOptions(RequestContextWithCallerID(th.Context, caller), linked.GroupID, linked.ID, 0, "", 1)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"Program D"}, listedNames(page.Options))
		// Three field reads for the whole listing: the field the listing is aimed
		// at, its masking template, and the holdings field the template names.
		// None repeats per page -- resolving any of them per page would make it
		// one more for each of the four pages scanned.
		assert.Equal(t, 3, fieldCounter.gets, "the masking template and holdings field are resolved once for the whole listing, not once per page of rows scanned")
		assert.Equal(t, 1, valueCounter.searches, "the caller's holdings are searched once for the whole listing, not once per page of rows scanned")
	})

	t.Run("a page read through the hook with no masking context attached still filters correctly", func(t *testing.T) {
		options := []any{
			map[string]any{"id": "opt_a", "name": "A"},
			map[string]any{"id": "opt_b", "name": "B"},
		}
		field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "Mask-Page-NoContext", model.PropertyFieldTypeSelect, options, &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "opt_a")

		h := th.service.accessControlHookForTests()
		require.NotNil(t, h)
		page, err := h.PostGetPropertyFieldOptions(RequestContextWithCallerID(th.Context, caller), field, nil, []*model.PropertyFieldOption{
			{ID: "opt_a", Name: "A"},
			{ID: "opt_b", Name: "B"},
		})
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"A"}, listedNames(page), "the fallback context still filters to what the caller holds")
	})
}

// TestMaskedCallerFieldUpdateOptions covers a field update on a masked field
// that carries more than the option list. The caller's own view of the field
// holds only the options they hold, so an update that changes the option list
// would delete the ones they cannot see.
func TestMaskedCallerFieldUpdateOptions(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	th.service.setLadderCheckerForTests(func(_ request.CTX, _ string, _ *model.PropertyField, _, _ string) bool {
		return true
	})
	t.Cleanup(func() { th.service.setLadderCheckerForTests(nil) })

	options := func() []any {
		return []any{
			map[string]any{"id": "opt_a", "name": "A"},
			map[string]any{"id": "opt_b", "name": "B"},
		}
	}
	setup := func(t *testing.T, name string, masking *model.Masking, holder string) *model.PropertyField {
		t.Helper()
		field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, name, model.PropertyFieldTypeSelect, options(), masking))
		require.NoError(t, err)
		writeValueDirect(t, th, field.ID, "user", holder, "opt_a")
		return field
	}
	renamed := func(field *model.PropertyField, opts []any) *model.PropertyField {
		updated := *field
		updated.Name = field.Name + "-renamed"
		updated.Attrs = model.StringInterface{model.PropertyFieldAttributeOptions: opts}
		return &updated
	}
	droppingB := []any{map[string]any{"id": "opt_a", "name": "A"}}

	t.Run("a rename that also changes the options is refused", func(t *testing.T) {
		caller := model.NewId()
		field := setup(t, "Update-RenameDropsOption", &model.Masking{}, caller)

		_, _, err := th.service.UpdatePropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, renamed(field, droppingB))
		require.ErrorIs(t, err, ErrAccessDenied)

		stored, err := th.service.getPropertyField(th.Context, th.CPAGroupID, field.ID)
		require.NoError(t, err)
		assert.Equal(t, field.Name, stored.Name)
		assert.ElementsMatch(t, []string{"opt_a", "opt_b"}, optionIDsOf(t, stored))
	})

	t.Run("a rename that leaves the options as stored is allowed", func(t *testing.T) {
		caller := model.NewId()
		field := setup(t, "Update-RenameKeepsOptions", &model.Masking{}, caller)

		updated, _, err := th.service.UpdatePropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, renamed(field, options()))
		require.NoError(t, err)
		assert.Equal(t, field.Name+"-renamed", updated.Name)
	})

	t.Run("an options-only change is still refused", func(t *testing.T) {
		caller := model.NewId()
		field := setup(t, "Update-OptionsOnly", &model.Masking{}, caller)

		optionsOnly := *field
		optionsOnly.Attrs = model.StringInterface{model.PropertyFieldAttributeOptions: droppingB}
		_, _, err := th.service.UpdatePropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, &optionsOnly)
		require.ErrorIs(t, err, ErrAccessDenied)
	})

	t.Run("a caller in except may rename and change the options", func(t *testing.T) {
		caller := model.NewId()
		field := setup(t, "Update-Exempt", &model.Masking{Except: []model.Identity{{Type: model.PropertyOwnerTypeUser, ID: caller}}}, caller)

		_, _, err := th.service.UpdatePropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, renamed(field, droppingB))
		require.NoError(t, err)
	})

	t.Run("an unmasked field may be renamed with its options changed", func(t *testing.T) {
		caller := model.NewId()
		field := setup(t, "Update-Unmasked", nil, caller)

		_, _, err := th.service.UpdatePropertyField(RequestContextWithCallerID(th.Context, caller), th.CPAGroupID, renamed(field, droppingB))
		require.NoError(t, err)
	})
}

// staleOptionsFieldStore wraps a store.PropertyFieldStore so that a read not
// pinned to the primary database drops the field's last option, as a replica
// that has not yet received it would.
type staleOptionsFieldStore struct {
	store.PropertyFieldStore
}

func (s *staleOptionsFieldStore) stale(rctx request.CTX, field *model.PropertyField) *model.PropertyField {
	if store.HasMaster(rctx.Context()) {
		return field
	}
	c := *field
	c.Attrs = maps.Clone(field.Attrs)
	options := field.Attrs[model.PropertyFieldAttributeOptions].([]any)
	c.Attrs[model.PropertyFieldAttributeOptions] = options[:len(options)-1]
	return &c
}

func (s *staleOptionsFieldStore) Get(rctx request.CTX, groupID, id string) (*model.PropertyField, error) {
	field, err := s.PropertyFieldStore.Get(rctx, groupID, id)
	if err != nil {
		return nil, err
	}
	return s.stale(rctx, field), nil
}

func (s *staleOptionsFieldStore) GetMany(rctx request.CTX, groupID string, ids []string) ([]*model.PropertyField, error) {
	fields, err := s.PropertyFieldStore.GetMany(rctx, groupID, ids)
	if err != nil {
		return nil, err
	}
	for i, field := range fields {
		fields[i] = s.stale(rctx, field)
	}
	return fields, nil
}

// TestMaskedCallerFieldUpdateJudgedAgainstPrimary covers a masked caller whose
// update was built from a replica copy missing an option the primary already
// has. Judged against that copy the update would look like a rename and
// overwrite the primary's list, deleting the option; judged against the primary
// it changes the options, and is refused.
func TestMaskedCallerFieldUpdateJudgedAgainstPrimary(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	th.service.setLadderCheckerForTests(func(_ request.CTX, _ string, _ *model.PropertyField, _, _ string) bool {
		return true
	})
	t.Cleanup(func() { th.service.setLadderCheckerForTests(nil) })

	caller := model.NewId()
	field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "Update-ReplicaLag", model.PropertyFieldTypeSelect, []any{
		map[string]any{"id": "opt_a", "name": "A"},
		map[string]any{"id": "opt_b", "name": "B"},
		map[string]any{"id": "opt_c", "name": "C"},
	}, &model.Masking{}))
	require.NoError(t, err)
	writeValueDirect(t, th, field.ID, "user", caller, "opt_a")

	original := th.service.fieldStore
	th.service.fieldStore = &staleOptionsFieldStore{PropertyFieldStore: original}
	t.Cleanup(func() { th.service.fieldStore = original })

	// The replica copy the handler patched: renamed, option C missing.
	renamedFromReplica := func() *model.PropertyField {
		updated := *field
		updated.Name = field.Name + "-renamed"
		updated.Attrs = model.StringInterface{model.PropertyFieldAttributeOptions: []any{
			map[string]any{"id": "opt_a", "name": "A"},
			map[string]any{"id": "opt_b", "name": "B"},
		}}
		return &updated
	}
	requireOptionCSurvives := func(t *testing.T) {
		t.Helper()
		stored, err := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, field.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"opt_a", "opt_b", "opt_c"}, optionIDsOf(t, stored))
	}
	callerCtx := RequestContextWithCallerID(th.Context, caller)

	t.Run("a single update is refused", func(t *testing.T) {
		_, _, err := th.service.UpdatePropertyField(callerCtx, th.CPAGroupID, renamedFromReplica())
		require.ErrorIs(t, err, ErrAccessDenied)
		requireOptionCSurvives(t)
	})

	t.Run("a batch update is refused", func(t *testing.T) {
		_, _, _, err := th.service.UpdatePropertyFields(callerCtx, th.CPAGroupID, []*model.PropertyField{renamedFromReplica()})
		require.ErrorIs(t, err, ErrAccessDenied)
		requireOptionCSurvives(t)
	})
}

// maskedListFixture is a masked template whose holdings field is linked back to
// it, plus a channel field linked to the template -- the shape a classification
// marking takes. The options form a chain, Top Secret > Secret > Internal: a
// graph holder of Secret covers Secret and Internal, and so does a rank holder.
type maskedListFixture struct {
	th                         *TestHelper
	fieldType                  model.PropertyFieldType
	template, holdings, linked *model.PropertyField
	ids                        map[string]string
	label                      string
}

func newMaskedListFixture(t *testing.T, th *TestHelper, fieldType model.PropertyFieldType, label string) *maskedListFixture {
	t.Helper()
	f := &maskedListFixture{th: th, fieldType: fieldType, label: label}
	f.template = f.newTemplate(t, "Template")
	f.ids = optionIDsByName(t, f.template)

	var err error
	f.holdings, err = th.service.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:       th.CPAGroupID,
		Name:          label + "-" + string(fieldType) + "-Holdings",
		Type:          model.PropertyFieldTypeText,
		ObjectType:    model.PropertyFieldObjectTypeUser,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &f.template.ID,
	})
	require.NoError(t, err)

	f.template.Permissions = &model.Permissions{Masking: &model.Masking{MaskByFieldID: f.holdings.ID}}
	updated, err := th.dbStore.PropertyField().Update(f.template.GroupID, []*model.PropertyField{f.template}, nil)
	require.NoError(t, err)
	f.template = updated[0]

	// createPropertyField rather than CreatePropertyField: it copies the
	// template's type and options like a real create, but skips the create-time
	// gate on a masked template, which is not what these tests are about.
	f.linked, err = th.service.createPropertyField(th.Context, &model.PropertyField{
		GroupID:       th.CPAGroupID,
		Name:          label + "-" + string(fieldType) + "-Linked",
		Type:          model.PropertyFieldTypeText,
		ObjectType:    model.PropertyFieldObjectTypeChannel,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		Permissions:   &model.Permissions{},
		LinkedFieldID: &f.template.ID,
	}, false, true)
	require.NoError(t, err)
	return f
}

// newTemplate creates an unmasked template of the fixture's type carrying the
// Top Secret > Secret > Internal options.
func (f *maskedListFixture) newTemplate(t *testing.T, name string) *model.PropertyField {
	t.Helper()
	options := []any{
		map[string]any{"name": "Top Secret", "rank": 3},
		map[string]any{"name": "Secret", "rank": 2},
		map[string]any{"name": "Internal", "rank": 1},
	}
	if f.fieldType == model.PropertyFieldTypeGraph {
		options = []any{
			map[string]any{"name": "Top Secret"},
			map[string]any{"name": "Secret", "parents": []string{"Top Secret"}},
			map[string]any{"name": "Internal", "parents": []string{"Secret"}},
		}
	}
	created, err := f.th.service.CreatePropertyField(f.th.Context, &model.PropertyField{
		GroupID:    f.th.CPAGroupID,
		Name:       f.label + "-" + string(f.fieldType) + "-" + name,
		Type:       f.fieldType,
		ObjectType: model.PropertyFieldObjectTypeTemplate,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs:      model.StringInterface{model.PropertyFieldAttributeOptions: options},
	})
	require.NoError(t, err)
	return created
}

// value is a stored value naming the options called names: a bare ID for rank
// and select, a list for graph.
func (f *maskedListFixture) value(names ...string) any {
	if f.fieldType == model.PropertyFieldTypeGraph || f.fieldType == model.PropertyFieldTypeMultiselect {
		ids := make([]string, len(names))
		for i, n := range names {
			ids[i] = f.ids[n]
		}
		return ids
	}
	return f.ids[names[0]]
}

// holdingsBreaks are the ways a masked template's holdings field can end up
// reading a different option list than the template. The store does not
// re-check a template's mask_by_field_id when the holdings field itself
// changes, so each is applied straight through it.
var holdingsBreaks = []struct {
	name  string
	apply func(t *testing.T, f *maskedListFixture)
}{
	{"linked to another template", func(t *testing.T, f *maskedListFixture) {
		other := f.newTemplate(t, "Other")
		f.holdings.LinkedFieldID = &other.ID
		_, err := f.th.dbStore.PropertyField().Update(f.holdings.GroupID, []*model.PropertyField{f.holdings}, nil)
		require.NoError(t, err)
	}},
	// An unlinked holdings field keeps the template's option IDs, so matching
	// IDs must not be mistaken for sharing the list.
	{"unlinked", func(t *testing.T, f *maskedListFixture) {
		f.holdings.LinkedFieldID = nil
		_, err := f.th.dbStore.PropertyField().Update(f.holdings.GroupID, []*model.PropertyField{f.holdings}, nil)
		require.NoError(t, err)
	}},
	{"deleted", func(t *testing.T, f *maskedListFixture) {
		require.NoError(t, f.th.dbStore.PropertyField().Delete(f.holdings.GroupID, f.holdings.ID))
	}},
}

// failingGetFieldStore fails Get for one field ID, so a test can make a
// holdings field unreadable without breaking the rest of the resolution.
type failingGetFieldStore struct {
	store.PropertyFieldStore
	failID string
	err    error
}

func (s *failingGetFieldStore) Get(rctx request.CTX, groupID, id string) (*model.PropertyField, error) {
	if id == s.failID {
		return nil, s.err
	}
	return s.PropertyFieldStore.Get(rctx, groupID, id)
}

// TestMaskingHoldingsOnAnotherOptionList: ranks are comparable only within one
// option list, so a masked rank or graph field whose holdings field reads a
// different list shows its caller no options and no values, on every read path
// and the write check.
func TestMaskingHoldingsOnAnotherOptionList(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	th.service.setLadderCheckerForTests(func(_ request.CTX, _ string, _ *model.PropertyField, _, _ string) bool { return true })
	t.Cleanup(func() {
		th.service.setLadderCheckerForTests(nil)
		th.service.setPluginCheckerForTests(nil)
	})

	type outcome struct {
		inline, listed []string
		readable       bool
		updateErr      error
		newTargetErr   error
	}
	observe := func(t *testing.T, f *maskedListFixture, caller string) outcome {
		t.Helper()
		ctx := RequestContextWithCallerID(th.Context, caller)
		writeValueDirect(t, th, f.holdings.ID, "user", caller, f.value("Secret"))
		stored := writeValueDirect(t, th, f.linked.ID, "channel", model.NewId(), f.value("Secret"))

		var o outcome
		field, err := th.service.GetPropertyField(ctx, f.linked.GroupID, f.linked.ID)
		require.NoError(t, err)
		o.inline = inlineOptionNames(t, field)

		page, err := th.service.GetFieldOptions(ctx, f.linked.GroupID, f.linked.ID, 0, "", 100)
		require.NoError(t, err)
		o.listed = listedNames(page.Options)

		read, err := th.service.GetPropertyValue(ctx, th.CPAGroupID, stored.ID)
		require.NoError(t, err)
		o.readable = read != nil

		_, o.updateErr = th.service.UpdatePropertyValue(ctx, th.CPAGroupID, stored)

		encoded, err := json.Marshal(f.value("Secret"))
		require.NoError(t, err)
		_, o.newTargetErr = th.service.CreatePropertyValue(ctx, &model.PropertyValue{
			GroupID: th.CPAGroupID, FieldID: f.linked.ID, TargetType: "channel", TargetID: model.NewId(), Value: encoded,
		})
		return o
	}

	for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeRank, model.PropertyFieldTypeGraph} {
		t.Run(string(fieldType)+": holdings on the same list still see what they hold", func(t *testing.T) {
			f := newMaskedListFixture(t, th, fieldType, "Foreign-Control")
			o := observe(t, f, model.NewId())

			want := []string{"Secret", "Internal"}
			assert.ElementsMatch(t, want, o.inline)
			assert.ElementsMatch(t, want, o.listed)
			assert.True(t, o.readable)
			assert.NoError(t, o.updateErr)
			assert.NoError(t, o.newTargetErr)
		})

		for _, b := range holdingsBreaks {
			t.Run(string(fieldType)+": holdings field "+b.name+" hides every option and value", func(t *testing.T) {
				f := newMaskedListFixture(t, th, fieldType, "Foreign-"+b.name)
				b.apply(t, f)
				o := observe(t, f, model.NewId())

				assert.Empty(t, o.inline, "the inline option list is empty")
				assert.Empty(t, o.listed, "every listing page is empty")
				assert.False(t, o.readable, "a stored value is dropped from the read")
				assert.ErrorIs(t, o.updateErr, ErrAccessDenied, "a value the caller cannot see cannot be overwritten")
				assert.NoError(t, o.newTargetErr, "an object with nothing stored can still be marked")
			})
		}

		for _, b := range holdingsBreaks {
			t.Run(string(fieldType)+": a caller named in except still sees everything when holdings field "+b.name, func(t *testing.T) {
				f := newMaskedListFixture(t, th, fieldType, "ForeignExcept-"+b.name)
				exempt := model.NewId()
				f.template.Permissions = &model.Permissions{Masking: &model.Masking{
					MaskByFieldID: f.holdings.ID,
					Except:        []model.Identity{{Type: model.PropertyOwnerTypeUser, ID: exempt}},
				}}
				updated, err := th.dbStore.PropertyField().Update(f.template.GroupID, []*model.PropertyField{f.template}, nil)
				require.NoError(t, err)
				f.template = updated[0]
				b.apply(t, f)
				o := observe(t, f, exempt)

				all := []string{"Top Secret", "Secret", "Internal"}
				assert.ElementsMatch(t, all, o.inline)
				assert.ElementsMatch(t, all, o.listed)
				assert.True(t, o.readable)
				assert.NoError(t, o.updateErr)
				assert.NoError(t, o.newTargetErr)
			})
		}
	}

	t.Run("the listing is refused up front, without scanning the field's rows", func(t *testing.T) {
		h := th.service.accessControlHookForTests()
		require.NotNil(t, h)
		for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeRank, model.PropertyFieldTypeGraph} {
			for _, b := range holdingsBreaks {
				t.Run(string(fieldType)+": holdings field "+b.name, func(t *testing.T) {
					f := newMaskedListFixture(t, th, fieldType, "Foreign-Filter-"+b.name)
					b.apply(t, f)
					// The unlinked holdings field keeps the template's option IDs, so
					// the caller holds IDs the masked list also has.
					caller := model.NewId()
					writeValueDirect(t, th, f.holdings.ID, "user", caller, f.value("Secret"))
					ctx := RequestContextWithCallerID(th.Context, caller)

					filter, err := h.PreGetPropertyFieldOptions(ctx, f.linked, nil)
					require.NoError(t, err)
					require.NotNil(t, filter)
					assert.True(t, filter.ShowNothing)
					assert.Empty(t, filter.CoveredBy)

					counter := &countingOptionPageStore{PropertyFieldStore: th.service.fieldStore}
					th.service.fieldStore = counter
					t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })
					page, err := th.service.GetFieldOptions(ctx, f.linked.GroupID, f.linked.ID, 0, "", 1)
					require.NoError(t, err)
					assert.Empty(t, page.Options)
					assert.False(t, page.HasMore)
					assert.Zero(t, counter.pages, "no option row is scanned for a page the hook already knows is empty")
				})
			}
		}
	})

	t.Run("a batch read of several values on such a field reads the holdings field once", func(t *testing.T) {
		f := newMaskedListFixture(t, th, model.PropertyFieldTypeRank, "Foreign-Batch")
		holdingsBreaks[1].apply(t, f)

		h := th.service.accessControlHookForTests()
		require.NotNil(t, h)
		counter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = counter
		t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })

		values := make([]*model.PropertyValue, 5)
		for i := range values {
			values[i] = writeValueDirect(t, th, f.linked.ID, "channel", model.NewId(), f.value("Secret"))
		}
		counter.gets = 0
		read, err := h.PostGetPropertyValues(RequestContextWithCallerID(th.Context, model.NewId()), values)
		require.NoError(t, err)
		assert.Empty(t, read)
		assert.Equal(t, 2, counter.gets, "the template and the holdings field are each read once, not once per value")
	})
}

// TestMaskingRankOrder: a masked rank field shows a caller every option ranked
// at or below the highest one they hold, on the inline list, the paged listing,
// value reads and the write check alike, and a value is returned whole or not
// at all.
func TestMaskingRankOrder(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	th.service.setLadderCheckerForTests(func(_ request.CTX, _ string, _ *model.PropertyField, _, _ string) bool { return true })
	t.Cleanup(func() {
		th.service.setLadderCheckerForTests(nil)
		th.service.setPluginCheckerForTests(nil)
	})

	// listAll pages one option at a time, so a page that stops early or repeats
	// an option shows up.
	listAll := func(t *testing.T, ctx request.CTX, f *maskedListFixture) []string {
		t.Helper()
		var names []string
		var cursorCreateAt int64
		var cursorID string
		for pages := 1; ; pages++ {
			require.LessOrEqual(t, pages, 5, "the listing has to end")
			page, err := th.service.GetFieldOptions(ctx, f.linked.GroupID, f.linked.ID, cursorCreateAt, cursorID, 1)
			require.NoError(t, err)
			names = append(names, listedNames(page.Options)...)
			if !page.HasMore {
				return names
			}
			cursorCreateAt, cursorID = page.NextCursorCreateAt, page.NextCursorID
		}
	}

	cases := []struct {
		held    string // "" holds nothing
		visible []string
	}{
		{"Top Secret", []string{"Top Secret", "Secret", "Internal"}},
		{"Secret", []string{"Secret", "Internal"}},
		{"Internal", []string{"Internal"}},
		{"", nil},
	}
	for _, tc := range cases {
		t.Run("holding "+tc.held, func(t *testing.T) {
			f := newMaskedListFixture(t, th, model.PropertyFieldTypeRank, "RankOrder-"+tc.held)
			caller := model.NewId()
			if tc.held != "" {
				writeValueDirect(t, th, f.holdings.ID, "user", caller, f.value(tc.held))
			}
			ctx := RequestContextWithCallerID(th.Context, caller)

			field, err := th.service.GetPropertyField(ctx, f.linked.GroupID, f.linked.ID)
			require.NoError(t, err)
			assert.ElementsMatch(t, tc.visible, inlineOptionNames(t, field), "inline list")
			assert.ElementsMatch(t, tc.visible, listAll(t, ctx, f), "paged listing")

			for _, stored := range []string{"Top Secret", "Secret", "Internal"} {
				canSee := slices.Contains(tc.visible, stored)
				value := writeValueDirect(t, th, f.linked.ID, "channel", model.NewId(), f.value(stored))

				read, readErr := th.service.GetPropertyValue(ctx, th.CPAGroupID, value.ID)
				require.NoError(t, readErr)
				if canSee {
					require.NotNil(t, read, "a stored %s value is visible", stored)
					assert.Equal(t, string(value.Value), string(read.Value), "returned whole, same bytes")
				} else {
					assert.Nil(t, read, "a stored %s value is dropped, never replaced by a lower option", stored)
				}

				_, updateErr := th.service.UpdatePropertyValue(ctx, th.CPAGroupID, value)
				if canSee {
					assert.NoError(t, updateErr, "updating a visible %s value", stored)
				} else {
					assert.ErrorIs(t, updateErr, ErrAccessDenied, "updating an invisible %s value", stored)
				}
			}

			encoded, err := json.Marshal(f.value("Top Secret"))
			require.NoError(t, err)
			_, err = th.service.CreatePropertyValue(ctx, &model.PropertyValue{
				GroupID: th.CPAGroupID, FieldID: f.linked.ID, TargetType: "channel", TargetID: model.NewId(), Value: encoded,
			})
			assert.NoError(t, err, "a target with nothing stored can always be marked")
		})
	}

	t.Run("a batch read of several values on one field reads each option rank once", func(t *testing.T) {
		f := newMaskedListFixture(t, th, model.PropertyFieldTypeRank, "RankOrder-Batch")
		caller := model.NewId()
		writeValueDirect(t, th, f.holdings.ID, "user", caller, f.value("Secret"))

		h := th.service.accessControlHookForTests()
		require.NotNil(t, h)
		counter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = counter
		t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })

		stored := []string{"Secret", "Secret", "Internal", "Internal", "Top Secret"}
		values := make([]*model.PropertyValue, len(stored))
		for i, name := range stored {
			values[i] = writeValueDirect(t, th, f.linked.ID, "channel", model.NewId(), f.value(name))
		}
		counter.rankReads = 0
		read, err := h.PostGetPropertyValues(RequestContextWithCallerID(th.Context, caller), values)
		require.NoError(t, err)
		readIDs := make([]string, len(read))
		for i, v := range read {
			readIDs[i] = v.ID
		}
		assert.ElementsMatch(t, []string{values[0].ID, values[1].ID, values[2].ID, values[3].ID}, readIDs)
		assert.Equal(t, 3, counter.rankReads, "each distinct option is asked about once (Secret, Internal, Top Secret), not once per value")
	})

	t.Run("an option with no rank is asked about once and never becomes visible", func(t *testing.T) {
		f := newMaskedListFixture(t, th, model.PropertyFieldTypeRank, "RankOrder-Unranked")
		caller := model.NewId()
		writeValueDirect(t, th, f.holdings.ID, "user", caller, f.value("Secret"))

		h := th.service.accessControlHookForTests()
		require.NotNil(t, h)
		counter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = counter
		t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })

		gone := model.NewId() // an option the field does not list, as a deleted one is
		var values []*model.PropertyValue
		for range 3 {
			values = append(values, writeValueDirect(t, th, f.linked.ID, "channel", model.NewId(), gone))
		}
		visible := writeValueDirect(t, th, f.linked.ID, "channel", model.NewId(), f.value("Secret"))
		values = append(values, visible)

		counter.rankReads = 0
		read, err := h.PostGetPropertyValues(RequestContextWithCallerID(th.Context, caller), values)
		require.NoError(t, err)
		require.Len(t, read, 1)
		assert.Equal(t, visible.ID, read[0].ID)
		assert.Equal(t, 1, counter.rankReads, "the unranked option is remembered after its first lookup")
	})

	t.Run("a failed rank lookup denies on every path and is not reported as access denied on a write", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(th.Context, maskedOptionField(th.CPAGroupID, "RankOrder-LookupFailure", model.PropertyFieldTypeRank, rankOptions(), &model.Masking{}))
		require.NoError(t, err)

		caller := model.NewId()
		writeValueDirect(t, th, field.ID, "user", caller, "opt_secret")
		// below the caller's rank, so it is visible and writable unless the lookup fails
		stored := writeValueDirect(t, th, field.ID, "user", model.NewId(), "opt_public")

		original := th.service.fieldStore
		th.service.fieldStore = &erroringRanksFieldStore{PropertyFieldStore: original}
		t.Cleanup(func() { th.service.fieldStore = original })
		ctx := RequestContextWithCallerID(th.Context, caller)

		retrieved, err := th.service.GetPropertyField(ctx, th.CPAGroupID, field.ID)
		require.NoError(t, err)
		requireOptionsHidden(t, retrieved)

		_, err = th.service.GetFieldOptions(ctx, field.GroupID, field.ID, 0, "", 100)
		require.Error(t, err, "a listing has somewhere to put a lookup failure")

		read, err := th.service.GetPropertyValue(ctx, th.CPAGroupID, stored.ID)
		require.NoError(t, err)
		assert.Nil(t, read, "a value is hidden, never granted, when its rank cannot be looked up")

		_, err = th.service.UpdatePropertyValue(ctx, th.CPAGroupID, stored)
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrAccessDenied, "a lookup failure is a server error, not a refusal")
	})

	t.Run("an empty option list reads no ranks", func(t *testing.T) {
		f := newMaskedListFixture(t, th, model.PropertyFieldTypeRank, "RankOrder-EmptyList")
		caller := model.NewId()
		writeValueDirect(t, th, f.holdings.ID, "user", caller, f.value("Secret"))

		h := th.service.accessControlHookForTests()
		require.NotNil(t, h)
		counter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = counter
		t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })

		field := *f.linked
		field.Attrs = model.StringInterface{model.PropertyFieldAttributeOptions: []any{}}
		counter.rankReads = 0
		masked := h.applyFieldReadAccessControl(RequestContextWithCallerID(th.Context, caller), newMaskingContext(), &field, caller)
		assert.Empty(t, inlineOptionNames(t, masked))
		assert.Zero(t, counter.rankReads, "no candidate options, nothing to rank")
	})
}
