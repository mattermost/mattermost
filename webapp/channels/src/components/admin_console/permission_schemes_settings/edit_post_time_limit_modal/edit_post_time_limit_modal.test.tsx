// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AdminConfig} from '@mattermost/types/config';

import {fireEvent, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import EditPostTimeLimitModal from './edit_post_time_limit_modal';

function renderModal(postEditTimeLimit: number) {
    const patchConfig = jest.fn().mockResolvedValue({data: {}});
    const onClose = jest.fn();
    const config = {ServiceSettings: {PostEditTimeLimit: postEditTimeLimit}} as Partial<AdminConfig>;

    renderWithContext(
        <EditPostTimeLimitModal
            config={config}
            show={true}
            onClose={onClose}
            actions={{patchConfig}}
        />,
    );

    return {patchConfig, onClose};
}

describe('EditPostTimeLimitModal', () => {
    test('saves a time limit chosen with the "Can edit for" radio', async () => {
        const {patchConfig, onClose} = renderModal(-1);

        expect(screen.getByRole('radio', {name: 'Anytime'})).toBeChecked();
        expect(screen.getByRole('radio', {name: 'Can edit for seconds after posting'})).not.toBeChecked();

        await userEvent.click(screen.getByRole('radio', {name: 'Can edit for seconds after posting'}));

        expect(screen.getByRole('radio', {name: 'Can edit for seconds after posting'})).toBeChecked();
        expect(screen.getByRole('radio', {name: 'Anytime'})).not.toBeChecked();

        fireEvent.change(screen.getByRole('spinbutton'), {target: {value: '300'}});
        await userEvent.click(screen.getByRole('button', {name: 'Save Edit Time'}));

        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(patchConfig).toHaveBeenCalledWith({ServiceSettings: {PostEditTimeLimit: 300}});
    });

    test('clears the time limit when "Anytime" is chosen', async () => {
        const {patchConfig, onClose} = renderModal(300);

        expect(screen.getByRole('radio', {name: 'Can edit for seconds after posting'})).toBeChecked();
        expect(screen.getByRole('spinbutton')).toHaveValue(300);

        await userEvent.click(screen.getByRole('radio', {name: 'Anytime'}));

        expect(screen.getByRole('radio', {name: 'Anytime'})).toBeChecked();
        expect(screen.getByRole('spinbutton')).toHaveAttribute('readonly');

        await userEvent.click(screen.getByRole('button', {name: 'Save Edit Time'}));

        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(patchConfig).toHaveBeenCalledWith({ServiceSettings: {PostEditTimeLimit: -1}});
    });
});
