// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useCallback} from 'react';

export interface SuggestionProps<Item> extends Omit<React.HTMLAttributes<HTMLLIElement>, 'id' | 'onClick' | 'onMouseMove' | 'role'> {
    id: string;

    // eslint-disable-next-line react/no-unused-prop-types
    item: Item;

    term: string;
    matchedPretext: string;
    isSelection: boolean;

    children?: React.ReactNode;
    onClick: (term: string, matchedPretext: string) => void;
    onMouseMove: (term: string) => void;
}

const SuggestionContainer = React.forwardRef<HTMLLIElement, SuggestionProps<unknown>>((props, ref) => {
    const {
        children,
        term,
        matchedPretext,
        isSelection,

        onClick,
        onMouseMove,

        tabIndex = -1,
        className,
        ...otherProps
    } = props;

    Reflect.deleteProperty(otherProps, 'item');

    // Suggestions are usually connected, and a connect() without mapDispatchToProps injects a
    // `dispatch` prop that the suggestion then forwards here along with the rest of its props.
    Reflect.deleteProperty(otherProps, 'dispatch');

    const handleClick = useCallback(
        (e: React.MouseEvent) => {
            e.preventDefault();

            onClick(term, matchedPretext);
        },
        [onClick, term, matchedPretext],
    );

    const handleMouseMove = useCallback(
        (e: React.MouseEvent) => {
            e.preventDefault();

            onMouseMove(term);
        },
        [onMouseMove, term],
    );

    return (
        <li
            ref={ref}
            className={classNames('suggestion-list__item', {'suggestion--selected': isSelection}, className)}
            role='option'
            data-testid={isSelection ? 'suggestion-selected' : undefined}
            onClick={handleClick}
            onMouseMove={handleMouseMove}
            tabIndex={tabIndex}
            {...otherProps}
        >
            {children}
        </li>
    );
});

SuggestionContainer.displayName = 'SuggestionContainer';
export {SuggestionContainer};
