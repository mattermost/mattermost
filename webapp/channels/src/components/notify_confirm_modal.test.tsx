// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen} from 'tests/react_testing_utils';

import NotifyConfirmModal from './notify_confirm_modal';

describe('NotifyConfirmModal', () => {
    const renderModal = (memberNotifyCount: number, channelTimezoneCount: number) => renderWithContext(
        <NotifyConfirmModal
            mentions={['@all']}
            memberNotifyCount={memberNotifyCount}
            channelTimezoneCount={channelTimezoneCount}
            onConfirm={jest.fn()}
            onExited={jest.fn()}
        />,
    );

    it('agrees the number of people and of timezones with their counts', () => {
        const {unmount} = renderModal(1, 1);
        expect(screen.getByText('1 person')).toBeInTheDocument();
        expect(screen.getByText('1 timezone')).toBeInTheDocument();
        unmount();

        renderModal(12, 3);
        expect(screen.getByText('12 people')).toBeInTheDocument();
        expect(screen.getByText('3 timezones')).toBeInTheDocument();
    });
});
