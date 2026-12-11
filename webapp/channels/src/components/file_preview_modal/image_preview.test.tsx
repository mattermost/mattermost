// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent} from '@testing-library/react';
import React from 'react';

import ImagePreview from 'components/file_preview_modal/image_preview';

import {render, screen} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

describe('components/view_image/ImagePreview', () => {
    const fileInfo1 = TestHelper.getFileInfoMock({id: 'file_id', extension: 'm4a', has_preview_image: false});
    const baseProps = {
        canDownloadFiles: true,
        fileInfo: fileInfo1,
    };

    test('should apply transform when scale is provided and not 1', () => {
        const props = {
            ...baseProps,
            scale: 2,
        };

        render(<ImagePreview {...props}/>);

        expect(screen.getByTestId('imagePreview')).toHaveStyle('transform: scale(2)');
    });

    test('should not apply transform when scale is 1', () => {
        const props = {
            ...baseProps,
            scale: 1,
        };

        render(<ImagePreview {...props}/>);

        expect(screen.getByTestId('imagePreview').getAttribute('style') || '').not.toContain('transform');
    });

    test('should call onWheel handler when wheel event fires on image', () => {
        const onWheel = jest.fn();
        const props = {
            ...baseProps,
            onWheel,
        };

        render(<ImagePreview {...props}/>);

        fireEvent.wheel(screen.getByRole('link'), {deltaY: -100});
        expect(onWheel).toHaveBeenCalledTimes(1);
    });

    const svgFileInfo = (width: number, height: number) => TestHelper.getFileInfoMock({
        id: 'svg_file_id',
        extension: 'svg',
        width,
        height,
        has_preview_image: false,
    });

    test('should size an SVG from the dimensions the server derived', () => {
        const props = {
            ...baseProps,
            fileInfo: svgFileInfo(800, 600),
        };

        render(<ImagePreview {...props}/>);

        expect(screen.getByTestId('imagePreview')).toHaveStyle({width: '800px', height: 'auto'});
    });

    test('should size an SVG when downloads are disabled', () => {
        const props = {
            ...baseProps,
            canDownloadFiles: false,
            fileInfo: svgFileInfo(800, 600),
        };

        const {container} = render(<ImagePreview {...props}/>);

        expect(container.querySelector('img')).toHaveStyle({width: '800px', height: 'auto'});
    });

    test.each([
        ['no dimensions', 0],
        ['a negative width', -800],
    ])('should leave an SVG with %s to be sized by the browser', (_, width) => {
        const props = {
            ...baseProps,
            fileInfo: svgFileInfo(width, 600),
        };

        render(<ImagePreview {...props}/>);

        // Any width other than the SVG's own collapses or distorts it, so no sizing may be applied
        expect(screen.getByTestId('imagePreview').style.width).toBe('');
        expect(screen.getByTestId('imagePreview').style.height).toBe('');
    });

    test('should not size a non-SVG image from its file dimensions', () => {
        const props = {
            ...baseProps,
            fileInfo: TestHelper.getFileInfoMock({
                id: 'png_file_id',
                extension: 'png',
                width: 800,
                height: 600,
            }),
        };

        render(<ImagePreview {...props}/>);

        expect(screen.getByTestId('imagePreview').style.width).toBe('');
    });

    test('should apply both transform and SVG sizing together', () => {
        const props = {
            ...baseProps,
            fileInfo: svgFileInfo(800, 600),
            scale: 2,
        };

        render(<ImagePreview {...props}/>);

        expect(screen.getByTestId('imagePreview')).toHaveStyle({
            transform: 'scale(2)',
            width: '800px',
            height: 'auto',
        });
    });

    test.each([
        ['downloads are allowed', true],
        ['downloads are disabled', false],
    ])('should show an image without a generated preview from the plain file URL the modal preloads when %s', (_, canDownloadFiles) => {
        const props = {
            ...baseProps,
            canDownloadFiles,
            fileInfo: TestHelper.getFileInfoMock({id: 'gif_file_id', extension: 'gif', has_preview_image: false, width: 200, height: 150}),
        };

        const {container} = render(<ImagePreview {...props}/>);

        // A different URL, such as one with ?download=1, can't reuse the preloaded response and fetches the file again
        expect(container.querySelector('img')!.getAttribute('src')).toMatch(/\/api\/v4\/files\/gif_file_id$/);
    });

    test.each([
        ['downloads are allowed', true],
        ['downloads are disabled', false],
    ])('should report an image that fails to load when %s', (_, canDownloadFiles) => {
        const onError = jest.fn();
        const {container} = render(
            <ImagePreview
                {...baseProps}
                canDownloadFiles={canDownloadFiles}
                onError={onError}
            />,
        );

        fireEvent.error(container.querySelector('img')!);

        expect(onError).toHaveBeenCalledTimes(1);
    });

    test('should show the generated preview of an image that has one', () => {
        const props = {
            ...baseProps,
            fileInfo: TestHelper.getFileInfoMock({id: 'png_file_id', extension: 'png', has_preview_image: true}),
        };

        render(<ImagePreview {...props}/>);

        expect(screen.getByTestId('imagePreview').getAttribute('src')).toMatch(/\/api\/v4\/files\/png_file_id\/preview$/);
    });

    test('should not download link for external file', () => {
        fileInfo1.link = 'https://example.com/image.png';
        const props = {
            ...baseProps,
            fileInfo: {
                ...fileInfo1,
                link: 'https://example.com/image.png',
                id: '',
            },
        };

        render(
            <ImagePreview {...props}/>,
        );

        expect(screen.getByRole('link')).toHaveAttribute('href', '#');
        expect(screen.getByTestId('imagePreview')).toHaveAttribute('src', props.fileInfo.link);
    });
});
