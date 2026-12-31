// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useRef, useState} from 'react';
import type {ChangeEvent, JSX, ReactNode} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {Link} from 'react-router-dom';

import {Button} from '@mattermost/compass-ui/components/button';
import {EmptyState} from '@mattermost/compass-ui/components/empty-state';

import PaginationButtons from 'components/common/pagination_buttons';
import LoadingScreen from 'components/loading_screen';
import SearchIcon from 'components/widgets/icons/fa_search_icon';

import {isSearchShortcut} from 'utils/keyboard';

import './backstage_list.scss';

type Props = {

    /**
     * As a function, it may also return a footer, rendered below the list when hideFooter is set.
     */
    children?: JSX.Element[] | ((filter: string) => [JSX.Element[], boolean, ReactNode?]);
    header: ReactNode;
    addLink?: string;
    addText?: ReactNode;
    addButtonId?: string;
    emptyText?: ReactNode;
    emptyIllustration?: ReactNode;
    emptyTextSearch?: JSX.Element;
    helpText?: ReactNode;
    error?: ReactNode;

    /**
     * Nothing could be loaded, so an empty list must not be presented as having no items.
     */
    loadFailed?: boolean;
    loading: boolean;
    searchPlaceholder?: string;
    nextPage?: () => void;
    previousPage?: () => void;
    page?: number;
    pageSize?: number;
    total?: number;
    hideFooter?: boolean;

    /**
     * Replaces the built-in footer, for lists that page themselves. Pass null for no footer. Not shown while loading.
     */
    footer?: ReactNode;
    onSearchChange?: (filter: string) => void;
};

const getPaging = (remainingProps: Props, childCount: number, hasFilter: boolean) => {
    const page = (hasFilter || !remainingProps.page) ? 0 : remainingProps.page;
    const pageSize = (hasFilter || !remainingProps.pageSize) ? childCount : remainingProps.pageSize;
    const total = (hasFilter || !remainingProps.total) ? childCount : remainingProps.total;

    let startCount = (page * pageSize) + 1;
    let endCount = (page + 1) * pageSize;
    endCount = endCount > total ? total : endCount;
    if (endCount === 0) {
        startCount = 0;
    }

    const isFirstPage = startCount <= 1;
    const isLastPage = endCount >= total;

    return {startCount, endCount, total, isFirstPage, isLastPage};
};

export type FooterProps = {
    startCount: number;
    endCount: number;
    total: number;
    onPrevious?: () => void;
    onNext?: () => void;
    isFirstPage: boolean;
    isLastPage: boolean;
};

export const BackstageListFooter = ({startCount, endCount, total, onPrevious, onNext, isFirstPage, isLastPage}: FooterProps) => (
    <div className='backstage-footer'>
        <div className='backstage-footer__cell'>
            <FormattedMessage
                id='backstage_list.paginatorCount'
                defaultMessage='{startCount, number} - {endCount, number} of {total, number}'
                values={{
                    startCount,
                    endCount,
                    total,
                }}
            />
            <PaginationButtons
                onPrevious={onPrevious}
                onNext={onNext}
                disablePrevious={isFirstPage}
                disableNext={isLastPage}
                previousButtonClassName='ml-2 prev'
                nextButtonClassName='next'
            />
        </div>
    </div>
);

const BackstageList = (remainingProps: Props) => {
    const {formatMessage} = useIntl();

    const [filter, setFilter] = useState('');
    const searchInputRef = useRef<HTMLInputElement>(null);

    useEffect(() => {
        const handleKeyDown = (e: KeyboardEvent) => {
            if (isSearchShortcut(e) && searchInputRef.current) {
                e.preventDefault();
                searchInputRef.current.focus();
                searchInputRef.current.select();
            }
        };

        document.addEventListener('keydown', handleKeyDown);
        return () => document.removeEventListener('keydown', handleKeyDown);
    }, []);

    const updateFilter = (e: ChangeEvent<HTMLInputElement>) => {
        setFilter(e.target.value);
        remainingProps.onSearchChange?.(e.target.value);
    };
    const filterLowered = filter.toLowerCase();

    let searchPlaceholder;
    if (remainingProps.searchPlaceholder) {
        searchPlaceholder = remainingProps.searchPlaceholder;
    } else {
        searchPlaceholder = formatMessage({id: 'backstage_list.search', defaultMessage: 'Search'});
    }

    let children = [];
    let childCount = 0;
    let childrenFooter: ReactNode = null;
    let showList = true;
    if (remainingProps.loading) {
        children = [
            <LoadingScreen
                key='loading'
            />,
        ];
    } else {
        let hasChildren = true;
        if (typeof remainingProps.children === 'function') {
            [children, hasChildren, childrenFooter] = remainingProps.children(filterLowered);
        } else {
            children = remainingProps.children as JSX.Element[];
        }
        children = React.Children.map(children, (child) => {
            return React.cloneElement(child, {filterLowered});
        });
        if (children.length === 0 || !hasChildren) {
            if (remainingProps.loadFailed) {
                showList = false;
            } else if (!filterLowered) {
                if (remainingProps.emptyText) {
                    children = [(
                        <EmptyState
                            key='emptyText'
                            className='backstage-list__emptyState'
                            illustration={remainingProps.emptyIllustration ? {
                                'aria-label': '',
                                children: remainingProps.emptyIllustration,
                            } : undefined}
                            title={remainingProps.emptyText}
                        />
                    )];
                }
            } else if (remainingProps.emptyTextSearch) {
                children = [(
                    <EmptyState
                        key='emptyTextSearch'
                        id='emptySearchResultsMessage'
                        className='backstage-list__emptyState'
                        illustration={remainingProps.emptyIllustration ? {
                            'aria-label': '',
                            children: remainingProps.emptyIllustration,
                        } : undefined}
                        title={React.cloneElement(remainingProps.emptyTextSearch, {values: {...remainingProps.emptyTextSearch.props.values, searchTerm: filterLowered}})}
                    />
                )];
            }
        } else {
            childCount = children.length;
        }
    }

    let addLink = null;

    const addLinkPath = remainingProps.addLink;
    if (addLinkPath && remainingProps.addText) {
        addLink = (
            <Button
                asChild={true}
                emphasis='primary'
                id={remainingProps.addButtonId}
            >
                <Link to={addLinkPath}>
                    <span>
                        {remainingProps.addText}
                    </span>
                </Link>
            </Button>
        );
    }

    const hasFilter = filter.length > 0;
    const {startCount, endCount, total, isFirstPage, isLastPage} = getPaging(remainingProps, childCount, hasFilter);
    const childrenToDisplay = childCount > 0 ? children.slice(startCount - 1, endCount) : children;

    let previousPageFn = remainingProps.previousPage;
    let nextPageFn = remainingProps.nextPage;
    if (isFirstPage) {
        previousPageFn = () => {};
    }
    if (isLastPage) {
        nextPageFn = () => {};
    }

    let footer = remainingProps.loading ? null : remainingProps.footer;
    if (remainingProps.footer === undefined) {
        footer = remainingProps.hideFooter ? childrenFooter : (
            <BackstageListFooter
                startCount={startCount}
                endCount={endCount}
                total={total}
                onPrevious={previousPageFn}
                onNext={nextPageFn}
                isFirstPage={isFirstPage}
                isLastPage={isLastPage}
            />
        );
    }

    return (
        <div className='backstage-content'>
            <div className='backstage-header'>
                <h1>
                    {remainingProps.header}
                </h1>
                {addLink}
            </div>
            <div className='backstage-list__error'>
                {remainingProps.error}
            </div>
            <div className='backstage-filters'>
                <div className='backstage-filter__search'>
                    <SearchIcon/>
                    <input
                        type='search'
                        className='form-control'
                        placeholder={searchPlaceholder}
                        value={filter}
                        onChange={updateFilter}
                        id='searchInput'
                        ref={searchInputRef}
                    />
                </div>
            </div>
            <span className='backstage-list__help'>
                {remainingProps.helpText}
            </span>
            {showList && (
                <>
                    <div className='backstage-list'>
                        {childrenToDisplay}
                    </div>
                    {footer}
                </>
            )}
        </div>
    );
};

export default BackstageList;
