// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {ModalIdentifiers} from 'utils/constants';

import EELicenseModal from './ee_license_modal';

describe('components/admin_console/license_settings/modals/EELicenseModal', () => {
    const initialState = {
        views: {
            modals: {
                modalState: {
                    [ModalIdentifiers.ENTERPRISE_EDITION_LICENSE]: {
                        open: true,
                    },
                },
            },
        },
    };

    test('should let keyboard users move focus from the close button to the license text', async () => {
        renderWithContext(<EELicenseModal/>, initialState);

        const licenseText = screen.getByRole('region', {name: 'Enterprise Edition License'});

        screen.getByRole('button', {name: 'Close'}).focus();
        await userEvent.tab();

        expect(licenseText).toHaveFocus();
    });
});
