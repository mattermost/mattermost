// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {POLICY_SIMULATION_BLAME_SOURCES} from '@mattermost/types/access_control';

import {renderWithContext, screen} from 'tests/react_testing_utils';

import DecisionChip from './decision_chip';

describe('components/admin_console/access_control/modals/simulate_access/DecisionChip', () => {
    test('renders a governed-deny decision as denied with the governed_no_role reason', () => {
        renderWithContext(
            <DecisionChip decision={{decision: false, blame: [{source: POLICY_SIMULATION_BLAME_SOURCES.GOVERNED_NO_ROLE}]}}/>,
        );

        const chip = screen.getByTestId('simulate-access-row-chip-deny');
        expect(chip).toHaveTextContent('Denied · no policy covers this role');
        expect(screen.queryByText(/doesn't apply/)).not.toBeInTheDocument();
    });

    test('keeps no_applicable_policy as the neutral not-applicable chip', () => {
        renderWithContext(
            <DecisionChip decision={{decision: false, blame: [{source: POLICY_SIMULATION_BLAME_SOURCES.NO_APPLICABLE_POLICY}]}}/>,
        );

        expect(screen.getByTestId('simulate-access-row-chip-not-applicable')).toHaveTextContent("policy doesn't apply to this user");
    });
});
