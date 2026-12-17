// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen} from 'tests/react_testing_utils';
import {LicenseSkus} from 'utils/constants';

import InlineSectionFeatureDiscovery from './inline_section_feature_discovery';

describe('InlineSectionFeatureDiscovery', () => {
    const baseProps = {
        featureName: 'test_feature',
        title: {id: 'test.title', defaultMessage: 'Feature title'},
        description: {id: 'test.description', defaultMessage: 'Feature description'},
        learnMoreURL: 'https://example.com/docs',
    };

    test('shows the Enterprise Advanced badge by default', () => {
        renderWithContext(<InlineSectionFeatureDiscovery {...baseProps}/>);

        expect(screen.getByLabelText('Requires Enterprise Advanced license')).toBeInTheDocument();
    });

    test('shows the badge for the sku it is given', () => {
        renderWithContext(
            <InlineSectionFeatureDiscovery
                {...baseProps}
                sku={LicenseSkus.Enterprise}
            />,
        );

        expect(screen.getByLabelText('Requires Enterprise license')).toBeInTheDocument();
        expect(screen.queryByLabelText('Requires Enterprise Advanced license')).not.toBeInTheDocument();
    });
});
