// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages} from 'react-intl';

// Shown under a disabled Start call menu item to say why a call can't be started there.
export const callUnavailableReasons = defineMessages({
    archivedChannel: {
        id: 'start_call_menu.unavailable.archived_channel',
        defaultMessage: 'Calls are not available in archived channels.',
        description: 'Shown under the disabled Start call menu item in an archived channel.',
    },
    deactivatedUser: {
        id: 'start_call_menu.unavailable.deactivated_user',
        defaultMessage: 'Calls are not available with a deactivated user.',
        description: 'Shown under the disabled Start call menu item in a direct message, or in the profile popover, of a deactivated user.',
    },
});
