// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"encoding/json"
	"slices"

	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// projectionField is a live property field and the live options its values may name.
type projectionField struct {
	ID            string
	Name          string
	Type          model.PropertyFieldType
	LinkedFieldID string
	options       map[string]projectionOption
}

type projectionOption struct {
	Name string
	Rank *int64
}

type projectionValue struct {
	TargetID   string
	TargetType string
	FieldID    string
	Value      []byte
}

// loadProjectionFields reads the live fields of objectType with their live options. An option
// is live for a field when it is not deleted and belongs to the field or to the field it links to.
func (s *SqlAttributesStore) loadProjectionFields(rctx request.CTX, objectType string) (map[string]*projectionField, error) {
	var rows []struct {
		ID            string
		Name          string
		Type          model.PropertyFieldType
		LinkedFieldID string
	}
	query := s.getQueryBuilder().
		Select("ID", "Name", "Type", "COALESCE(LinkedFieldID, '') AS LinkedFieldID").
		From("PropertyFields").
		Where(sq.Eq{"ObjectType": objectType, "DeleteAt": 0})
	if err := s.DBXFromContext(rctx.Context()).SelectBuilder(&rows, query); err != nil {
		return nil, errors.Wrap(err, "failed to read property fields for the attribute projection")
	}

	fields := make(map[string]*projectionField, len(rows))
	optionOwners := map[string][]*projectionField{}
	for _, r := range rows {
		f := &projectionField{ID: r.ID, Name: r.Name, Type: r.Type, LinkedFieldID: r.LinkedFieldID}
		fields[r.ID] = f
		if !f.Type.SupportsOptions() {
			continue
		}
		f.options = map[string]projectionOption{}
		optionOwners[f.ID] = append(optionOwners[f.ID], f)
		if f.LinkedFieldID != "" && f.LinkedFieldID != f.ID {
			optionOwners[f.LinkedFieldID] = append(optionOwners[f.LinkedFieldID], f)
		}
	}
	if len(optionOwners) == 0 {
		return fields, nil
	}

	var options []struct {
		ID      string
		FieldID string
		Name    string
		Rank    *int64
	}
	optionQuery := s.getQueryBuilder().
		Select("ID", "FieldID", "Name", "Rank").
		From("PropertyOptions").
		Where(sq.Eq{"FieldID": slices.Collect(mapKeys(optionOwners)), "DeleteAt": 0})
	if err := s.DBXFromContext(rctx.Context()).SelectBuilder(&options, optionQuery); err != nil {
		return nil, errors.Wrap(err, "failed to read property options for the attribute projection")
	}
	for _, o := range options {
		for _, f := range optionOwners[o.FieldID] {
			f.options[o.ID] = projectionOption{Name: o.Name, Rank: o.Rank}
		}
	}
	return fields, nil
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// projectSubjects reads the live values of the given targets and projects them per target, so
// decisions, the simulator and the search index all see the same attributes:
//
//   - select: the option's name; rank: {"name", "rank"}; multiselect: the options' names; graph:
//     the option identifiers. A select or rank value that is not a non-empty string is left out.
//   - A select, rank, multiselect or graph value naming any option that is not live is left out
//     whole: the key is missing, never null, so a deleted option cannot make a comparison grant.
//   - A cleared value (null, "" or [], see model.IsEmptyPropertyValue) of any type is left out,
//     so a negated rule treats a cleared target as it treats one that never had a value.
//   - A multiselect value that is not an array projects as itself; a graph value that is not an
//     array projects as [].
//   - Any other type projects as stored.
func (s *SqlAttributesStore) projectSubjects(rctx request.CTX, groupID string, fields map[string]*projectionField, targetIDs []string) ([]*model.Subject, error) {
	if len(targetIDs) == 0 || len(fields) == 0 {
		return nil, nil
	}

	var values []projectionValue
	query := s.getQueryBuilder().
		Select("TargetID", "TargetType", "FieldID", "Value").
		From("PropertyValues").
		Where(sq.Eq{
			"GroupID":  groupID,
			"TargetID": targetIDs,
			"FieldID":  slices.Collect(mapKeys(fields)),
			"DeleteAt": 0,
		}).
		OrderBy("TargetID", "FieldID")
	if err := s.DBXFromContext(rctx.Context()).SelectBuilder(&values, query); err != nil {
		return nil, errors.Wrap(err, "failed to read property values for the attribute projection")
	}

	var subjects []*model.Subject
	var current *model.Subject
	for _, v := range values {
		if current == nil || current.ID != v.TargetID {
			if current != nil && len(current.Attributes) > 0 {
				subjects = append(subjects, current)
			}
			current = &model.Subject{ID: v.TargetID, Type: v.TargetType, Attributes: map[string]any{}}
		}
		f := fields[v.FieldID]
		projected, ok, err := projectValue(f, v.Value)
		if err != nil {
			return nil, errors.Wrapf(err, "failed to project value of field %s for target %s", v.FieldID, v.TargetID)
		}
		if ok {
			current.Attributes[f.Name] = projected
		}
	}
	if current != nil && len(current.Attributes) > 0 {
		subjects = append(subjects, current)
	}
	return subjects, nil
}

// projectValue projects one stored value of f. ok is false when the attribute is left out.
func projectValue(f *projectionField, raw []byte) (any, bool, error) {
	if model.IsEmptyPropertyValue(raw) {
		return nil, false, nil
	}
	var stored any
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, false, err
	}

	switch f.Type {
	case model.PropertyFieldTypeSelect, model.PropertyFieldTypeRank:
		id, isString := stored.(string)
		if !isString || id == "" {
			return nil, false, nil
		}
		option, live := f.options[id]
		if !live {
			return nil, false, nil
		}
		if f.Type == model.PropertyFieldTypeSelect {
			return option.Name, true, nil
		}
		var rank any
		if option.Rank != nil {
			rank = float64(*option.Rank)
		}
		return map[string]any{"name": option.Name, "rank": rank}, true, nil

	case model.PropertyFieldTypeMultiselect, model.PropertyFieldTypeGraph:
		held, isArray := stored.([]any)
		if !isArray {
			if f.Type == model.PropertyFieldTypeGraph {
				return []any{}, true, nil
			}
			return stored, true, nil
		}
		projected := make([]any, 0, len(held))
		for _, h := range held {
			id, isString := h.(string)
			if !isString {
				return nil, false, nil
			}
			option, live := f.options[id]
			if !live {
				return nil, false, nil
			}
			if f.Type == model.PropertyFieldTypeGraph {
				projected = append(projected, id)
			} else {
				projected = append(projected, option.Name)
			}
		}
		return projected, true, nil
	}
	return stored, true, nil
}
