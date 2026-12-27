// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type testAuditable struct {
	id string
}

func (a testAuditable) Auditable() map[string]any {
	return map[string]any{"id": a.id}
}

func TestAuditRecordAddEventParameter(t *testing.T) {
	t.Run("initializes nil parameters map", func(t *testing.T) {
		rec := &AuditRecord{}
		assert.Nil(t, rec.EventData.Parameters)

		rec.AddEventParameter("key", "value")

		assert.Equal(t, map[string]any{"key": "value"}, rec.EventData.Parameters)
	})

	t.Run("keeps existing parameters", func(t *testing.T) {
		rec := &AuditRecord{}
		rec.AddEventParameter("a", true)
		rec.AddEventParameter("b", 1)
		rec.AddEventParameter("c", int64(2))
		rec.AddEventParameter("d", []string{"x", "y"})
		rec.AddEventParameter("e", map[string]string{"k": "v"})

		assert.Equal(t, map[string]any{
			"a": true,
			"b": 1,
			"c": int64(2),
			"d": []string{"x", "y"},
			"e": map[string]string{"k": "v"},
		}, rec.EventData.Parameters)
	})

	t.Run("wrapper matches method", func(t *testing.T) {
		viaMethod := &AuditRecord{}
		viaMethod.AddEventParameter("key", []string{"a"})
		viaFunc := &AuditRecord{}
		AddEventParameterToAuditRec(viaFunc, "key", []string{"a"})

		assert.Equal(t, viaMethod.EventData.Parameters, viaFunc.EventData.Parameters)
	})
}

func TestAuditRecordAddEventParameterAuditableArray(t *testing.T) {
	vals := []testAuditable{{id: "1"}, {id: "2"}}
	expected := map[string]any{"items": []map[string]any{{"id": "1"}, {"id": "2"}}}

	t.Run("initializes nil parameters map", func(t *testing.T) {
		rec := &AuditRecord{}
		rec.AddEventParameterAuditableArray("items", vals)

		assert.Equal(t, expected, rec.EventData.Parameters)
	})

	t.Run("interface element type", func(t *testing.T) {
		rec := &AuditRecord{}
		rec.AddEventParameterAuditableArray("items", []Auditable{vals[0], vals[1]})

		assert.Equal(t, expected, rec.EventData.Parameters)
	})

	t.Run("wrapper matches method", func(t *testing.T) {
		rec := &AuditRecord{}
		AddEventParameterAuditableArrayToAuditRec(rec, "items", vals)

		assert.Equal(t, expected, rec.EventData.Parameters)
	})
}
