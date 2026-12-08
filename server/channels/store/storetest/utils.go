// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	mathrand "math/rand/v2"

	"github.com/mattermost/mattermost/server/public/model"
)

// This function has a copy of it in app/helper_test
// NewTestID is used for testing as a replacement for model.NewId(). It is a [A-Z0-9] string 26
// characters long. It replaces every odd character with a digit.
func NewTestID() string {
	newID := []byte(model.NewId())

	for i := 1; i < len(newID); i = i + 2 {
		newID[i] = 48 + newID[i-1]%10
	}

	return string(newID)
}

// Returns the column name for PostgreSQL.
func quoteColumnName(driver string, columnName string) string {
	return columnName
}

const PlusSubUnderlineString = "+-_"

// NewEmojiName is a NewId replaced with at least one special word from set {'+', '-', '_'} to make an unnormalized emoji name
func NewEmojiName() string {
	letterId := model.NewId()
	// generate choice sequence
	specialWordNum := mathrand.IntN(len(letterId)) + 1
	idxs := mathrand.Perm(len(letterId))[:specialWordNum]
	// replace
	idBytes := []byte(letterId)
	for i := range idxs {
		idBytes[idxs[i]] = PlusSubUnderlineString[mathrand.IntN(len(PlusSubUnderlineString))]
	}
	return string(idBytes)
}
