// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {defineMessage} from 'react-intl';

import {renderWithContext, screen} from 'tests/react_testing_utils';
import {LicenseSkus} from 'utils/constants';

import InlineSectionFeatureDiscovery from './inline_section_feature_discovery';

describe('components/admin_console/InlineSectionFeatureDiscovery', () => {
    const baseProps = {
        featureName: 'test_feature',
        title: defineMessage({id: 'test.title', defaultMessage: 'Feature title'}),
        description: defineMessage({id: 'test.description', defaultMessage: 'Feature description'}),
        learnMoreURL: 'https://example.com/docs',
    };

    test('shows an Enterprise Advanced badge by default', () => {
        renderWithContext(<InlineSectionFeatureDiscovery {...baseProps}/>);

        expect(screen.getByText('Feature title')).toBeInTheDocument();
        expect(screen.getByText('Feature description')).toBeInTheDocument();
        expect(screen.getByLabelText('Requires Enterprise Advanced license')).toBeInTheDocument();
    });

    test('shows the badge for the given SKU', () => {
        renderWithContext(
            <InlineSectionFeatureDiscovery
                {...baseProps}
                requiredSku={LicenseSkus.Enterprise}
            />,
        );

        expect(screen.getByLabelText('Requires Enterprise license')).toBeInTheDocument();
        expect(screen.queryByLabelText('Requires Enterprise Advanced license')).not.toBeInTheDocument();
    });
});
