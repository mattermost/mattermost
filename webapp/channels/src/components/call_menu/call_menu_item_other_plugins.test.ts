// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {getCallsMenuItemOtherPlugins} from './call_menu_item_other_plugins';

// host is a detached element holding the markup, as the row renders a plugin's element into one.
const host = (html = '') => {
    const element = document.createElement('div');
    element.innerHTML = html;
    return element;
};

// The markup of the calling plugins known to register a call button, as they render it.
const meetButton = `
    <button class="channel-header__icon style--none" aria-label="Start Google Meet">
        <span class="icon"><svg viewBox="0 0 24 24"><path d="M17 10.5"/></svg></span>
    </button>`;
const meetDropdownButton = `
    <button class="style--none call-button-dropdown">
        <span class="icon"><svg width="18" height="18"><path d="M17 10.5"/></svg></span>
        <div>
            <span class="call-button-label">Start Google Meet</span>
            <span class="call-button-dropdown-sublabel">In this channel</span>
        </div>
    </button>`;
const webrtcButton = `
    <button type="button" class="wrtc-header-btn" aria-label="Start a video call">
        <svg class="wrtc-icon" width="16" height="16"><path d="M17 10.5"/></svg>
        Video call
    </button>`;
const webrtcDropdownButton = `
    <span class="wrtc-dropdown-item">
        <svg class="wrtc-icon" width="16" height="16"><path d="M17 10.5"/></svg>
        Peer-to-peer video call
    </span>`;

describe('getCallsMenuItemOtherPlugins', () => {
    test('reads Google Meet: the icon from its button, and the label and secondary label from its dropdown button', () => {
        const row = getCallsMenuItemOtherPlugins(host(meetButton), host(meetDropdownButton));

        expect(row?.icon?.tagName).toBe('svg');
        expect(row?.icon?.closest('.channel-header__icon')).not.toBeNull();
        expect(row?.label).toBe('Start Google Meet');
        expect(row?.secondaryLabel).toBe('In this channel');
        expect(row?.disabled).toBe(false);
    });

    test('reads the peer-to-peer video plugin: its text sits beside the icon, with no secondary label', () => {
        const row = getCallsMenuItemOtherPlugins(host(webrtcButton), host(webrtcDropdownButton));

        expect(row?.icon?.classList.contains('wrtc-icon')).toBe(true);
        expect(row?.icon?.closest('.wrtc-header-btn')).not.toBeNull();
        expect(row?.label).toBe('Peer-to-peer video call');
        expect(row?.secondaryLabel).toBeUndefined();
    });

    test('takes the icon from the dropdown button when the button has none', () => {
        const row = getCallsMenuItemOtherPlugins(host('<button>Call</button>'), host('<span><i class="icon icon-phone"></i>Start call</span>'));

        expect(row?.icon?.className).toBe('icon icon-phone');
    });

    test('takes an image as the icon', () => {
        const row = getCallsMenuItemOtherPlugins(host('<button><img src="logo.png" alt="">Meet</button>'), host());

        expect(row?.icon?.tagName).toBe('IMG');
    });

    test('takes an icon hidden from screen readers, as decorative icons usually are, alone or in a hidden wrapper', () => {
        const ownIcon = getCallsMenuItemOtherPlugins(host('<button><svg class="wrtc-icon" aria-hidden="true"></svg>Video call</button>'), host());
        const wrapped = getCallsMenuItemOtherPlugins(host('<button><span aria-hidden="true"><i class="icon icon-video"></i></span>Video call</button>'), host());

        expect(ownIcon?.icon?.classList.contains('wrtc-icon')).toBe(true);
        expect(wrapped?.icon?.className).toBe('icon icon-video');
        expect(wrapped?.label).toBe('Video call');
    });

    test('skips an icon inside an element hidden from everyone', () => {
        expect(getCallsMenuItemOtherPlugins(host('<button><span hidden><svg></svg></span>Video call</button>'), host())?.icon).toBeNull();
    });

    test('has no icon when neither element has one, so the row falls back to its own', () => {
        const row = getCallsMenuItemOtherPlugins(host('<button>Call</button>'), host('<span>Start a meeting</span>'));

        expect(row?.icon).toBeNull();
        expect(row?.label).toBe('Start a meeting');
    });

    test('takes the labels from the button when the dropdown button has none', () => {
        const row = getCallsMenuItemOtherPlugins(host(webrtcButton), host());

        expect(row?.label).toBe('Video call');
    });

    test('names an icon-only control by its aria-label, then its title', () => {
        expect(getCallsMenuItemOtherPlugins(host(meetButton), host())?.label).toBe('Start Google Meet');
        expect(getCallsMenuItemOtherPlugins(host('<button title="Start a huddle"><svg></svg></button>'), host())?.label).toBe('Start a huddle');
    });

    test('prefers the dropdown button\'s aria-label to the button\'s text, since it is read first', () => {
        const row = getCallsMenuItemOtherPlugins(host('<button>Call</button>'), host('<button aria-label="Start a huddle"><svg></svg></button>'));

        expect(row?.label).toBe('Start a huddle');
    });

    test('skips text inside an icon, hidden text and styles, and collapses whitespace', () => {
        const row = getCallsMenuItemOtherPlugins(host(), host(`
            <span>
                <svg><title>Video</title></svg>
                <style>.x { color: red; }</style>
                <span aria-hidden="true">●</span>
                <span hidden>Beta</span>
                <span>Start
                    a   meeting</span>
            </span>`));

        expect(row?.label).toBe('Start a meeting');
        expect(row?.secondaryLabel).toBeUndefined();
    });

    test('keeps only the first two texts, and drops a repeated one', () => {
        const row = getCallsMenuItemOtherPlugins(host(), host('<span><b>Zoom</b><b>Zoom</b><i>Meeting</i><i>Beta</i></span>'));

        expect(row?.label).toBe('Zoom');
        expect(row?.secondaryLabel).toBe('Meeting');
    });

    test('finds an icon that comes after the text', () => {
        const row = getCallsMenuItemOtherPlugins(host(), host('<span><span>Start</span><span>a meeting</span><span>now</span><svg></svg></span>'));

        expect(row?.icon?.tagName).toBe('svg');
    });

    test.each([
        ['disabled', '<button disabled>Start a meeting</button>'],
        ['aria-disabled', '<span aria-disabled="true">Start a meeting</span>'],
        ['a disabled class', '<button class="style--none call-button-dropdown disabled">Start a meeting</button>'],
    ])('is disabled when the element the labels come from is marked %s', (_label, html) => {
        expect(getCallsMenuItemOtherPlugins(host(), host(html))?.disabled).toBe(true);
    });

    test('is not disabled by a disabled control inside the element', () => {
        expect(getCallsMenuItemOtherPlugins(host(), host('<span>Start a meeting<button disabled>More</button></span>'))?.disabled).toBe(false);
    });

    test('returns no row when neither element has a label', () => {
        expect(getCallsMenuItemOtherPlugins(host('<button><svg></svg></button>'), host())).toBeUndefined();
        expect(getCallsMenuItemOtherPlugins(host(), host())).toBeUndefined();
    });
});
