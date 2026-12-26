// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

const postcss = require('postcss');

const {transformRTL} = require('./rtlcss-loader');

function declarationsFor(css, selector) {
    const declarations = [];
    postcss.parse(css).walkRules((rule) => {
        if (rule.selectors.includes(selector)) {
            rule.walkDecls((decl) => declarations.push(`${decl.prop}: ${decl.value}`));
        }
    });
    return declarations;
}

describe('RTL CSS loader', () => {
    test('gives each direction only its own declarations', () => {
        const css = transformRTL('.item { margin-left: 8px; color: red; }');

        expect(declarationsFor(css, '.item')).toEqual([]);
        expect(declarationsFor(css, ':where(html:not([dir="rtl"])) .item')).toEqual(['margin-left: 8px', 'color: red']);
        expect(declarationsFor(css, ':where(html[dir="rtl"]) .item')).toEqual(['margin-right: 8px', 'color: red']);
    });

    test('leaves direction-neutral and hand-written direction rules alone', () => {
        const css = '.a { color: red; }\n[dir="rtl"] .b { margin-left: 8px; }';

        expect(transformRTL(css)).toBe(css);
    });

    test('scopes the root element itself', () => {
        const css = transformRTL(':root { --gap: 0; padding-left: 4px; }');

        expect(declarationsFor(css, ':root:where([dir="rtl"])')).toContain('padding-right: 4px');
    });

    test('mirrors keyframes under a new name without overriding the originals', () => {
        const css = transformRTL('@keyframes slide { from { left: 0; } to { left: 100%; } }\n.a { animation: slide 1s; }');

        expect(css).toContain('@keyframes slide { from { left: 0; }');
        expect(css).toContain('@keyframes slide-rtl { from { right: 0; }');
        expect(declarationsFor(css, ':where(html[dir="rtl"]) .a')).toEqual(['animation: slide-rtl 1s']);
    });
});
