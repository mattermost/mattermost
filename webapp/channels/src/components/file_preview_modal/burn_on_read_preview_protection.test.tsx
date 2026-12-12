// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext} from 'tests/react_testing_utils';
import {screenshotDetectionManager} from 'utils/burn_on_read_screenshot_detection';

import BurnOnReadPreviewProtection from './burn_on_read_preview_protection';

jest.mock('utils/burn_on_read_screenshot_detection', () => ({
    screenshotDetectionManager: {
        register: jest.fn(),
        unregister: jest.fn(),
    },
}));

describe('BurnOnReadPreviewProtection', () => {
    test('should keep the deterrents active while mounted', () => {
        const {unmount} = renderWithContext(<BurnOnReadPreviewProtection/>);

        expect(screenshotDetectionManager.register).toHaveBeenCalledTimes(1);
        expect(screenshotDetectionManager.unregister).not.toHaveBeenCalled();

        unmount();

        expect(screenshotDetectionManager.unregister).toHaveBeenCalledTimes(1);
    });
});
