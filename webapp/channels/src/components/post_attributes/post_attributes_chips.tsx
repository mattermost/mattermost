// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    FloatingFocusManager,
    FloatingPortal,
    autoUpdate,
    flip,
    offset,
    safePolygon,
    shift,
    useClick,
    useDismiss,
    useFloating,
    useFocus,
    useHover,
    useInteractions,
    useMergeRefs,
    useRole,
} from '@floating-ui/react';
import type {OpenChangeReason} from '@floating-ui/react';
import classNames from 'classnames';
import React, {useCallback, useId, useMemo, useRef, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch} from 'react-redux';

import {Chip} from '@mattermost/compass-ui/components/chip';
import type {Channel} from '@mattermost/types/channels';
import type {Post} from '@mattermost/types/posts';

import {openModal} from 'actions/views/modals';

import {usePostAttributeFields, usePostAttributeValues} from 'components/common/hooks/usePostAttributes';

import {ModalIdentifiers, RootHtmlPortalId} from 'utils/constants';

import PostAttributeChip from './post_attribute_chip';
import PostAttributesHoverCard from './post_attributes_hover_card';
import PostAttributesModal from './post_attributes_modal';
import {OVERFLOW_CHIP_CLASS, useChipFit} from './use_chip_fit';
import {MAX_VISIBLE_CHIPS, useVisibleAttributes} from './utils';

import './post_attributes_chips.scss';

type Props = {
    post: Post;
    channel?: Channel;
};

function PostAttributesChips({post, channel}: Props) {
    const {formatMessage} = useIntl();
    const cardTitleId = useId();
    const dispatch = useDispatch();
    const fields = usePostAttributeFields(channel);
    const values = usePostAttributeValues(post.id);

    const visible = useVisibleAttributes(fields, values);

    // Every hook has to run before the two early returns below, which is why the
    // fit is measured here rather than next to the render that uses it. The
    // chips are measured again when what they say changes.
    const contentKey = useMemo(() => visible.slice(0, MAX_VISIBLE_CHIPS).map(({field, value}) => {
        return `${field.id}:${field.update_at}:${value?.update_at}:${JSON.stringify(value?.value)}`;
    }).join('|'), [visible]);
    const {frameRef, rowRef, measuring, count, overflow} = useChipFit(visible.length, contentKey);

    // The first `count` chips are drawn, or while the line is being measured the
    // first three, at their natural width, and a badge to measure with.
    const shown = visible.slice(0, measuring ? MAX_VISIBLE_CHIPS : count);
    const showBadge = measuring ? visible.length > 1 : overflow > 0;
    const badgeCount = measuring ? visible.length - 1 : overflow;

    // The card lists what the line could not show, so it exists only while the
    // badge does. With nothing hidden, each chip carries its own tooltip.
    const hasHidden = overflow > 0;

    const [open, setOpen] = useState(false);

    // Widening the line until every chip fits takes the card's reason away.
    if (open && !hasHidden) {
        setOpen(false);
    }

    // The card is a hover surface; leaving it up behind the modal would leave two
    // readings of the same values on screen at once.
    const handleEdit = useCallback(() => {
        setOpen(false);
        dispatch(openModal({
            modalId: ModalIdentifiers.POST_ATTRIBUTES,
            dialogType: PostAttributesModal,
            dialogProps: {post},
        }));
    }, [dispatch, post]);

    const cardRef = useRef<HTMLDivElement | null>(null);

    // The card does not hand focus back when it closes, so that Edit can move it into
    // the modal. Escape from inside the card would then leave focus on nothing, so it
    // goes back to the row; focusing the row after an Escape does not reopen the card.
    const handleOpenChange = useCallback((nextOpen: boolean, _event?: Event, reason?: OpenChangeReason) => {
        setOpen(nextOpen);
        if (!nextOpen && reason === 'escape-key' && cardRef.current?.contains(document.activeElement)) {
            rowRef.current?.focus();
        }
    }, [rowRef]);

    const {refs, floatingStyles, context} = useFloating({
        open,
        onOpenChange: handleOpenChange,
        placement: 'bottom-start',
        whileElementsMounted: autoUpdate,
        middleware: [
            offset(6),
            flip({
                fallbackPlacements: ['top-start'],
                padding: 12,
            }),
            shift({
                padding: 12,
            }),
        ],
    });

    // Focus, Enter and Space open the card too, and Escape closes it, so a
    // keyboard user can reach the card's Edit button. The dialog role tells a
    // screen reader that the row opens the card and whether it is open.
    const {getReferenceProps, getFloatingProps} = useInteractions([
        useHover(context, {
            enabled: hasHidden,
            mouseOnly: true,
            delay: {
                open: 300,
                close: 0,
            },
            restMs: 100,
            handleClose: safePolygon({
                blockPointerEvents: false,
            }),
        }),
        useFocus(context, {enabled: hasHidden}),
        useClick(context, {enabled: hasHidden}),
        useDismiss(context, {enabled: hasHidden}),
        useRole(context, {enabled: hasHidden, role: 'dialog'}),
    ]);

    const rowRefs = useMergeRefs([refs.setReference, rowRef]);
    const cardRefs = useMergeRefs([refs.setFloating, cardRef]);

    // Ahead of every other check, including the one for fields. The server sets this
    // only when it was asked for a post's values and could not read them, and it never
    // asks for a channel with no applicable fields — so this says the post has
    // attributes that cannot be shown, which outranks anything the store holds. Any
    // values left over from an earlier fetch are stale by definition, and rendering
    // them is the failure this marker exists to prevent.
    if (post.metadata?.property_values_unavailable) {
        return (
            <div className='PostAttributesChipsFrame'>
                <div
                    className='PostAttributesChips PostAttributesChips--fit'
                    data-testid='post-attributes-chips-unavailable'
                >
                    <span
                        className='PostAttributesChips__unavailable'
                        data-testid='post-attributes-unavailable'
                    >
                        <FormattedMessage
                            id='post_attributes.chips.unavailable'
                            defaultMessage='Attributes unavailable'
                            description='Message shown in place of the attribute chips under a post when the attributes could not be loaded.'
                        />
                    </span>
                </div>
            </div>
        );
    }

    if (visible.length === 0) {
        return null;
    }

    const tooltip = hasHidden || measuring ? 'none' : 'attribute';

    return (
        <>
            <div
                className='PostAttributesChipsFrame'
                ref={frameRef}
            >
                <div
                    className={classNames('PostAttributesChips', 'PostAttributesChips--fit', {'PostAttributesChips--measuring': measuring})}
                    data-testid='post-attributes-chips'
                    ref={rowRefs}
                    tabIndex={hasHidden ? 0 : undefined}
                    role={hasHidden ? 'button' : undefined}
                    aria-label={hasHidden ? formatMessage(
                        {
                            id: 'post_attributes.chips.show_all',
                            defaultMessage: 'Show all {count, number} attributes',
                            description: 'Accessible label (screen readers only) on the row of attribute chips under a post when some of them do not fit; activating it opens a card listing every attribute. {count} is the number of attributes.',
                        },
                        {count: visible.length},
                    ) : undefined}
                    {...getReferenceProps()}
                >
                    {shown.map(({field, value}) => value && (
                        <PostAttributeChip
                            key={field.id}
                            field={field}
                            value={value}
                            tooltip={tooltip}
                        />
                    ))}
                    {showBadge && (

                        /*
                         * `role='img'` rather than a bare span, because a span maps to the
                         * `generic` role, which ARIA prohibits naming — `aria-label` on one is
                         * non-conforming and announced inconsistently. The role also makes the
                         * badge opaque to assistive technology, so the label replaces "+2"
                         * rather than being read alongside it. `Chip` passes both through:
                         * without `onRemove` it sets no role of its own.
                         */
                        <Chip
                            size='small'
                            compact={true}
                            className={OVERFLOW_CHIP_CLASS}
                            data-testid='post-attributes-overflow'
                            role='img'
                            aria-label={formatMessage(
                                {
                                    id: 'generic.more_attributes',
                                    defaultMessage: '{count, plural, one {# more attribute} other {# more attributes}}',
                                    description: 'Accessible label (screen readers only) on the overflow badge that stands in for attribute chips that do not fit, shown on channel attribute labels and on post attribute chips. {count} is the number of hidden attributes.',
                                },
                                {count: badgeCount},
                            )}
                        >
                            <FormattedMessage
                                id='post_attributes.chips.overflow'
                                defaultMessage='+{count, number}'
                                description='Visible text of the overflow badge after the attribute chips under a post, for chips that do not fit. {count} is the number of hidden attributes.'
                                values={{count: badgeCount}}
                            />
                        </Chip>
                    )}
                </div>
            </div>
            {open && hasHidden && (
                <FloatingPortal id={RootHtmlPortalId}>
                    <FloatingFocusManager
                        context={context}
                        modal={false}
                        initialFocus={-1}
                        returnFocus={false}
                    >
                        <div
                            ref={cardRefs}
                            className='PostAttributesHoverCard__anchor'
                            style={floatingStyles}
                            data-testid='post-attributes-card'
                            aria-labelledby={cardTitleId}
                            {...getFloatingProps()}
                        >
                            <PostAttributesHoverCard
                                attributes={visible}
                                onEdit={handleEdit}
                                titleId={cardTitleId}
                            />
                        </div>
                    </FloatingFocusManager>
                </FloatingPortal>
            )}
        </>
    );
}

// Not decorative: post_component holds hover state set from onMouseOver, so without
// this every pointer move across the message list re-renders this subtree. Both props
// are stable references from mapStateToProps.
export default React.memo(PostAttributesChips);
