// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {render, screen} from '@testing-library/react';
import React from 'react';

import {withIntl} from 'tests/helpers/intl-test-helper';

import BetaTag from './beta_tag';

describe('components/widgets/tag/BetaTag', () => {
    test('should render BETA tag with default props', () => {
        render(withIntl(<BetaTag/>));

        const betaText = screen.getByText('BETA');
        expect(betaText).toBeInTheDocument();

        const tag = betaText.parentElement;
        expect(tag).toHaveClass('Tag', 'BetaTag');
        expect(tag).toHaveAttribute('data-testid', 'beta-tag');
        expect(tag?.className).toMatch(/tag--size-small/);
        expect(tag?.className).toMatch(/tag--type-info_/);
    });

    test('should render BETA tag with custom className', () => {
        render(withIntl(<BetaTag className={'test'}/>));

        const betaText = screen.getByText('BETA');
        expect(betaText).toBeInTheDocument();

        const tag = betaText.parentElement;
        expect(tag).toHaveClass('Tag', 'BetaTag', 'test');
    });

    test('should render BETA tag with custom size', () => {
        render(withIntl(<BetaTag size='medium'/>));

        const betaText = screen.getByText('BETA');
        expect(betaText).toBeInTheDocument();

        const tag = betaText.parentElement;
        expect(tag).toHaveClass('Tag', 'BetaTag');
        expect(tag?.className).toMatch(/tag--size-medium/);
        expect(tag?.className).toMatch(/tag--type-info_/);
    });

    test('should render BETA tag with custom type', () => {
        render(withIntl(<BetaTag type='success'/>));

        const betaText = screen.getByText('BETA');
        expect(betaText).toBeInTheDocument();

        const tag = betaText.parentElement;
        expect(tag).toHaveClass('Tag', 'BetaTag');
        expect(tag?.className).toMatch(/tag--type-success/);
    });
});
