// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Puts the focus back on the textbox that the post edit started from.
// Saving and cancelling an edit both use this, so focus ends up in the same place.
export function refocusAfterEdit(refocusId: string) {
    if (refocusId) {
        document.getElementById(refocusId)?.focus();
    }
}
