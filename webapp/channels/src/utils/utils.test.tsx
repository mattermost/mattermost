// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type React from 'react';

import {joinChannel} from 'mattermost-redux/actions/channels';
import {Preferences} from 'mattermost-redux/constants';

import store from 'stores/redux_store';

import {getHistory} from 'utils/browser_history';
import {handleChannelJoinFailure} from 'utils/channel_utils';

import Constants, {FileTypes} from './constants';
import {applyTheme, copyToClipboard, getAdminConsoleBg, getAdminSidebarColors, getDatePickerLocalesForDateFns, getFileType, getSuggestionBoxAlgn, handleFormattedTextClick, makeIsEligibleForClick} from './utils';

jest.mock('mattermost-redux/actions/channels', () => ({
    ...jest.requireActual('mattermost-redux/actions/channels'),
    getChannelMember: jest.fn(() => ({type: 'MOCK_GET_CHANNEL_MEMBER', error: {}})),
    joinChannel: jest.fn(() => ({type: 'MOCK_JOIN_CHANNEL', data: {}})),
}));

jest.mock('utils/channel_utils', () => ({
    joinPrivateChannelPrompt: jest.fn(() => ({type: 'MOCK_JOIN_PRIVATE_CHANNEL_PROMPT', data: {join: true}})),
    handleChannelJoinFailure: jest.fn(() => ({type: 'MOCK_HANDLE_CHANNEL_JOIN_FAILURE'})),
}));

describe('Utils.getFileType', () => {
    test('should identify image files by extension', () => {
        expect(getFileType('jpg')).toBe(FileTypes.IMAGE);
        expect(getFileType('png')).toBe(FileTypes.IMAGE);
        expect(getFileType('gif')).toBe(FileTypes.IMAGE);
        expect(getFileType('bmp')).toBe(FileTypes.IMAGE);
        expect(getFileType('tiff')).toBe(FileTypes.IMAGE);
    });

    test('should identify image files from URLs with extensions', () => {
        expect(getFileType('https://example.com/image.jpg')).toBe(FileTypes.IMAGE);
        expect(getFileType('https://example.com/path/to/image.png')).toBe(FileTypes.IMAGE);
        expect(getFileType('https://example.com/image.gif?query=param')).toBe(FileTypes.IMAGE);
        expect(getFileType('http://example.com/image.bmp#fragment')).toBe(FileTypes.IMAGE);
    });

    test('should identify image files from URLs without extensions', () => {
        // Test URLs with /api/v4/image and ?url= parameter
        expect(getFileType('/api/v4/image?url=https://example.com/image-without-extension')).toBe(FileTypes.IMAGE);
        expect(getFileType('https://mattermost.com/api/v4/image?url=https://example.com/another-image')).toBe(FileTypes.IMAGE);

        // Test URLs with /api/v4/image and &url= parameter (in case it's not the first parameter)
        expect(getFileType('/api/v4/image?param=value&url=https://example.com/image')).toBe(FileTypes.IMAGE);
        expect(getFileType('https://mattermost.com/api/v4/image?param=value&url=https://example.com/image')).toBe(FileTypes.IMAGE);
    });

    test('should identify image files from proxied URLs', () => {
        expect(getFileType('/api/v4/image?url=https://example.com/image.jpg')).toBe(FileTypes.IMAGE);
        expect(getFileType('https://mattermost.com/api/v4/image?url=https://example.com/image.png')).toBe(FileTypes.IMAGE);
    });

    test('should handle invalid image URLs gracefully', () => {
        // These are not valid URLs but should still be processed correctly
        expect(getFileType('path/to/image.jpg')).toBe(FileTypes.IMAGE);
        expect(getFileType('image.png')).toBe(FileTypes.IMAGE);
        expect(getFileType('PHOTO.PNG')).toBe(FileTypes.IMAGE);
    });

    test('should identify other file types correctly', () => {
        expect(getFileType('doc')).toBe(FileTypes.WORD);
        expect(getFileType('pdf')).toBe(FileTypes.PDF);
        expect(getFileType('mp3')).toBe(FileTypes.AUDIO);
        expect(getFileType('mp4')).toBe(FileTypes.VIDEO);
        expect(getFileType('js')).toBe(FileTypes.CODE);
        expect(getFileType('txt')).toBe(FileTypes.TEXT);
    });

    test('should only treat proxy image URLs with a url parameter as images', () => {
        expect(getFileType('/api/v4/image')).toBe(FileTypes.OTHER);
        expect(getFileType('/api/v4/image?url=')).toBe(FileTypes.IMAGE);
        expect(getFileType('/api/v4/image?param=value')).toBe(FileTypes.OTHER);
    });

    test('should not treat path-like filenames with query strings or hashes as direct extensions', () => {
        expect(getFileType('path/to/image.jpg?x=1')).toBe(FileTypes.OTHER);
        expect(getFileType('path/to/image.jpg#fragment')).toBe(FileTypes.OTHER);
    });

    test('should not classify PSD files as images (MM-67077)', () => {
        // PSD preview support was removed due to memory vulnerability in oov/psd package
        expect(getFileType('psd')).toBe(FileTypes.OTHER);
    });

    test('should handle null or undefined input', () => {
        expect(getFileType(null as any)).toBe(FileTypes.OTHER);
        expect(getFileType(undefined as any)).toBe(FileTypes.OTHER);
        expect(getFileType('')).toBe(FileTypes.OTHER);
    });
});

describe('Utils.getSuggestionBoxAlgn', () => {
    const originalCreateRange = document.createRange;
    const originalGetSelection = document.getSelection;
    const originalGetComputedStyle = window.getComputedStyle;
    const originalInnerWidth = window.innerWidth;
    const originalInnerHeight = window.innerHeight;

    beforeEach(() => {
        document.body.innerHTML = '';
        document.documentElement.scrollLeft = 0;
        document.documentElement.scrollTop = 0;

        document.createRange = jest.fn(() => ({
            setStart: jest.fn(),
            setEnd: jest.fn(),
            getClientRects: jest.fn(() => [{left: 200, top: 40}]),
        })) as unknown as typeof document.createRange;

        document.getSelection = jest.fn(() => ({
            removeAllRanges: jest.fn(),
            addRange: jest.fn(),
        })) as unknown as typeof document.getSelection;
    });

    afterEach(() => {
        document.body.innerHTML = '';
        document.createRange = originalCreateRange;
        document.getSelection = originalGetSelection;
        window.getComputedStyle = originalGetComputedStyle;
        Object.defineProperty(window, 'innerWidth', {configurable: true, value: originalInnerWidth});
        Object.defineProperty(window, 'innerHeight', {configurable: true, value: originalInnerHeight});
    });

    test('returns zero offsets for invalid input', () => {
        expect(getSuggestionBoxAlgn(null as any)).toEqual({
            pixelsToMoveX: 0,
            pixelsToMoveY: 0,
        });
    });

    function createTextArea(clippingAncestorRight?: number) {
        const clippingAncestor = document.createElement('div');
        clippingAncestor.style.overflow = 'hidden';
        clippingAncestor.style.overflowX = 'hidden';
        clippingAncestor.style.overflowY = 'hidden';
        clippingAncestor.getBoundingClientRect = jest.fn(() => ({
            width: 385,
            right: clippingAncestorRight ?? 654,
        })) as unknown as typeof clippingAncestor.getBoundingClientRect;

        const container = document.createElement('div');
        container.getBoundingClientRect = jest.fn(() => ({
            width: 600,
            right: 900,
        })) as unknown as typeof container.getBoundingClientRect;

        const textArea = document.createElement('textarea');
        textArea.value = 'hello @';
        textArea.selectionStart = textArea.value.length;
        textArea.selectionEnd = textArea.value.length;
        textArea.style.lineHeight = '20px';
        textArea.getBoundingClientRect = jest.fn(() => ({
            left: 295,
            top: 100,
            width: 333,
            right: 628,
        })) as unknown as typeof textArea.getBoundingClientRect;

        Object.defineProperty(textArea, 'offsetWidth', {
            configurable: true,
            value: 333,
        });

        clippingAncestor.appendChild(container);
        container.appendChild(textArea);
        document.body.appendChild(clippingAncestor);

        return {textArea, clippingAncestor};
    }

    function mockComputedStyle(overrides = new Map<Element, Partial<CSSStyleDeclaration>>()) {
        window.getComputedStyle = jest.fn((element: Element) => ({
            lineHeight: '20px',
            overflow: 'visible',
            overflowX: 'visible',
            overflowY: 'visible',
            ...overrides.get(element),
        } as CSSStyleDeclaration)) as typeof window.getComputedStyle;
    }

    test('keeps the suggestion list inside the nearest clipping container', () => {
        Object.defineProperty(window, 'innerWidth', {configurable: true, value: 900});
        Object.defineProperty(window, 'innerHeight', {configurable: true, value: 900});

        const {textArea, clippingAncestor} = createTextArea(654);
        mockComputedStyle(new Map([[clippingAncestor, {
            overflow: 'hidden',
            overflowX: 'hidden',
            overflowY: 'hidden',
        }]]));

        expect(getSuggestionBoxAlgn(textArea)).toMatchObject({
            pixelsToMoveX: 0,
            pixelsToMoveY: 40,
        });
    });

    test('treats an equal-width clipping ancestor as a valid horizontal boundary', () => {
        Object.defineProperty(window, 'innerWidth', {configurable: true, value: 900});
        Object.defineProperty(window, 'innerHeight', {configurable: true, value: 900});

        const {textArea, clippingAncestor} = createTextArea(654);
        clippingAncestor.getBoundingClientRect = jest.fn(() => ({
            width: 333,
            right: 654,
        })) as unknown as typeof clippingAncestor.getBoundingClientRect;

        mockComputedStyle(new Map([[clippingAncestor, {
            overflow: 'hidden',
            overflowX: 'hidden',
            overflowY: 'hidden',
        }]]));

        expect(getSuggestionBoxAlgn(textArea)).toMatchObject({
            pixelsToMoveX: 0,
            pixelsToMoveY: 40,
        });
    });

    test('skips narrow clipping ancestors and uses the next valid boundary', () => {
        Object.defineProperty(window, 'innerWidth', {configurable: true, value: 900});
        Object.defineProperty(window, 'innerHeight', {configurable: true, value: 900});

        const outerAncestor = document.createElement('div');
        outerAncestor.getBoundingClientRect = jest.fn(() => ({
            width: 900,
            right: 900,
        })) as unknown as typeof outerAncestor.getBoundingClientRect;

        const innerAncestor = document.createElement('div');
        innerAncestor.getBoundingClientRect = jest.fn(() => ({
            width: 320,
            right: 620,
        })) as unknown as typeof innerAncestor.getBoundingClientRect;

        const textArea = document.createElement('textarea');
        textArea.value = 'hello @';
        textArea.selectionStart = textArea.value.length;
        textArea.selectionEnd = textArea.value.length;
        textArea.style.lineHeight = '20px';
        textArea.getBoundingClientRect = jest.fn(() => ({
            left: 295,
            top: 100,
            width: 333,
            right: 628,
        })) as unknown as typeof textArea.getBoundingClientRect;

        Object.defineProperty(textArea, 'offsetWidth', {
            configurable: true,
            value: 333,
        });

        outerAncestor.appendChild(innerAncestor);
        innerAncestor.appendChild(textArea);
        document.body.appendChild(outerAncestor);

        mockComputedStyle(new Map([
            [innerAncestor, {
                overflow: 'hidden',
                overflowX: 'hidden',
                overflowY: 'hidden',
            }],
            [outerAncestor, {
                overflow: 'hidden',
                overflowX: 'hidden',
                overflowY: 'hidden',
            }],
        ]));

        expect(getSuggestionBoxAlgn(textArea)).toMatchObject({
            pixelsToMoveX: 200,
            pixelsToMoveY: 40,
        });
    });

    test('treats overflowX clipping as a horizontal boundary even when overflow remains visible', () => {
        Object.defineProperty(window, 'innerWidth', {configurable: true, value: 900});
        Object.defineProperty(window, 'innerHeight', {configurable: true, value: 900});

        const {textArea, clippingAncestor} = createTextArea(654);
        mockComputedStyle(new Map([[clippingAncestor, {
            overflow: 'visible',
            overflowX: 'hidden',
            overflowY: 'visible',
        }]]));

        expect(getSuggestionBoxAlgn(textArea)).toMatchObject({
            pixelsToMoveX: 0,
            pixelsToMoveY: 40,
        });
    });

    test('uses the viewport width when no clipping ancestor constrains the textbox', () => {
        Object.defineProperty(window, 'innerWidth', {configurable: true, value: 900});
        Object.defineProperty(window, 'innerHeight', {configurable: true, value: 900});

        const textArea = document.createElement('textarea');
        textArea.value = 'hello @';
        textArea.selectionStart = textArea.value.length;
        textArea.selectionEnd = textArea.value.length;
        textArea.style.lineHeight = '20px';
        textArea.getBoundingClientRect = jest.fn(() => ({
            left: 295,
            top: 100,
            width: 333,
            right: 628,
        })) as unknown as typeof textArea.getBoundingClientRect;

        Object.defineProperty(textArea, 'offsetWidth', {
            configurable: true,
            value: 333,
        });

        document.body.appendChild(textArea);
        mockComputedStyle();

        expect(getSuggestionBoxAlgn(textArea)).toMatchObject({
            pixelsToMoveX: 200,
            pixelsToMoveY: 40,
        });
    });

    test('aligns with the textbox when requested', () => {
        Object.defineProperty(window, 'innerWidth', {configurable: true, value: 900});
        Object.defineProperty(window, 'innerHeight', {configurable: true, value: 900});

        const {textArea} = createTextArea(900);
        mockComputedStyle();

        expect(getSuggestionBoxAlgn(textArea, 39, true)).toMatchObject({
            pixelsToMoveX: 0,
            pixelsToMoveY: 40,
            lineHeight: 20,
            placementShift: false,
        });
    });

    test('applies trigger offset and placement shift when the viewport is short', () => {
        Object.defineProperty(window, 'innerWidth', {configurable: true, value: 900});
        Object.defineProperty(window, 'innerHeight', {configurable: true, value: 120});

        const textArea = document.createElement('textarea');
        textArea.value = 'hello ~';
        textArea.selectionStart = textArea.value.length;
        textArea.selectionEnd = textArea.value.length;
        textArea.style.lineHeight = '24px';
        textArea.getBoundingClientRect = jest.fn(() => ({
            left: 295,
            top: 100,
            width: 333,
            right: 628,
        })) as unknown as typeof textArea.getBoundingClientRect;

        Object.defineProperty(textArea, 'offsetWidth', {
            configurable: true,
            value: 333,
        });

        document.body.appendChild(textArea);
        mockComputedStyle(new Map([[textArea, {lineHeight: '24px'}]]));

        expect(getSuggestionBoxAlgn(textArea, 39)).toMatchObject({
            pixelsToMoveX: 161,
            pixelsToMoveY: 40,
            lineHeight: 24,
            placementShift: true,
        });
    });
});

describe('Utils.makeIsEligibleForClick', () => {
    const isEligibleForClick = makeIsEligibleForClick('.select-suggestion-container, .post-attachment-dropdown, .mm-blocks-select');

    test('returns false when clicking inside an autocomplete selector container', () => {
        const post = document.createElement('div');
        const select = document.createElement('div');
        const inputWrapper = document.createElement('div');
        const input = document.createElement('input');

        select.className = 'select-suggestion-container';
        post.appendChild(select);
        select.appendChild(inputWrapper);
        inputWrapper.appendChild(input);
        document.body.appendChild(post);

        const event = {
            currentTarget: post,
            target: inputWrapper,
        } as unknown as React.MouseEvent;

        expect(isEligibleForClick(event)).toBe(false);

        document.body.removeChild(post);
    });
});

describe('Utils.applyTheme code theme', () => {
    const githubTheme = {...Preferences.THEMES.denim, codeTheme: 'github'};
    const monokaiTheme = {...Preferences.THEMES.denim, codeTheme: 'monokai'};
    const originalXMLHttpRequest = window.XMLHttpRequest;

    let code: HTMLElement;
    let requests: Array<{url: string; status: number; onload: (() => void) | null; onerror: (() => void) | null}>;

    // updateCodeTheme swaps in a new <link> for each stylesheet it applies, so look it up each time
    const link = () => document.querySelector<HTMLLinkElement>('link.code_theme')!;

    // Code blocks show again only once the swapped-in stylesheet has loaded
    const loadStylesheet = () => link().dispatchEvent(new Event('load'));

    beforeEach(() => {
        // Jest maps every CSS import to the same object, so give each code theme its own URL
        const codeThemes = Constants.THEME_ELEMENTS.find((element) => element.id === 'codeTheme')!.themes!;
        for (const codeTheme of codeThemes) {
            jest.replaceProperty(codeTheme, 'cssURL', `/static/${codeTheme.id}.css`);
        }

        const placeholder = document.createElement('link');
        placeholder.className = 'code_theme';
        document.head.appendChild(placeholder);

        code = document.createElement('code');
        code.className = 'hljs';
        document.body.appendChild(code);

        requests = [];
        window.XMLHttpRequest = class {
            url = '';
            status = 200;
            onload: (() => void) | null = null;
            onerror: (() => void) | null = null;

            open(method: string, url: string) {
                this.url = url;
            }

            send() {
                requests.push(this);
            }
        } as unknown as typeof XMLHttpRequest;
    });

    afterEach(() => {
        window.XMLHttpRequest = originalXMLHttpRequest;
        link().remove();
        code.remove();
        jest.restoreAllMocks();
    });

    test('should keep the latest code theme when an earlier request finishes last', () => {
        applyTheme(githubTheme);
        applyTheme(monokaiTheme);

        requests[1].onload!();
        loadStylesheet();
        requests[0].onload!();

        expect(link().getAttribute('href')).toBe('/static/monokai.css');
        expect(code).toBeVisible();
    });

    test('should not request the code theme that is already applied', () => {
        applyTheme(monokaiTheme);
        requests[0].onload!();
        loadStylesheet();

        applyTheme(monokaiTheme);

        expect(requests).toHaveLength(1);
        expect(code).toBeVisible();
    });

    test('should keep the applied code theme when switching back to it while another one is loading', () => {
        applyTheme(monokaiTheme);
        requests[0].onload!();
        loadStylesheet();

        applyTheme(githubTheme);
        applyTheme(monokaiTheme);
        requests[1].onload!();

        expect(link().getAttribute('href')).toBe('/static/monokai.css');

        requests[2].onload!();
        loadStylesheet();

        expect(link().getAttribute('href')).toBe('/static/monokai.css');
        expect(code).toBeVisible();
    });

    test('should show code blocks again when the latest code theme request fails', () => {
        applyTheme(githubTheme);
        applyTheme(monokaiTheme);

        requests[1].onerror!();
        requests[0].onload!();

        expect(link().getAttribute('href')).toBeNull();
        expect(code).toBeVisible();
    });

    test('should ignore a failed older request for the same code theme', () => {
        applyTheme(githubTheme);
        requests[0].onload!();
        loadStylesheet();

        applyTheme(monokaiTheme);
        applyTheme(githubTheme);
        applyTheme(monokaiTheme);

        requests[1].onerror!();
        expect(code).not.toBeVisible();

        requests[3].onload!();
        loadStylesheet();

        expect(link().getAttribute('href')).toBe('/static/monokai.css');
        expect(code).toBeVisible();
    });

    test('should ignore a failed request for an older code theme', () => {
        applyTheme(githubTheme);
        applyTheme(monokaiTheme);

        requests[0].onerror!();
        expect(code).not.toBeVisible();

        requests[1].onload!();
        loadStylesheet();

        expect(link().getAttribute('href')).toBe('/static/monokai.css');
        expect(code).toBeVisible();
    });
});

describe('Utils.getAdminSidebarColors', () => {
    it('darkens the text colour of light themes', () => {
        expect(getAdminSidebarColors(Preferences.THEMES.denim)).toEqual({bg: '#1f2128', text: '#ffffff', activeBorder: '#608ae4'});
    });

    it('stays just off the background of dark themes', () => {
        expect(getAdminSidebarColors(Preferences.THEMES.onyx)).toEqual({bg: '#1d1f23', text: '#e3e4e8', activeBorder: '#80a3ee'});
    });

    it('ignores the theme\'s own sidebar colours', () => {
        const theme = {...Preferences.THEMES.denim, sidebarBg: '#ff8800', sidebarText: '#000000'};
        expect(getAdminSidebarColors(theme)).toEqual(getAdminSidebarColors(Preferences.THEMES.denim));
    });
});

describe('Utils.getAdminConsoleBg', () => {
    it('is a shade off the background of light themes', () => {
        expect(getAdminConsoleBg(Preferences.THEMES.denim)).toBe('#f3f3f4');
    });

    it('is darker than the panels in dark themes', () => {
        expect(getAdminConsoleBg(Preferences.THEMES.onyx)).toBe('#15161a');
    });
});

describe('Utils.copyToClipboard', () => {
    const execCommand = document.execCommand;

    function setClipboard(value: unknown) {
        Object.defineProperty(navigator, 'clipboard', {configurable: true, value});
    }

    afterEach(() => {
        setClipboard(undefined);
        document.execCommand = execCommand;
    });

    test('resolves once the Clipboard API has written the text', async () => {
        const writeText = jest.fn().mockResolvedValue(undefined);
        setClipboard({writeText});

        await expect(copyToClipboard('text')).resolves.toBeUndefined();
        expect(writeText).toHaveBeenCalledWith('text');
    });

    test('rejects when the Clipboard API refuses the write', async () => {
        setClipboard({writeText: jest.fn().mockRejectedValue(new Error('denied'))});

        await expect(copyToClipboard('text')).rejects.toThrow('denied');
    });

    test('falls back to copying from a temporary text area without the Clipboard API', async () => {
        let copiedValue;
        document.execCommand = jest.fn(() => {
            copiedValue = document.querySelector('textarea')?.value;
            return true;
        });

        await expect(copyToClipboard('text')).resolves.toBeUndefined();
        expect(document.execCommand).toHaveBeenCalledWith('copy');
        expect(copiedValue).toBe('text');
        expect(document.querySelector('textarea')).toBeNull();
    });

    test('rejects when the fallback copy does not succeed', async () => {
        document.execCommand = jest.fn().mockReturnValue(false);

        await expect(copyToClipboard('text')).rejects.toThrow();
        expect(document.querySelector('textarea')).toBeNull();
    });

    test('rejects when the fallback copy throws', async () => {
        document.execCommand = jest.fn(() => {
            throw new Error('not allowed');
        });

        await expect(copyToClipboard('text')).rejects.toThrow('not allowed');
        expect(document.querySelector('textarea')).toBeNull();
    });
});

describe('Utils.getDatePickerLocalesForDateFns', () => {
    test.each([
        ['zh-CN', 'zh-CN'],
        ['pt-BR', 'pt-BR'],
        ['pt-PT', 'pt'],
        ['nb-NO', 'nb'],
        ['de', 'de'],
    ])('loads date-fns locale data for %s from %s', (locale, code) => {
        expect(getDatePickerLocalesForDateFns(locale, {})[locale]?.code).toBe(code);
    });

    test('loads nothing for English or a locale date-fns lacks', () => {
        expect(getDatePickerLocalesForDateFns('en', {})).toEqual({});
        expect(getDatePickerLocalesForDateFns('xx', {})).toEqual({});
    });
});

describe('Utils.handleFormattedTextClick on a link to a private channel the user is not in', () => {
    const team = {id: 'team_id1', name: 'team1', delete_at: 0};
    const privateChannel = {id: 'channel_id1', name: 'engineering-only', display_name: 'Engineering Only', team_id: 'team_id1', type: 'P', delete_at: 0};
    const link = '/team1/channels/engineering-only';
    const state = {
        entities: {
            channels: {
                channels: {channel_id1: privateChannel},
                channelsInTeam: {team_id1: new Set(['channel_id1'])},
                myMembers: {},
            },
            teams: {currentTeamId: 'team_id1', teams: {team_id1: team}, myMembers: {team_id1: {team_id: 'team_id1'}}},
            users: {currentUserId: 'current_user_id', profiles: {current_user_id: {id: 'current_user_id', locale: 'en'}}},
            general: {config: {}, license: {}},
            preferences: {myPreferences: {}},
        },
    };

    function makeLinkClick() {
        return {
            target: {getAttributeNode: (name: string) => (name === 'data-link' ? {value: link} : null)},
            preventDefault: jest.fn(),
            stopPropagation: jest.fn(),
        } as unknown as React.UIEvent;
    }

    beforeEach(() => {
        jest.spyOn(store, 'getState').mockReturnValue(state as any);
        jest.spyOn(store, 'dispatch').mockImplementation(((action: unknown) => action) as any);
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('opens the link after a successful join', async () => {
        await handleFormattedTextClick(makeLinkClick());

        expect(joinChannel).toHaveBeenCalledWith('current_user_id', 'team_id1', 'channel_id1', 'engineering-only');
        expect(handleChannelJoinFailure).not.toHaveBeenCalled();
        expect(getHistory().push).toHaveBeenCalledWith(link);
    });

    test('stops and hands the error to handleChannelJoinFailure when the join fails', async () => {
        const error = {server_error_id: 'api.channel.add_user.to.channel.rejected', status_code: 403};
        jest.mocked(joinChannel).mockReturnValueOnce({type: 'MOCK_JOIN_CHANNEL', error} as any);

        await handleFormattedTextClick(makeLinkClick());

        expect(handleChannelJoinFailure).toHaveBeenCalledWith(team, error, {redirectOnReject: false});
        expect(getHistory().push).not.toHaveBeenCalled();
    });
});
