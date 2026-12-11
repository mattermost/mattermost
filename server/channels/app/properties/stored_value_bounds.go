// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// storedValueExamples caps how many target IDs a refusal names.
const storedValueExamples = 5

// storedValueBreaches is how many stored values a change would put out of bounds, and a few of
// the targets holding them.
type storedValueBreaches struct {
	Count    int64
	Examples []string
}

func (b *storedValueBreaches) add(count int64, examples []string) {
	b.Count += count
	b.Examples = append(b.Examples, examples...)
	if len(b.Examples) > storedValueExamples {
		b.Examples = b.Examples[:storedValueExamples]
	}
}

// breachPage is one page of the stored values a change would put out of bounds, and how many
// there are in all and of each target type.
type breachPage struct {
	Total  int64
	Counts map[string]int64
	Values []*model.PropertyValue
}

// examples names the targets of the page's values, for a refusal's message.
func (p breachPage) examples() string {
	ids := make([]string, len(p.Values))
	for i, v := range p.Values {
		ids[i] = v.TargetID
	}
	return strings.Join(ids, ", ")
}

// firstFieldID is the field of the page's first value, or "" for an empty page.
func (p breachPage) firstFieldID() string {
	if len(p.Values) == 0 {
		return ""
	}
	return p.Values[0].FieldID
}

// listBreaches returns the values queries match, offset and limit picking the page, highest rank
// in ranks first; a non-empty targetType narrows the page, not the counts, to that target type. A
// refusal asks for the first storedValueExamples of them and the breaches list for any page of the
// same, so the two agree.
func (ps *PropertyService) listBreaches(queries []store.OutsideOptionsQuery, ranks map[string]int, targetType string, offset, limit int) (breachPage, error) {
	counts, values, err := ps.valueStore.ListValuesOutsideOptions(queries, ranks, targetType, offset, limit)
	if err != nil {
		return breachPage{}, fmt.Errorf("failed to list the stored values out of bounds: %w", err)
	}
	page := breachPage{Counts: counts, Values: values}
	for _, n := range counts {
		page.Total += n
	}
	return page, nil
}

// heldField is a field whose stored values were counted in a refusal. A template and the fields
// linked to it can share a name, so name carries the object type too.
type heldField struct{ name, id string }

// heldFields are the fields counted in one refusal, so the message can tell the admin which to change.
type heldFields []heldField

func (h *heldFields) add(count int64, f *model.PropertyField) {
	if count > 0 {
		*h = append(*h, heldField{f.Name + " (" + f.ObjectType + ")", f.ID})
	}
}

// join sorts first: GetLinkedFields has no ORDER BY, and the message should not change between runs.
// Names and IDs come out in the same order, so the n-th name is the n-th ID's field.
func (h heldFields) join() (names, ids string) {
	slices.SortFunc(h, func(a, b heldField) int {
		return cmp.Or(strings.Compare(a.name, b.name), strings.Compare(a.id, b.id))
	})
	ns, is := make([]string, len(h)), make([]string, len(h))
	for i, f := range h {
		ns[i], is[i] = f.name, f.id
	}
	return strings.Join(ns, ", "), strings.Join(is, ", ")
}

// allowedByRule returns the option IDs in ranks that pass op against refRank.
func allowedByRule(ranks map[string]int, op model.PropertyBoundsOperator, refRank int) ([]string, error) {
	var keep func(rank int) bool
	switch op {
	case model.PropertyBoundsOperatorAtOrBelow:
		keep = func(rank int) bool { return rank <= refRank }
	case model.PropertyBoundsOperatorAtOrAbove:
		keep = func(rank int) bool { return rank >= refRank }
	default:
		// Save refuses unknown operators, so this is bad data; passing would quietly stop the rule applying.
		return nil, fmt.Errorf("unknown operator %q: %w", op, errBoundsCheckFailed)
	}
	allowed := []string{}
	for id, rank := range ranks {
		if keep(rank) {
			allowed = append(allowed, id)
		}
	}
	return allowed, nil
}

// allowedByEveryRule returns the options that pass every rule of bounds that keep accepts (every
// rule, when keep is nil), as allowedFor reports each, so a value breaking several rules is counted
// once. It returns false when keep accepts none.
func allowedByEveryRule(bounds model.PropertyBounds, keep func(model.PropertyBoundsRule) bool, allowedFor func(model.PropertyBoundsRule) ([]string, error)) ([]string, bool, error) {
	var allowed []string
	limited := false
	for _, rule := range bounds {
		if keep != nil && !keep(rule) {
			continue
		}
		ruleAllowed, err := allowedFor(rule)
		if err != nil {
			return nil, false, err
		}
		if !limited {
			allowed, limited = slices.Clone(ruleAllowed), true
			continue
		}
		allowed = slices.DeleteFunc(allowed, func(id string) bool { return !slices.Contains(ruleAllowed, id) })
	}
	return allowed, limited, nil
}

// allowedBySystemValue returns a function giving the options in ranks that pass a rule against the
// system's value of parent, and false when the system holds no value, which sets no limit. A value
// that can't be ranked wraps errBoundsCheckFailed. Messages name IDs, never a value.
func (ps *PropertyService) allowedBySystemValue(rctx request.CTX, parent *model.PropertyField, ranks map[string]int) (func(model.PropertyBoundsRule) ([]string, error), bool, error) {
	values, err := ps.searchPropertyValues(store.RequestContextWithMaster(rctx), parent.GroupID, model.PropertyValueSearchOpts{
		FieldID:    parent.ID,
		TargetType: model.PropertyValueTargetTypeSystem,
		TargetIDs:  []string{model.PropertyValueSystemTargetID},
		PerPage:    1,
	})
	if err != nil {
		return nil, false, fmt.Errorf("failed to read the parent's value: %w", err)
	}
	// A user's clear leaves a null-valued row behind, so a row isn't proof of a value.
	if len(values) == 0 || model.IsEmptyPropertyValue(values[0].Value) {
		return nil, false, nil
	}

	refRank, ok := singleOptionRank(parent.Type, values[0].Value, ranks)
	if !ok {
		return nil, false, fmt.Errorf("the parent's value can't be ranked: %w", errBoundsCheckFailed)
	}
	return func(rule model.PropertyBoundsRule) ([]string, error) {
		return allowedByRule(ranks, rule.Operator, refRank)
	}, true, nil
}

// onlyParentField returns the one field on child's parent object type that links to child's
// template; any other count wraps errBoundsCheckFailed. enforceParentField has already refused a
// rule whose parent side isn't unique, so this is a guard.
func (ps *PropertyService) onlyParentField(rctx request.CTX, child *model.PropertyField) (*model.PropertyField, error) {
	matches, err := ps.parentMatchingFields(rctx, child)
	if err != nil {
		return nil, fmt.Errorf("field %s: failed to look up the parent's field: %w", child.ID, err)
	}
	if len(matches) != 1 {
		return nil, fmt.Errorf("field %s: needs exactly one parent field, found %d: %w", child.ID, len(matches), errBoundsCheckFailed)
	}
	return matches[0], nil
}

// parentRuleQueries returns the queries for the stored values that break any of the parent rules
// child gains, judged against the parent's value as it is now: child's own, plus, for a channel
// field, the posts whose post field already carries the same rule and that would start falling
// back through it, unless withFallback is false. A value breaking several rules is matched once. A
// rule that can't be evaluated wraps errBoundsCheckFailed; a store error is returned wrapped.
// Messages name IDs, never a value. incoming holds every field of the update call, whose copies
// replace the stored ones.
func (ps *PropertyService) parentRuleQueries(rctx request.CTX, child *model.PropertyField, rules model.PropertyBounds, ranks map[string]int, incoming map[string]*model.PropertyField, withFallback bool) ([]store.OutsideOptionsQuery, error) {
	if len(rules) == 0 {
		return nil, nil
	}
	switch child.ObjectType {
	case model.PropertyFieldObjectTypePost:
		return ps.postRuleQueries(rctx, child, rules, ranks, incoming)
	case model.PropertyFieldObjectTypeChannel, model.PropertyFieldObjectTypeUser:
	default:
		return nil, nil
	}

	parent, err := ps.onlyParentField(rctx, child)
	if err != nil {
		return nil, err
	}
	allowedFor, limited, err := ps.allowedBySystemValue(rctx, parent, ranks)
	if err != nil {
		return nil, fmt.Errorf("field %s: %w", child.ID, err)
	}
	if !limited {
		return nil, nil
	}
	allowed, _, err := allowedByEveryRule(rules, nil, allowedFor)
	if err != nil {
		return nil, fmt.Errorf("field %s: %w", child.ID, err)
	}

	queries := []store.OutsideOptionsQuery{{GroupID: child.GroupID, FieldID: child.ID, OptionIDs: allowed}}
	if child.ObjectType != model.PropertyFieldObjectTypeChannel || !withFallback {
		return queries, nil
	}
	fallback, err := ps.fallbackPostQueries(rctx, child, child.Bounds, rules, allowedFor, incoming)
	if err != nil {
		return nil, err
	}
	return append(queries, fallback...), nil
}

// fallbackPostQueries returns the queries for the stored values of the post fields whose parent is
// channelField that fall outside what allowedFor says a rule permits. Posts in a channel with no
// value of channelField fall back to the system's value, but only when their post field carries the
// same rule as channelBounds, so only those rules apply; only, when non-nil, narrows that to its
// rules. Each post field is matched once over the rules that apply.
// incoming's copies replace the stored post fields, and may be nil.
func (ps *PropertyService) fallbackPostQueries(rctx request.CTX, channelField *model.PropertyField, channelBounds model.PropertyBounds, only model.PropertyBounds, allowedFor func(model.PropertyBoundsRule) ([]string, error), incoming map[string]*model.PropertyField) ([]store.OutsideOptionsQuery, error) {
	postFields, err := ps.childFieldsWithParentRule(rctx, channelField)
	if err != nil {
		return nil, fmt.Errorf("field %s: failed to look up the post fields: %w", channelField.ID, err)
	}
	var queries []store.OutsideOptionsQuery
	for _, postField := range postFields {
		if inc, ok := incoming[postField.ID]; ok {
			postField = inc
		}
		allowed, limited, err := allowedByEveryRule(postField.Bounds, func(rule model.PropertyBoundsRule) bool {
			return rule.Reference == model.PropertyBoundsReferenceParent && slices.Contains(channelBounds, rule) && (only == nil || slices.Contains(only, rule))
		}, allowedFor)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", postField.ID, err)
		}
		if limited {
			queries = append(queries, store.OutsideOptionsQuery{GroupID: postField.GroupID, FieldID: postField.ID, OptionIDs: allowed, Scope: &store.PostValueScope{ChannelFieldID: channelField.ID}})
		}
	}
	return queries, nil
}

// postRuleQueries returns the queries for the stored values of a post field that break any of the
// parent rules it gains, once each. A post's reference is its channel's value of the channel field;
// a channel with no value falls back to the system's, but only under the rules the channel field
// carries too, as it will once this update is stored.
func (ps *PropertyService) postRuleQueries(rctx request.CTX, post *model.PropertyField, rules model.PropertyBounds, ranks map[string]int, incoming map[string]*model.PropertyField) ([]store.OutsideOptionsQuery, error) {
	channelField, err := ps.onlyParentField(rctx, post)
	if err != nil {
		return nil, err
	}

	// One query per distinct channel value, so no walk through posts.
	held, err := ps.valueStore.GetReferencedOptionIDs(post.GroupID, []string{channelField.ID})
	if err != nil {
		return nil, fmt.Errorf("field %s: failed to read the channel field's values: %w", post.ID, err)
	}
	var queries []store.OutsideOptionsQuery
	for _, optionID := range held {
		// An option that isn't in ranks can't be compared, so every value under it counts.
		allowed := []string{}
		if rank, ok := ranks[optionID]; ok {
			if allowed, _, err = allowedByEveryRule(rules, nil, func(rule model.PropertyBoundsRule) ([]string, error) {
				return allowedByRule(ranks, rule.Operator, rank)
			}); err != nil {
				return nil, fmt.Errorf("field %s: %w", post.ID, err)
			}
		}
		queries = append(queries, store.OutsideOptionsQuery{GroupID: post.GroupID, FieldID: post.ID, OptionIDs: allowed, Scope: &store.PostValueScope{ChannelFieldID: channelField.ID, ChannelValue: optionID}})
	}

	bounds := channelField.Bounds
	if inc, ok := incoming[channelField.ID]; ok {
		bounds = inc.Bounds
	}
	carried := func(rule model.PropertyBoundsRule) bool { return slices.Contains(bounds, rule) }
	if !slices.ContainsFunc(rules, carried) {
		return queries, nil
	}
	system, err := ps.onlyParentField(rctx, channelField)
	if err != nil {
		return nil, err
	}
	allowedFor, limited, err := ps.allowedBySystemValue(rctx, system, ranks)
	if err != nil {
		return nil, fmt.Errorf("field %s: %w", post.ID, err)
	}
	if !limited {
		return queries, nil
	}
	allowed, _, err := allowedByEveryRule(rules, carried, allowedFor)
	if err != nil {
		return nil, fmt.Errorf("field %s: %w", post.ID, err)
	}
	return append(queries, store.OutsideOptionsQuery{GroupID: post.GroupID, FieldID: post.ID, OptionIDs: allowed, Scope: &store.PostValueScope{ChannelFieldID: channelField.ID}}), nil
}

// parentRules returns a copy of the rules in bounds that compare with the parent.
func parentRules(bounds model.PropertyBounds) model.PropertyBounds {
	return slices.DeleteFunc(slices.Clone(bounds), func(r model.PropertyBoundsRule) bool {
		return r.Reference != model.PropertyBoundsReferenceParent
	})
}

// locksField reports whether saving next over existing applies a lock: the new mutability is not
// mutable and differs from the stored one.
func locksField(existing, next model.PropertyFieldMutability) bool {
	next = next.OrMutable()
	return next != model.PropertyFieldMutabilityMutable && next != existing.OrMutable()
}

// deletedOptionQueries returns the query for the live values of an option field that name an
// option the field no longer holds, or none when no value does. A store error is returned wrapped.
// Messages name IDs, never an option.
func (ps *PropertyService) deletedOptionQueries(existing *model.PropertyField) ([]store.OutsideOptionsQuery, error) {
	if !existing.Type.SupportsOptions() {
		return nil, nil
	}
	referenced, err := ps.valueStore.GetReferencedOptionIDs(existing.GroupID, []string{existing.ID})
	if err != nil {
		return nil, fmt.Errorf("field %s: failed to read the options its values name: %w", existing.ID, err)
	}
	if len(referenced) == 0 {
		return nil, nil
	}
	// Asked of the option rows, not the hydrated list: a linked field serves its template's options,
	// and a field with very many options is read back without its list.
	live, err := ps.fieldStore.GetExistingOptionIDs(existing, referenced)
	if err != nil {
		return nil, fmt.Errorf("field %s: failed to look up its options: %w", existing.ID, err)
	}
	if !slices.ContainsFunc(referenced, func(id string) bool { return !slices.Contains(live, id) }) {
		return nil, nil
	}
	var scope *store.PostValueScope
	if existing.ObjectType == model.PropertyFieldObjectTypePost {
		// Values on deleted posts are not live, whichever option they name.
		scope = &store.PostValueScope{}
	}
	return []store.OutsideOptionsQuery{{GroupID: existing.GroupID, FieldID: existing.ID, OptionIDs: live, Scope: scope}}, nil
}

// refuseDeletingHeldOptions refuses deleting options of owner while a write-once or set-on-create
// value of owner, or of a live field linked to it, holds one of them: the lock refuses the move to
// another option, so the value would be left naming nothing. Every option in the request is judged
// together, and a field is judged by its own mutability. A linked field in incoming is judged by
// its copy there; owner is passed as it will be stored. Without Enterprise Advanced nothing is
// checked, because mutability isn't enforced then. A value written between this check and the
// delete can still land on the option; there are no locks across objects.
//
// It also refuses while a value of a mutable field with a raise-only or lower-only rule holds one
// of them: that value can no longer be ranked, so every later change to it would be refused.
//
// Last, it refuses while the system's or a channel's value of owner, or of a field linked to it,
// holds an option and a child field's parent rule compares against that value: every capped write
// below it would then be refused as broken data. When several apply, the write-once or
// set-on-create refusal wins, then the raise-only or lower-only one, then this one.
func (ps *PropertyService) refuseDeletingHeldOptions(rctx request.CTX, caller string, owner *model.PropertyField, optionIDs []string, incoming map[string]*model.PropertyField) error {
	if !ps.boundsEnforced() || len(optionIDs) == 0 {
		return nil
	}

	linked, err := ps.fieldStore.GetLinkedFields([]string{owner.ID}, nil)
	if err != nil {
		return fmt.Errorf("field %s: failed to look up the fields linked to it: %w", owner.ID, err)
	}
	var locked, self, held storedValueBreaches
	var lockedIn, selfIn, heldIn heldFields
	for _, field := range append([]*model.PropertyField{owner}, linked...) {
		if inc, ok := incoming[field.ID]; ok && field.ID != owner.ID {
			// A field this call unlinks takes over its own copy of owner's options before the
			// drop is applied, so its values keep naming an option it still has.
			if inc.LinkSourceID() != owner.ID {
				continue
			}
			field = inc
		}
		if field.IsPSAv1() {
			continue
		}
		if field.ObjectType == model.PropertyFieldObjectTypeSystem || field.ObjectType == model.PropertyFieldObjectTypeChannel {
			read, err := ps.parentRuleReadsField(rctx, field, incoming)
			if err != nil {
				return fmt.Errorf("field %s: failed to look up the child fields of field %s: %w", owner.ID, field.ID, err)
			}
			if read {
				count, examples, err := ps.valueStore.CountValuesHoldingOptions(field.GroupID, field.ID, optionIDs, nil, storedValueExamples)
				if err != nil {
					return fmt.Errorf("field %s: failed to count the values of field %s that hold the options: %w", owner.ID, field.ID, err)
				}
				heldIn.add(count, field)
				held.add(count, examples)
			}
		}
		if !storedValueMatters(field) {
			continue
		}
		var scope *store.PostValueScope
		if field.ObjectType == model.PropertyFieldObjectTypePost {
			// Values on deleted posts are not live: nobody can open or correct them.
			scope = &store.PostValueScope{}
		}
		count, examples, err := ps.valueStore.CountValuesHoldingOptions(field.GroupID, field.ID, optionIDs, scope, storedValueExamples)
		if err != nil {
			return fmt.Errorf("field %s: failed to count the values of field %s that hold the options: %w", owner.ID, field.ID, err)
		}
		// A locked field is counted once, as locked, whatever rules it carries.
		if field.Mutability.OrMutable() == model.PropertyFieldMutabilityMutable {
			selfIn.add(count, field)
			self.add(count, examples)
			continue
		}
		lockedIn.add(count, field)
		locked.add(count, examples)
	}
	// Managing a field's options doesn't mean the caller may read its values, so the count and
	// target IDs stay in the details, which clients don't get.
	if locked.Count > 0 {
		examples := strings.Join(locked.Examples, ", ")
		names, ids := lockedIn.join()
		return model.NewAppError(caller, "app.property_field.option_delete_locked_values.app_error",
			map[string]any{"FieldNames": names},
			fmt.Sprintf("field %s: deleting options: %d locked values of field %s hold them, e.g. %s", owner.ID, locked.Count, ids, examples),
			http.StatusConflict)
	}
	if self.Count > 0 {
		examples := strings.Join(self.Examples, ", ")
		names, ids := selfIn.join()
		return model.NewAppError(caller, "app.property_field.option_delete_self_rule_values.app_error",
			map[string]any{"FieldNames": names},
			fmt.Sprintf("field %s: deleting options: %d values of field %s are raise-only or lower-only, e.g. %s", owner.ID, self.Count, ids, examples),
			http.StatusConflict)
	}
	if held.Count > 0 {
		examples := strings.Join(held.Examples, ", ")
		names, ids := heldIn.join()
		return model.NewAppError(caller, "app.property_field.option_delete_container_values.app_error",
			map[string]any{"FieldNames": names},
			fmt.Sprintf("field %s: deleting options: %d values of field %s are compared against by a parent rule, e.g. %s", owner.ID, held.Count, ids, examples),
			http.StatusConflict)
	}
	return nil
}

// parentRuleReadsField reports whether a child field's parent rule compares against field's
// values. Stored children are judged by their copy in incoming when they have one, and a field in
// incoming that is one object type below field on the same template counts if it carries the rule.
func (ps *PropertyService) parentRuleReadsField(rctx request.CTX, field *model.PropertyField, incoming map[string]*model.PropertyField) (bool, error) {
	hasRule := func(c *model.PropertyField) bool {
		return slices.ContainsFunc(c.Bounds, func(r model.PropertyBoundsRule) bool {
			return r.Reference == model.PropertyBoundsReferenceParent
		})
	}
	children, err := ps.childFieldsWithParentRule(rctx, field)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(children, func(c *model.PropertyField) bool {
		inc, ok := incoming[c.ID]
		return !ok || hasRule(inc)
	}) {
		return true, nil
	}
	return field.LinkSourceID() != "" && slices.ContainsFunc(slices.Collect(maps.Values(incoming)), func(c *model.PropertyField) bool {
		return model.PropertyFieldParentObjectType(c.ObjectType) == field.ObjectType &&
			c.LinkSourceID() == field.LinkSourceID() && hasRule(c)
	}), nil
}

// optionRanksChange reports whether saving field over existing can change how a stored value
// ranks: an option both hold moves rank, or an option the field deleted comes back, which the
// option upsert revives at whatever rank arrives. Only a rank field that supplies its options can.
// An option with an ID never stored for the field changes no comparison, so it is not a reason to
// recount; the store is asked only about incoming IDs that are not live.
func (ps *PropertyService) optionRanksChange(existing, field *model.PropertyField) (bool, error) {
	if existing.Type != model.PropertyFieldTypeRank || field.Type != model.PropertyFieldTypeRank || !model.PropertyFieldSuppliesOptions(field.Attrs) {
		return false, nil
	}
	old := buildOptionRankMap(existing)
	var notLive []string
	for id, rank := range buildOptionRankMap(field) {
		was, ok := old[id]
		if ok && was != rank {
			return true, nil
		}
		if !ok && id != "" {
			notLive = append(notLive, id)
		}
	}
	if len(notLive) == 0 {
		return false, nil
	}
	revived, err := ps.fieldStore.GetDeletedOptionIDs(existing, notLive)
	return len(revived) > 0, err
}

// rankChangeQueries returns the queries for the stored values that break a parent rule of a field
// linked to template once template takes ranks. Every rule is checked, not only new ones, and a
// linked field in the call is judged by its copy there. The IDs of the linked fields it judged are
// added to checked.
func (ps *PropertyService) rankChangeQueries(rctx request.CTX, template *model.PropertyField, ranks map[string]int, incoming map[string]*model.PropertyField, checked map[string]bool) ([]store.OutsideOptionsQuery, error) {
	linked, err := ps.fieldStore.GetLinkedFields([]string{template.ID}, nil)
	if err != nil {
		return nil, fmt.Errorf("field %s: failed to look up the fields linked to it: %w", template.ID, err)
	}
	var queries []store.OutsideOptionsQuery
	for _, child := range linked {
		if inc, ok := incoming[child.ID]; ok {
			child = inc
		}
		if child.IsPSAv1() {
			continue
		}
		checked[child.ID] = true
		// Fallback posts are left out: a post field carrying the rule is linked to this template
		// too, so it is one of linked and counts its own posts.
		found, err := ps.parentRuleQueries(rctx, child, parentRules(child.Bounds), ranks, incoming, false)
		if err != nil {
			return nil, err
		}
		queries = append(queries, found...)
	}
	return queries, nil
}

// fieldSaveBreaches returns a page of the stored values that saving field over existing leaves out
// of bounds, as refuseRulesBrokenByStoredValues judges them: the values breaking a parent rule field
// gains, and when there are none and the save locks the field, the values naming a deleted option;
// locks reports the second kind. When rulesChecked, a rank change in the same call has already
// judged field's rules, so none count as gained. added are the parent rules judged. A rule that
// can't be evaluated wraps errBoundsCheckFailed. incoming holds every field of the update call.
// targetType narrows the page as listBreaches does.
func (ps *PropertyService) fieldSaveBreaches(rctx request.CTX, field, existing *model.PropertyField, incoming map[string]*model.PropertyField, rulesChecked bool, targetType string, offset, limit int) (page breachPage, added model.PropertyBounds, locks bool, err error) {
	if !rulesChecked {
		added = slices.DeleteFunc(parentRules(field.Bounds), func(r model.PropertyBoundsRule) bool { return slices.Contains(existing.Bounds, r) })
	}
	ranks := buildOptionRankMap(existing)
	queries, err := ps.parentRuleQueries(rctx, field, added, ranks, incoming, true)
	if err != nil {
		return page, added, false, err
	}
	if page, err = ps.listBreaches(queries, ranks, targetType, offset, limit); err != nil || page.Total > 0 {
		return page, added, false, err
	}
	if !locksField(existing.Mutability, field.Mutability) {
		return page, added, false, nil
	}
	if queries, err = ps.deletedOptionQueries(existing); err != nil {
		return page, added, true, err
	}
	page, err = ps.listBreaches(queries, ranks, targetType, offset, limit)
	return page, added, true, err
}

// refuseRulesBrokenByStoredValues refuses a field save that adds a parent rule some stored value
// of the field already breaks, or whose check can't be completed, and one that locks a field whose
// values name a deleted option: they would be stuck, since the lock refuses the replacement value.
// It also refuses a change to the rank of an option that would put a stored value outside the
// parent rules of the fields linked to it. Removing or keeping a rule is never checked, a self rule
// can't be broken by a value that is already stored, and no other mutability change depends on
// stored values. fields hold the rules and mutability about to be stored; a field missing from
// existingByID, or a PSAv1 field, is skipped.
//
// A value written between this check and the field's write can still land out of bounds; the
// field's own write stays conditional on its UpdateAt, and there are no locks across objects.
//
// Without Enterprise Advanced nothing is checked: rules aren't enforced then, so a save isn't held to
// the values already stored.
func (ps *PropertyService) refuseRulesBrokenByStoredValues(rctx request.CTX, fields []*model.PropertyField, existingByID, incoming map[string]*model.PropertyField) error {
	if !ps.boundsEnforced() {
		return nil
	}

	// Linked fields whose rules a rank change in this call already judged with the new ranks, which
	// includes any rule new in the call.
	checked := map[string]bool{}
	for _, field := range fields {
		existing, ok := existingByID[field.ID]
		if !ok || field.IsPSAv1() || existing.IsPSAv1() {
			continue
		}
		changed, err := ps.optionRanksChange(existing, field)
		if err != nil {
			return fmt.Errorf("field %s: failed to look up its deleted options: %w", existing.ID, err)
		}
		if !changed {
			continue
		}
		ranks := buildOptionRankMap(field)
		queries, err := ps.rankChangeQueries(rctx, field, ranks, incoming, checked)
		if errors.Is(err, errBoundsCheckFailed) {
			return model.NewAppError("UpdatePropertyFields", "app.property_field.bounds_check_failed.app_error", nil, err.Error(), http.StatusConflict).Wrap(err)
		}
		if err != nil {
			return err
		}
		page, err := ps.listBreaches(queries, ranks, "", 0, storedValueExamples)
		if err != nil {
			return fmt.Errorf("field %s: %w", field.ID, err)
		}
		if page.Total > 0 {
			examples := page.examples()
			return model.NewAppError("UpdatePropertyFields", "app.property_field.option_ranks_stored_values.app_error",
				map[string]any{"Count": page.Total, "Examples": examples},
				fmt.Sprintf("field %s: new option ranks put %d stored values of field %s out of bounds, e.g. %s", field.ID, page.Total, page.firstFieldID(), examples),
				http.StatusConflict)
		}
	}

	for _, field := range fields {
		existing, ok := existingByID[field.ID]
		if !ok || field.IsPSAv1() || existing.IsPSAv1() {
			continue
		}
		page, added, locks, err := ps.fieldSaveBreaches(rctx, field, existing, incoming, checked[field.ID], "", 0, storedValueExamples)
		if errors.Is(err, errBoundsCheckFailed) {
			return model.NewAppError("UpdatePropertyFields", "app.property_field.bounds_check_failed.app_error", nil, err.Error(), http.StatusConflict).Wrap(err)
		}
		if err != nil {
			return err
		}
		if page.Total == 0 {
			continue
		}
		examples := page.examples()
		if locks {
			return model.NewAppError("UpdatePropertyFields", "app.property_field.mutability_deleted_options.app_error",
				map[string]any{"Count": page.Total, "Examples": examples},
				fmt.Sprintf("field %s: mutability %s: %d values name a deleted option, e.g. %s", field.ID, field.Mutability, page.Total, examples),
				http.StatusConflict)
		}
		rules := make([]string, 0, len(added))
		for _, r := range added {
			rules = append(rules, string(r.Operator)+" "+string(r.Reference))
		}
		return model.NewAppError("UpdatePropertyFields", "app.property_field.bounds_stored_values.app_error",
			map[string]any{"Count": page.Total, "Examples": examples},
			fmt.Sprintf("field %s: new bounds rules %s: %d stored values out of bounds, e.g. %s", field.ID, strings.Join(rules, ", "), page.Total, examples),
			http.StatusConflict)
	}
	return nil
}
