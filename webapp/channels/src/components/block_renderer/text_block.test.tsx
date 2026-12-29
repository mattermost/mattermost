// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import {MmBlocksInlineMarkdownActionsContext} from './context';
import {TextBlock} from './text_block';

jest.mock('components/markdown', () => ({
    __esModule: true,
    default: jest.fn((props: {
        message: string;
        postId: string;
        mmBlocksActionCookie?: string;
        integrationFormat?: string;
        imageProps?: {onImageLoaded?: () => void};
    }) => (
        <div data-testid='markdown-mock'>
            <span data-testid='markdown-message'>{props.message}</span>
            <span data-testid='markdown-cookie'>{props.mmBlocksActionCookie ?? ''}</span>
            <span data-testid='markdown-format'>{props.integrationFormat ?? ''}</span>
            {props.imageProps?.onImageLoaded && (
                <button
                    data-testid='markdown-image-loaded'
                    onClick={props.imageProps.onImageLoaded}
                />
            )}
        </div>
    )),
}));

describe('TextBlock', () => {
    it('returns null when text is empty', () => {
        const {container} = renderWithContext(
            <TextBlock
                block={{type: 'text', text: ''}}
                postId='post-1'
            />,
        );
        expect(container).toBeEmptyDOMElement();
    });

    it('renders markdown with message and subtle/small classes', () => {
        renderWithContext(
            <TextBlock
                block={{type: 'text', text: 'Hello **world**', is_subtle: true, size: 'small'}}
                postId='post-1'
            />,
        );

        expect(screen.getByTestId('markdown-mock')).toBeInTheDocument();
        expect(screen.getByTestId('markdown-message')).toHaveTextContent('Hello **world**');
        expect(screen.getByTestId('markdown-mock').parentElement).toHaveClass('mm-blocks-text--subtle', 'mm-blocks-text--small');
    });

    describe('collapse_height', () => {
        const setScrollHeight = (height: number) => {
            jest.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockReturnValue(height);
        };

        beforeEach(() => {
            jest.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
                cb(0);
                return 0;
            });
        });

        afterEach(() => {
            jest.restoreAllMocks();
        });

        it('collapses text taller than collapse_height behind a Show more toggle', async () => {
            setScrollHeight(500);
            renderWithContext(
                <TextBlock
                    block={{type: 'text', text: 'Long attachment text', collapse_height: 200}}
                    postId='post-1'
                />,
            );

            const textContainer = screen.getByTestId('markdown-mock').parentElement!;
            expect(textContainer).toHaveStyle({maxHeight: '200px'});
            const showMore = screen.getByRole('button', {name: 'Show more'});

            await userEvent.click(showMore);

            expect(screen.getByRole('button', {name: 'Show less'})).toBeInTheDocument();
            expect(textContainer).not.toHaveStyle({maxHeight: '200px'});
        });

        it('does not show a toggle when text fits within collapse_height', () => {
            setScrollHeight(100);
            renderWithContext(
                <TextBlock
                    block={{type: 'text', text: 'Short attachment text', collapse_height: 200}}
                    postId='post-1'
                />,
            );

            expect(screen.queryByRole('button', {name: 'Show more'})).not.toBeInTheDocument();
        });

        it('shows the toggle when an inline image grows the text past collapse_height', async () => {
            setScrollHeight(100);
            renderWithContext(
                <TextBlock
                    block={{type: 'text', text: '![tall](https://example.com/tall.png)', collapse_height: 200}}
                    postId='post-1'
                />,
            );
            expect(screen.queryByRole('button', {name: 'Show more'})).not.toBeInTheDocument();

            setScrollHeight(500);
            await userEvent.click(screen.getByTestId('markdown-image-loaded'));

            expect(screen.getByRole('button', {name: 'Show more'})).toBeInTheDocument();
        });

        it('does not cap or collapse text without collapse_height', () => {
            setScrollHeight(500);
            renderWithContext(
                <TextBlock
                    block={{type: 'text', text: 'Native block text'}}
                    postId='post-1'
                />,
            );

            expect(screen.queryByRole('button', {name: 'Show more'})).not.toBeInTheDocument();
            expect(screen.getByTestId('markdown-mock').parentElement).toHaveClass('mm-blocks-text');
        });
    });

    it('passes inline markdown action cookie and format from context', () => {
        renderWithContext(
            <MmBlocksInlineMarkdownActionsContext.Provider
                value={{
                    mmBlocksActionCookie: 'encrypted-cookie',
                    integrationFormat: 'mm_block',
                }}
            >
                <TextBlock
                    block={{type: 'text', text: 'Action text'}}
                    postId='post-1'
                />
            </MmBlocksInlineMarkdownActionsContext.Provider>,
        );

        expect(screen.getByTestId('markdown-cookie')).toHaveTextContent('encrypted-cookie');
        expect(screen.getByTestId('markdown-format')).toHaveTextContent('mm_block');
    });
});
