// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// What a calling plugin's row shows, read from the elements it registered: its button and its dropdownButton.
export type PluginRow = {

    // The plugin's icon element, still in its markup: the row shows a copy. Null when it drew none.
    icon: Element | null;
    label: string;
    secondaryLabel?: string;
    disabled: boolean;
};

type Markup = {
    icon: Element | null;
    labels: string[];
    disabled: boolean;
};

// An svg, an image, or a Compass icon, whose glyph comes from its icon-* class.
const ICON = 'svg, img, i[class*="icon-"]';

// Nothing anyone sees: hidden elements and the contents of styles and scripts.
const NOT_SHOWN = '[hidden], style, script';

// Text hidden from screen readers, such as a decorative glyph, isn't a label. An icon hidden from them still counts:
// decorative icons usually are.
const NOT_READ_ALOUD = '[aria-hidden="true"]';

const DISABLED = ':disabled, [aria-disabled="true"], .disabled';

const MAX_LABELS = 2;

/**
 * readPluginRow reads a calling plugin's row from its two registered elements, rendered into `button` and `dropdown`:
 * the first icon in the button, else in the dropdown button, and the labels from the dropdown button, else from the
 * button. Returns undefined when neither has a label, since the row would have nothing to say.
 */
export function readPluginRow(button: HTMLElement, dropdown: HTMLElement): PluginRow | undefined {
    const fromButton = readMarkup(button);
    const fromDropdown = readMarkup(dropdown);
    const labelSource = fromDropdown.labels.length ? fromDropdown : fromButton;
    const [label, secondaryLabel] = labelSource.labels;
    if (!label) {
        return undefined;
    }

    return {
        icon: fromButton.icon ?? fromDropdown.icon,
        label,
        secondaryLabel,
        disabled: labelSource.disabled,
    };
}

// readMarkup walks one element's markup once, for its first icon and its first visible texts.
function readMarkup(host: HTMLElement): Markup {
    let icon: Element | null = null;
    const labels: string[] = [];
    const walker = document.createTreeWalker(host, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT, {
        acceptNode(node) {
            if (node instanceof Element) {
                if (node.matches(NOT_SHOWN)) {
                    return NodeFilter.FILTER_REJECT;
                }

                // An icon's own text, such as an svg's <title>, isn't a label.
                if (node.matches(ICON)) {
                    icon ??= node;
                    return NodeFilter.FILTER_REJECT;
                }
                return NodeFilter.FILTER_SKIP;
            }
            const readAloud = !node.parentElement?.closest(NOT_READ_ALOUD);
            return readAloud && node.textContent?.trim() ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_SKIP;
        },
    });

    // Every node is visited, since the icon can come after the labels.
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        const text = node.textContent!.trim().replace(/\s+/g, ' ');
        if (labels.length < MAX_LABELS && !labels.includes(text)) {
            labels.push(text);
        }
    }

    // An icon-only control names itself for screen readers instead.
    if (!labels.length) {
        const named = host.querySelector('[aria-label], [title]');
        const name = (named?.getAttribute('aria-label') || named?.getAttribute('title'))?.trim();
        if (name) {
            labels.push(name);
        }
    }

    return {icon, labels, disabled: Boolean(host.firstElementChild?.matches(DISABLED))};
}
