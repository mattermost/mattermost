// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type React from 'react';

import {getContrastingSimpleColor} from 'mattermost-redux/utils/theme_utils';

import {resolveOptionChipColors} from 'utils/property_option_colors';
import type {OptionChipColors} from 'utils/property_option_colors';
import type {OptionChip} from 'utils/property_options';

// Six digits only: getContrastingSimpleColor reads exactly six, and a
// 6-character non-hex string would parse to NaN channels (see AttributeChip).
const HEX_COLOR_PATTERN = /^#?[0-9a-fA-F]{6}$/;

/**
 * The colours for a post attribute option chip, or undefined to keep the
 * neutral chip. Hex comes from Classification; names come from the boards
 * palette and content flagging, through the shared resolver.
 */
export function getPostAttributeChipColors(color?: string): OptionChipColors | undefined {
    if (!color) {
        return undefined;
    }

    if (HEX_COLOR_PATTERN.test(color)) {
        const backgroundColor = color.startsWith('#') ? color : `#${color}`;
        return {backgroundColor, color: getContrastingSimpleColor(backgroundColor)};
    }

    // The resolver answers the neutral pair for any name it doesn't know, and
    // for light_grey / light_gray. Both mean "no colour" here.
    const resolved = resolveOptionChipColors(color);
    return resolved === resolveOptionChipColors() ? undefined : resolved;
}

/**
 * The colours for a chip showing these resolved options: those of the option
 * when there is exactly one, and undefined otherwise. A chip joining several
 * options stays neutral, as no single colour stands for all of them.
 */
export function getOptionsChipColors(chips: OptionChip[]): OptionChipColors | undefined {
    return chips.length === 1 ? getPostAttributeChipColors(chips[0].color) : undefined;
}

/**
 * The inline CSS variables the `--colored` chip classes read, or undefined for
 * a neutral chip, so no `style` attribute is rendered.
 */
export function chipColorStyle(colors?: OptionChipColors): React.CSSProperties | undefined {
    if (!colors) {
        return undefined;
    }

    return {
        '--post-attribute-chip-bg': colors.backgroundColor,
        '--post-attribute-chip-color': colors.color,
    } as React.CSSProperties;
}
