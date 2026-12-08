// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package einterfaces

// AccessControlSearchIndexObserver is told about every change the access control search index
// keeps a copy of or must reread. The index answers searches only, never access decisions.
//
// Every method only queues work in memory and returns at once: they run on request paths and in
// cluster handlers, which must never wait on the index.
type AccessControlSearchIndexObserver interface {
	// ObserveSessionAttributes delivers the values a session attested, as the session attribute
	// cache merged them on this node, locally or from a peer's broadcast.
	ObserveSessionAttributes(sessionID string, attrs map[string]any, updatedAt int64)
	// ObserveSessionRemoved reports a session whose attributes were invalidated.
	ObserveSessionRemoved(sessionID string)
	// ObserveAllSessionAttributesRemoved reports that the whole session attribute cache was cleared.
	ObserveAllSessionAttributesRemoved()
	// ObserveUserSessionsChanged reports that a user's sessions may have been revoked.
	ObserveUserSessionsChanged(userID string)
	// ObserveAllUserSessionsChanged reports that any user's sessions may have been revoked.
	ObserveAllUserSessionsChanged()
	// ObserveAttributesChanged reports targets whose stored attributes changed, after the write
	// committed. It carries ids only: the index rereads the values from the database.
	ObserveAttributesChanged(objectType string, targetIDs []string)
	// ObserveAttributeSchemaChanged reports a committed field or option change, which can alter
	// the attributes of every target of a type.
	ObserveAttributeSchemaChanged()
}
