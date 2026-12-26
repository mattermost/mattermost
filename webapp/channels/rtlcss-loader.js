// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// eslint-disable-next-line @typescript-eslint/no-require-imports
const postcss = require('postcss');
// eslint-disable-next-line @typescript-eslint/no-require-imports
const rtlcss = require('rtlcss');

const KEYFRAMES = /keyframes$/i;
const ANIMATION = /^(-\w+-)?animation(-name)?$/i;

// Rules that already target a direction are written by hand and must not be mirrored.
const DIRECTIONAL_SELECTOR = /\[dir[\s~|^$*]*=|:dir\(/i;

// :where() adds no specificity, so scoped rules keep the same priority as the originals.
function scopeSelector(selector, direction) {
    const condition = direction === 'rtl' ? '[dir="rtl"]' : ':not([dir="rtl"])';
    const rootMatch = selector.match(/^(html|:root)(?![\w-])/);

    if (rootMatch) {
        return `${rootMatch[0]}:where(${condition})${selector.slice(rootMatch[0].length)}`;
    }

    return `:where(html${condition}) ${selector}`;
}

function isInKeyframes(node) {
    for (let parent = node.parent; parent && parent.type !== 'root'; parent = parent.parent) {
        if (parent.type === 'atrule' && KEYFRAMES.test(parent.name)) {
            return true;
        }
    }
    return false;
}

function collectRules(root) {
    const rules = [];
    root.walkRules((rule) => {
        if (!isInKeyframes(rule)) {
            rules.push(rule);
        }
    });
    return rules;
}

function collectKeyframes(root) {
    const keyframes = [];
    root.walkAtRules(KEYFRAMES, (atRule) => {
        keyframes.push(atRule);
    });
    return keyframes;
}

function signature(node) {
    const declarations = [];
    node.walkDecls((decl) => {
        declarations.push(`${decl.parent.selector}|${decl.prop}:${decl.value}:${Boolean(decl.important)}`);
    });
    return declarations.join(';');
}

// Mirrored keyframes get their own name. Reusing the name would override the LTR animation.
function addRTLKeyframes(root, flippedRoot) {
    const flipped = collectKeyframes(flippedRoot);
    const renamed = new Set();

    collectKeyframes(root).forEach((original, index) => {
        if (signature(original) === signature(flipped[index])) {
            return;
        }

        const clone = flipped[index].clone();
        clone.params = `${original.params}-rtl`;
        original.after(clone);
        renamed.add(original.params);
    });

    return renamed;
}

function useRTLKeyframes(rule, names) {
    rule.walkDecls(ANIMATION, (decl) => {
        decl.value = decl.value.split(/(\s+|,)/).map((token) => (names.has(token) ? `${token}-rtl` : token)).join('');
    });
}

function transformRTL(css) {
    const root = postcss.parse(css);
    const flippedRoot = postcss.parse(rtlcss.process(css));
    const rules = collectRules(root);
    const flippedRules = collectRules(flippedRoot);
    const keyframes = addRTLKeyframes(root, flippedRoot);
    let changed = keyframes.size > 0;

    rules.forEach((rule, index) => {
        const flipped = flippedRules[index];
        if (DIRECTIONAL_SELECTOR.test(rule.selector)) {
            return;
        }

        useRTLKeyframes(flipped, keyframes);
        if (signature(rule) === signature(flipped)) {
            return;
        }

        const ltrRule = rule.clone();
        ltrRule.selectors = rule.selectors.map((selector) => scopeSelector(selector, 'ltr'));

        const rtlRule = flipped.clone();
        rtlRule.selectors = rule.selectors.map((selector) => scopeSelector(selector, 'rtl'));
        rtlRule.raws.before = rule.raws.before;

        // Replace in place so the cascade order stays as written.
        rule.replaceWith(ltrRule, rtlRule);
        changed = true;
    });

    return changed ? root.toString() : css;
}

module.exports = function rtlcssLoader(source, inputSourceMap) {
    this.cacheable?.();
    this.callback(null, transformRTL(source), inputSourceMap);
};

module.exports.transformRTL = transformRTL;
module.exports.scopeSelector = scopeSelector;
