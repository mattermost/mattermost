// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import SizeAwareImage, {isGifUrl} from 'components/size_aware_image';

import {renderWithContext, act, screen} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

function simulateImageLoad(img: HTMLImageElement, naturalWidth: number, naturalHeight: number) {
    Object.defineProperty(img, 'naturalWidth', {value: naturalWidth, configurable: true});
    Object.defineProperty(img, 'naturalHeight', {value: naturalHeight, configurable: true});
    return act(() => {
        img.dispatchEvent(new Event('load', {bubbles: true}));
    });
}

function simulateImageError(img: HTMLImageElement) {
    return act(() => {
        img.dispatchEvent(new Event('error', {bubbles: true}));
    });
}

describe('components/SizeAwareImage', () => {
    const baseProps = {
        dimensions: {
            height: 200,
            width: 300,
        },
        onImageLoaded: jest.fn(),
        onImageLoadFail: jest.fn(),
        getFilePublicLink: jest.fn().mockReturnValue(Promise.resolve({data: {link: 'https://example.com/image.png'}})),
        src: 'https://example.com/image.png',
        className: 'class',
        fileInfo: TestHelper.getFileInfoMock({
            name: 'photo-1533709752211-118fcaf03312',
        }),
        enablePublicLink: true,
    };

    const state = {
        entities: {
            general: {
                config: {},
            },
            users: {
                currentUserId: 'currentUserId',
            },
        },
    };

    test('should render a placeholder when first mounted with dimensions and hide the image until it loads', () => {
        const {container} = renderWithContext(<SizeAwareImage {...baseProps}/>, state);

        // The placeholder is an <img> whose SVG data URI reserves the image's dimensions until it loads
        const placeholder = container.querySelector('.image-loading__container > img.image-loading__placeholder');
        expect(placeholder).not.toBeNull();
        expect(placeholder?.getAttribute('src')).toContain(encodeURIComponent('viewBox="0 0 300 200"'));

        // The placeholder is sized only by its src, like the real image, so CSS constraints scale it the same way
        expect(placeholder).not.toHaveAttribute('width');
        expect(placeholder).not.toHaveAttribute('height');

        // The actual image is rendered but its container is hidden until the image loads
        const realImage = screen.getByRole('img', {hidden: true});
        const imageContainer = realImage?.closest('.file-preview__button') as HTMLElement;
        expect(imageContainer.style.display).toEqual('none');
    });

    test('img should have inherited class name from prop', () => {
        renderWithContext(<SizeAwareImage {...{...baseProps, className: 'imgClass'}}/>, state);

        const img = screen.getByRole('img', {hidden: true});
        expect(img?.className).toEqual('imgClass');
    });

    test('should render a placeholder and has loader when showLoader is true', () => {
        const props = {
            ...baseProps,
            showLoader: true,
        };

        const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);
        expect(container.querySelector('.file__image-loading')).not.toBeNull();
    });

    test('should reserve a placeholder without rendering image content when renderPlaceholderOnly is true', () => {
        const props = {
            ...baseProps,
            showLoader: true,
            renderPlaceholderOnly: true,
            fileInfo: TestHelper.getFileInfoMock({
                ...baseProps.fileInfo,
                mime_type: 'mime_type',
                mini_preview: 'mini_preview',
            }),
        };

        const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);

        // Only the dimension-reserving placeholder is rendered, using an empty SVG data URI
        // rather than the mini preview, and no actual image content is shown.
        const placeholder = container.querySelector('.image-loading__container > img.image-loading__placeholder');
        expect(placeholder).not.toBeNull();
        expect(placeholder?.getAttribute('src')).toContain(encodeURIComponent('viewBox="0 0 300 200"'));
        expect(screen.queryByRole('img')).not.toBeInTheDocument();
        expect(container.querySelector('.file__image-loading')).toBeNull();
        expect((placeholder as HTMLElement).style.backgroundImage).toEqual('');
    });

    test('should give the placeholder the natural size of the image so CSS scales it like the real image', () => {
        const dimensions = {width: 3664, height: 2443};
        const {container} = renderWithContext(<SizeAwareImage {...{...baseProps, dimensions}}/>, state);

        const placeholder = container.querySelector('img.image-loading__placeholder') as HTMLElement;
        expect(placeholder.style.containIntrinsicSize).toEqual('3664px 2443px');
        expect(placeholder.style.aspectRatio).toEqual('auto 3664 / 2443');
        expect(placeholder.getAttribute('src')).toContain(encodeURIComponent('width="3664" height="2443" viewBox="0 0 3664 2443"'));
        expect(placeholder).not.toHaveAttribute('width');
        expect(placeholder).not.toHaveAttribute('height');
    });

    test('should give the placeholder the same explicit size as the real image', () => {
        const dimensions = {width: 1200, height: 300};
        const {container} = renderWithContext(<SizeAwareImage {...{...baseProps, dimensions, width: '200', height: '50'}}/>, state);

        const placeholder = container.querySelector('img.image-loading__placeholder') as HTMLElement;
        const realImage = screen.getByRole('img', {hidden: true});
        expect(placeholder).toHaveAttribute('width', '200');
        expect(placeholder).toHaveAttribute('height', '50');
        expect(realImage).toHaveAttribute('width', '200');
        expect(realImage).toHaveAttribute('height', '50');
    });

    test('should give the placeholder only the explicit width so its height follows the aspect ratio like the real image', () => {
        const dimensions = {width: 1200, height: 300};
        const {container} = renderWithContext(<SizeAwareImage {...{...baseProps, dimensions, width: '300'}}/>, state);

        const placeholder = container.querySelector('img.image-loading__placeholder') as HTMLElement;
        expect(placeholder).toHaveAttribute('width', '300');
        expect(placeholder).not.toHaveAttribute('height');
        expect(placeholder.style.aspectRatio).toEqual('auto 1200 / 300');
    });

    test('should apply the style prop to both the placeholder and the real image so their size caps match', () => {
        const style = {width: 'auto', height: 'auto', maxWidth: 204, maxHeight: 120, aspectRatio: '1'};
        const {container} = renderWithContext(<SizeAwareImage {...{...baseProps, style}}/>, state);

        const placeholder = container.querySelector('img.image-loading__placeholder') as HTMLElement;
        expect(placeholder).toHaveStyle({maxWidth: '204px', maxHeight: '120px', width: 'auto', height: 'auto'});
        expect(placeholder.style.containIntrinsicSize).toEqual('300px 200px');
        expect(placeholder.style.aspectRatio).toEqual('1');

        const realImage = screen.getByRole('img', {hidden: true});
        expect(realImage).toHaveStyle({maxWidth: '204px', maxHeight: '120px', width: 'auto', height: 'auto'});
        expect(realImage.style.aspectRatio).toEqual('1');
    });

    test('should render a mini preview when showLoader is true and preview is set', () => {
        const props = {
            ...baseProps,
            fileInfo: TestHelper.getFileInfoMock({
                ...baseProps.fileInfo,
                mime_type: 'mime_type',
                mini_preview: 'mini_preview',
            }),
        };

        // The component initially has loaded=false and error=false, so mini preview should show
        const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);

        // The mini preview has a fixed size, so it's drawn over the placeholder rather than used to size it
        const placeholder = container.querySelector('.image-loading__container img') as HTMLElement;
        expect(placeholder.style.backgroundImage).toEqual('url("data:mime_type;base64,mini_preview")');
        expect(placeholder.getAttribute('src')).toContain(encodeURIComponent('viewBox="0 0 300 200"'));
        expect(placeholder).not.toHaveAttribute('width');
        expect(placeholder).not.toHaveAttribute('height');
    });

    test('should not render the mini preview of a rejected file', () => {
        const props = {
            ...baseProps,
            isFileRejected: true,
            fileInfo: TestHelper.getFileInfoMock({
                ...baseProps.fileInfo,
                mime_type: 'mime_type',
                mini_preview: 'mini_preview',
            }),
        };

        const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);

        const placeholder = container.querySelector('img.image-loading__placeholder') as HTMLElement;
        expect(placeholder.getAttribute('src')).toContain(encodeURIComponent('viewBox="0 0 300 200"'));
        expect(placeholder.style.backgroundImage).toEqual('');
    });

    test('should leave display to CSS in loaded state', async () => {
        const {container} = renderWithContext(<SizeAwareImage {...baseProps}/>, state);

        const img = screen.getByRole('img', {hidden: true}) as HTMLImageElement;
        await simulateImageLoad(img, 300, 200);

        expect(screen.getByRole('img')).toBeVisible();

        const filePreviewButton = container.querySelector('.file-preview__button') as HTMLElement;
        expect(filePreviewButton.style.display).toEqual('');
    });

    test('should render the actual image when first mounted without dimensions', () => {
        const props = {...baseProps};
        Reflect.deleteProperty(props, 'dimensions');

        renderWithContext(<SizeAwareImage {...props}/>, state);

        // Initially error is false, so image should render with src
        const img = screen.getByRole('img', {hidden: true});
        expect(img?.getAttribute('src')).toEqual(baseProps.src);
    });

    test('should set loaded state when img loads and call onImageLoaded prop', async () => {
        const height = 123;
        const width = 1234;

        const {container} = renderWithContext(<SizeAwareImage {...baseProps}/>, state);

        const img = screen.getByRole('img', {hidden: true}) as HTMLImageElement;
        await simulateImageLoad(img, width, height);

        // Verify loaded state through DOM: file-preview__button should no longer be hidden
        const filePreviewButton = container.querySelector('.file-preview__button') as HTMLElement;
        expect(filePreviewButton.style.display).toEqual('');
        expect(baseProps.onImageLoaded).toHaveBeenCalledWith({height, width});
    });

    test('should call onImageLoadFail when image load fails and should keep the placeholder', async () => {
        const {container} = renderWithContext(<SizeAwareImage {...baseProps}/>, state);

        const img = screen.getByRole('img', {hidden: true}) as HTMLImageElement;
        await simulateImageError(img);

        expect(baseProps.onImageLoadFail).toHaveBeenCalled();

        // The placeholder still reserves the image's space after a load failure
        expect(container.querySelector('img.image-loading__placeholder')).not.toBeNull();
        expect(container.querySelector('.loading-image__preview')).toBeNull();
    });

    test('should surround the image with container div if the image is small', async () => {
        const props = {
            ...baseProps,
            handleSmallImageContainer: true,
        };

        const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);

        // Simulate loading a small image (< 48px)
        const img = screen.getByRole('img', {hidden: true}) as HTMLImageElement;
        await simulateImageLoad(img, 24, 24);

        const smallContainer = container.querySelector('.small-image__container');
        expect(smallContainer).not.toBeNull();
        expect(smallContainer?.className).
            toEqual('small-image__container cursor--pointer a11y--active small-image__container--min-width');
    });

    test('should properly set container div width for small image', async () => {
        const props = {
            ...baseProps,
            handleSmallImageContainer: true,
            dimensions: {height: 24, width: 24},
        };

        // Test with a very small image (width < MIN_IMAGE_SIZE) - no custom width style, has min-width class
        const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);
        const img = screen.getByRole('img', {hidden: true}) as HTMLImageElement;
        await simulateImageLoad(img, 24, 24);

        expect((container.querySelector('.small-image__container') as HTMLElement)?.style.width).
            toEqual('');
        expect(container.querySelector('.small-image__container')?.classList.contains('small-image__container--min-width')).
            toEqual(true);
    });

    test('should properly set container div width for wider small image', () => {
        const props = {
            ...baseProps,
            handleSmallImageContainer: true,
            dimensions: {height: 30, width: 220},
        };

        // The dimensions indicate a small image (height < 48), so isSmallImage is set at construction
        // Width 220 means container width = 222px (imageWidth + 2px border)
        const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);

        // The component sets isSmallImage based on dimensions at construction time
        // since height=30 < MIN_IMAGE_SIZE=48, it will be a small image container
        const smallContainer = container.querySelector('.small-image__container');
        expect(smallContainer).not.toBeNull();
    });

    test('should properly set img style when it is small', async () => {
        const props = {
            ...baseProps,
            handleSmallImageContainer: true,
            dimensions: {height: 24, width: 24},
        };

        renderWithContext(<SizeAwareImage {...props}/>, state);

        // Simulate loading a small image
        const img = screen.getByRole('img', {hidden: true}) as HTMLImageElement;
        await simulateImageLoad(img, 24, 24);

        expect(screen.getByRole('img')?.className).toBe(`${props.className} small-image--inside-container`);
    });

    test('should style the placeholder of a small image like the loaded image so their boxes match', () => {
        const props = {
            ...baseProps,
            handleSmallImageContainer: true,
            dimensions: {height: 40, width: 400},
        };

        const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);

        // Without this class the placeholder keeps the image border that the loaded small image removes
        const placeholder = container.querySelector('.small-image__container img.image-loading__placeholder');
        expect(placeholder).not.toBeNull();
        expect(placeholder).toHaveClass('small-image--inside-container');
    });

    test.each([
        ['the image is not small', {dimensions: {height: 200, width: 300}, handleSmallImageContainer: true}],
        ['handleSmallImageContainer is not set', {dimensions: {height: 30, width: 30}}],
    ])('should not add the small image class to the placeholder when %s', (_, overrides) => {
        const {container} = renderWithContext(<SizeAwareImage {...{...baseProps, ...overrides}}/>, state);

        const placeholder = container.querySelector('img.image-loading__placeholder');
        expect(placeholder).not.toBeNull();
        expect(placeholder).not.toHaveClass('small-image--inside-container');
    });

    test('should load download hyperlink with href set to fileURL', () => {
        const fileURL = 'https://example.com/image.png';
        const props = {
            ...baseProps,
            fileURL,
        };
        const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);
        expect(container.querySelector('.size-aware-image__download')?.getAttribute('href')).toBe(fileURL);
    });

    test('clicking the copy button calls getFilePublicLink', () => {
        const fileURL = 'https://example.com/image.png';
        const getFilePublicLink = jest.fn().mockReturnValue(Promise.resolve({data: {link: 'https://example.com/image.png'}}));
        const props = {
            ...baseProps,
            fileURL,
            getFilePublicLink,
        };

        const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);

        const copyButton = container.querySelector('.size-aware-image__copy_link')!;
        act(() => {
            copyButton.dispatchEvent(new MouseEvent('click', {bubbles: true}));
        });
        expect(getFilePublicLink).toHaveBeenCalled();
    });

    test('does not render copy button if enablePublicLink is false', () => {
        const props = {
            ...baseProps,
            enablePublicLink: false,
        };

        const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);
        expect(container.querySelector('button.size-aware-image__copy_link')).toBeNull();
    });

    describe('animated GIFs', () => {
        const autoplayOffState = {
            ...state,
            entities: {
                ...state.entities,
                preferences: {
                    myPreferences: {
                        'display_settings--autoplay_gifs_and_emojis': {
                            category: 'display_settings',
                            name: 'autoplay_gifs_and_emojis',
                            user_id: 'currentUserId',
                            value: 'false',
                        },
                    },
                },
            },
        };

        // The GIF buttons show once the image has loaded.
        function loadGif(container: HTMLElement) {
            const image = container.querySelector('img[data-gif-playing]') as HTMLImageElement;
            return simulateImageLoad(image, 300, 200);
        }

        test('should show a play button on an uploaded animated GIF when autoplay is off', async () => {
            const props = {
                ...baseProps,
                src: 'https://example.com/animated.gif',
                fileInfo: TestHelper.getFileInfoMock({extension: 'gif'}),
            };

            const {container} = renderWithContext(<SizeAwareImage {...props}/>, autoplayOffState);
            await loadGif(container);

            expect(screen.getByRole('button', {name: 'Play GIF'})).toBeVisible();
        });

        test('should show a pause button on an uploaded animated GIF when autoplay is on', async () => {
            const props = {
                ...baseProps,
                src: 'https://example.com/animated.gif',
                fileInfo: TestHelper.getFileInfoMock({extension: 'gif'}),
            };

            const {container} = renderWithContext(<SizeAwareImage {...props}/>, state);
            await loadGif(container);

            expect(screen.getByRole('button', {name: 'Pause GIF'})).toBeInTheDocument();
        });

        test('should show a play button on a linked GIF when autoplay is off', async () => {
            const props = {
                ...baseProps,
                src: 'https://media.giphy.com/media/abc/giphy.gif?cid=123',
                fileInfo: undefined,
                dimensions: {height: 200, width: 300, format: 'gif'},
            };

            const {container} = renderWithContext(<SizeAwareImage {...props}/>, autoplayOffState);
            await loadGif(container);

            expect(screen.getByRole('button', {name: 'Play GIF'})).toBeVisible();
        });

        test('should show a play button on a GIF that comes through the image proxy', async () => {
            const props = {
                ...baseProps,
                src: '/api/v4/image?url=' + encodeURIComponent('https://example.com/animated.gif'),
                fileInfo: undefined,
                dimensions: undefined,
            };

            const {container} = renderWithContext(<SizeAwareImage {...props}/>, autoplayOffState);
            await loadGif(container);

            expect(screen.getByRole('button', {name: 'Play GIF'})).toBeVisible();
        });

        test('should not show GIF buttons on other images', () => {
            renderWithContext(<SizeAwareImage {...baseProps}/>, autoplayOffState);

            expect(screen.queryByRole('button', {name: 'Play GIF', hidden: true})).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Pause GIF', hidden: true})).not.toBeInTheDocument();
        });
    });
});

describe('isGifUrl', () => {
    test.each([
        ['https://example.com/animated.gif', true],
        ['https://media.giphy.com/media/abc/giphy.GIF?cid=123#top', true],
        ['/api/v4/image?url=' + encodeURIComponent('https://example.com/animated.gif'), true],
        ['/api/v4/image?url=' + encodeURIComponent('https://example.com/photo.png'), false],
        ['https://example.com/photo.png', false],
        ['https://example.com/gif', false],
        ['https://example.com/animated.gif?url=landing.png', true],
        ['https://example.com/page?url=' + encodeURIComponent('https://example.com/animated.gif'), false],
    ])('%s', (src, expected) => {
        expect(isGifUrl(src)).toBe(expected);
    });

    test('should unwrap a deeply nested image proxy URL only once', () => {
        const nested = '/api/v4/image?url='.repeat(20000) + 'https://example.com/animated.gif';

        expect(isGifUrl(nested)).toBe(false);
    });
});
