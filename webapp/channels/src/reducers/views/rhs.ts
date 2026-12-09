// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {combineReducers} from 'redux';

import {PostTypes, TeamTypes, SearchTypes, UserTypes} from 'mattermost-redux/action_types';

import {SidebarSize} from 'components/resizable_sidebar/constants';

import {ActionTypes, RHSStates, Threads} from 'utils/constants';
import {defaultMentionFilters} from 'utils/mention_search';

import type {MMAction} from 'types/store';
import type {EntitySelection, MentionFilters, PendingChannelAttributeEdit, RhsState} from 'types/store/rhs';

function selectedPostId(state = '', action: MMAction) {
    switch (action.type) {
        case ActionTypes.SELECT_POST:
            return action.postId;
        case ActionTypes.SELECT_POST_CARD:
            return '';
        case PostTypes.POST_REMOVED:
            if (action.data && action.data.id === state) {
                return '';
            }
            return state;
        case ActionTypes.UPDATE_RHS_STATE:
            return action.postId ?? '';
        case ActionTypes.RHS_GO_BACK:
            return '';
        case UserTypes.LOGOUT_SUCCESS:
            return '';
        default:
            return state;
    }
}

// selectedPostFocussedAt keeps track of the last time a post was selected, whether or not it
// is currently selected.
function selectedPostFocussedAt(state = 0, action: MMAction) {
    switch (action.type) {
        case ActionTypes.SELECT_POST:
            return action.timestamp || 0;
        case ActionTypes.UPDATE_RHS_STATE:
            return action.timestamp ?? state;
        case UserTypes.LOGOUT_SUCCESS:
            return 0;
        default:
            return state;
    }
}

function highlightedPostId(state = '', action: MMAction) {
    switch (action.type) {
        case ActionTypes.HIGHLIGHT_REPLY:
            return action.postId;
        case ActionTypes.CLEAR_HIGHLIGHT_REPLY:
        case ActionTypes.UPDATE_RHS_STATE:
            return '';

        case UserTypes.LOGOUT_SUCCESS:
            return '';
        default:
            return state;
    }
}

// filesSearchExtFilter keeps track of the extension filters used for file search.
function filesSearchExtFilter(state: string[] = [], action: MMAction) {
    switch (action.type) {
        case ActionTypes.SET_FILES_FILTER_BY_EXT:
            return action.data;

        case UserTypes.LOGOUT_SUCCESS:
            return [];
        default:
            return state;
    }
}

function selectedPostCardId(state = '', action: MMAction) {
    switch (action.type) {
        case ActionTypes.SELECT_POST_CARD:
            return action.postId;
        case ActionTypes.SELECT_POST:
            return '';
        case PostTypes.POST_REMOVED:
            if (action.data && action.data.id === state) {
                return '';
            }
            return state;
        case ActionTypes.UPDATE_RHS_STATE:
            return '';

        case UserTypes.LOGOUT_SUCCESS:
            return '';
        default:
            return state;
    }
}

function selectedChannelId(state = '', action: MMAction) {
    switch (action.type) {
        case ActionTypes.SELECT_POST:
            return action.channelId;
        case ActionTypes.SELECT_POST_CARD:
            return action.channelId;
        case ActionTypes.UPDATE_RHS_STATE:
            if ([RHSStates.PIN, RHSStates.CHANNEL_FILES, RHSStates.CHANNEL_INFO, RHSStates.CHANNEL_MEMBERS, RHSStates.EDIT_HISTORY].includes(action.state)) {
                return action.channelId;
            }
            return '';

        case UserTypes.LOGOUT_SUCCESS:
            return '';
        default:
            return state;
    }
}

function previousRhsStates(state: any = [], action: MMAction) {
    switch (action.type) {
        case ActionTypes.SELECT_POST:
            if (action.preservePreviousRhsStates) {
                return state;
            }
            if (action.previousRhsState) {
                return [...state, action.previousRhsState];
            }
            return [];
        case ActionTypes.SELECT_POST_CARD:
            if (action.previousRhsState) {
                return [...state, action.previousRhsState];
            }
            return [];
        case ActionTypes.UPDATE_RHS_STATE:
            if (action.previousRhsState) {
                return [...state, action.previousRhsState];
            }
            if (action.preservePreviousRhsStates) {
                return state;
            }
            return [];
        case ActionTypes.RHS_GO_BACK:
            // eslint-disable-next-line no-case-declarations
            const newState = [...state];
            newState.pop();
            return newState;
        case UserTypes.LOGOUT_SUCCESS:
            return [];
        default:
            return state;
    }
}

// previousSelectedPostId remembers the thread that was open when the entity RHS took over,
// so Back can restore it. Threads are not an rhsState — they live in selectedPostId.
function previousSelectedPostId(state = '', action: MMAction) {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_STATE:
            if (action.state === RHSStates.ENTITY) {
                return action.previousSelectedPostId ?? '';
            }
            return '';
        case ActionTypes.SELECT_POST:
        case ActionTypes.SELECT_POST_CARD:
        case ActionTypes.RHS_GO_BACK:
        case UserTypes.LOGOUT_SUCCESS:
            return '';
        default:
            return state;
    }
}

// previousPluggableId remembers the plugin panel covered by the entity RHS. goBack only
// restores the PLUGIN enum; without this id getActiveRhsComponent has nothing to mount.
function previousPluggableId(state = '', action: MMAction) {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_STATE:
            if (action.state === RHSStates.ENTITY) {
                return action.previousPluggableId ?? '';
            }
            return '';
        case ActionTypes.SELECT_POST:
        case ActionTypes.SELECT_POST_CARD:
        case ActionTypes.RHS_GO_BACK:
        case UserTypes.LOGOUT_SUCCESS:
            return '';
        default:
            return state;
    }
}

function selectedEntity(state: EntitySelection | null = null, action: MMAction): EntitySelection | null {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_STATE:
            return action.state === RHSStates.ENTITY ? (action.entity ?? null) : null;
        case ActionTypes.SELECT_POST:
        case ActionTypes.SELECT_POST_CARD:
        case ActionTypes.RHS_GO_BACK:
        case UserTypes.LOGOUT_SUCCESS:
            return null;
        default:
            return state;
    }
}

function rhsState(state: RhsState = null, action: MMAction) {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_STATE:
            return action.state;
        case ActionTypes.RHS_GO_BACK:
            return action.state;
        case ActionTypes.SELECT_POST:
            return null;
        case ActionTypes.SELECT_POST_CARD:
            return null;

        case UserTypes.LOGOUT_SUCCESS:
            return null;
        default:
            return state;
    }
}

function size(state: SidebarSize = SidebarSize.MEDIUM, action: MMAction) {
    switch (action.type) {
        case ActionTypes.SET_RHS_SIZE:
            return action.size;
        default:
            return state;
    }
}

function searchTerms(state = '', action: MMAction) {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_SEARCH_TERMS:
            return action.terms;
        case ActionTypes.UPDATE_RHS_STATE:
            if (action.state !== RHSStates.SEARCH) {
                return '';
            }
            return state;
        case UserTypes.LOGOUT_SUCCESS:
            return '';
        default:
            return state;
    }
}

function searchTeam(state: string | null = null, action: MMAction) {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_SEARCH_TEAM:
            return action.teamId;
        case ActionTypes.UPDATE_RHS_STATE:
            // Mention searches keep their team so that a mention search scoped to a single channel stays
            // scoped. showMentions clears the team explicitly when opening an all-teams mention search.
            if (action.state !== RHSStates.SEARCH && action.state !== RHSStates.MENTION) {
                return null;
            }
            return state;
        case UserTypes.LOGOUT_SUCCESS:
            return null;
        default:
            return state;
    }
}

// mentionFilters holds the filters applied in the recent mentions panel. They outlive a single
// search so that paging and re-running the search keep them, and are cleared when the panel moves to
// anything other than a mention search.
function mentionFilters(state: MentionFilters = defaultMentionFilters, action: MMAction) {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_MENTION_FILTERS:
            return action.filters;
        case ActionTypes.UPDATE_RHS_STATE:
            if (action.state !== RHSStates.MENTION) {
                return defaultMentionFilters;
            }
            return state;
        case UserTypes.LOGOUT_SUCCESS:
            return defaultMentionFilters;
        default:
            return state;
    }
}

function searchType(state = '', action: MMAction) {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_SEARCH_TYPE:
            return action.searchType;
        case ActionTypes.UPDATE_RHS_STATE:
            if (action.state !== RHSStates.SEARCH) {
                return '';
            }
            return state;
        case UserTypes.LOGOUT_SUCCESS:
            return '';
        default:
            return state;
    }
}

function pluggableId(state = '', action: MMAction) {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_STATE:
            if (action.state === RHSStates.PLUGIN) {
                return action.pluggableId;
            }
            return '';
        case ActionTypes.SELECT_POST:
        case ActionTypes.SELECT_POST_CARD:
            return '';

        case UserTypes.LOGOUT_SUCCESS:
            return '';
        default:
            return state;
    }
}

function searchResultsTerms(state = '', action: MMAction) {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_SEARCH_RESULTS_TERMS:
            return action.terms;

        case UserTypes.LOGOUT_SUCCESS:
            return '';
        default:
            return state;
    }
}

function searchResultsType(state = '', action: MMAction) {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_SEARCH_RESULTS_TYPE:
            return action.searchType;

        case UserTypes.LOGOUT_SUCCESS:
            return '';
        default:
            return state;
    }
}

function isSearchingFlaggedPost(state = false, action: MMAction) {
    switch (action.type) {
        case SearchTypes.SEARCH_FLAGGED_POSTS_REQUEST:
            return true;
        case SearchTypes.SEARCH_FLAGGED_POSTS_FAILURE:
        case SearchTypes.SEARCH_FLAGGED_POSTS_SUCCESS:
            return false;

        case UserTypes.LOGOUT_SUCCESS:
            return false;
        default:
            return state;
    }
}

function isSearchingPinnedPost(state = false, action: MMAction) {
    switch (action.type) {
        case SearchTypes.SEARCH_PINNED_POSTS_REQUEST:
            return true;
        case SearchTypes.SEARCH_PINNED_POSTS_FAILURE:
        case SearchTypes.SEARCH_PINNED_POSTS_SUCCESS:
            return false;

        case UserTypes.LOGOUT_SUCCESS:
            return false;
        default:
            return state;
    }
}

function isSidebarOpen(state = false, action: MMAction) {
    switch (action.type) {
        case ActionTypes.UPDATE_RHS_STATE:
            return Boolean(action.state);
        case ActionTypes.SELECT_POST:
            return Boolean(action.postId);
        case ActionTypes.SELECT_POST_CARD:
            return Boolean(action.postId);
        case ActionTypes.TOGGLE_RHS_MENU:
            return false;
        case ActionTypes.OPEN_RHS_MENU:
            return false;
        case ActionTypes.TOGGLE_LHS:
            return false;
        case ActionTypes.OPEN_LHS:
            return false;

        case UserTypes.LOGOUT_SUCCESS:
            return false;
        default:
            return state;
    }
}

function isSidebarExpanded(state = false, action: MMAction) {
    switch (action.type) {
        case ActionTypes.SET_RHS_EXPANDED:
            return action.expanded;
        case ActionTypes.TOGGLE_RHS_EXPANDED:
            return !state;
        case ActionTypes.UPDATE_RHS_STATE:
            return action.state ? state : false;
        case ActionTypes.SELECT_POST:
            return action.postId ? state : false;
        case ActionTypes.SELECT_POST_CARD:
            return action.postId ? state : false;
        case ActionTypes.TOGGLE_RHS_MENU:
            return false;
        case ActionTypes.SUPPRESS_RHS:
            return false;
        case ActionTypes.OPEN_RHS_MENU:
            return false;
        case ActionTypes.TOGGLE_LHS:
            return false;
        case ActionTypes.OPEN_LHS:
            return false;
        case TeamTypes.SELECT_TEAM:
            return false;

        case UserTypes.LOGOUT_SUCCESS:
            return false;
        default:
            return state;
    }
}

function isMenuOpen(state = false, action: MMAction) {
    switch (action.type) {
        case ActionTypes.TOGGLE_RHS_MENU:
            return !state;
        case ActionTypes.OPEN_RHS_MENU:
            return true;
        case ActionTypes.CLOSE_RHS_MENU:
            return false;
        case ActionTypes.TOGGLE_LHS:
            return false;
        case ActionTypes.OPEN_LHS:
            return false;
        case TeamTypes.SELECT_TEAM:
            return false;

        case UserTypes.LOGOUT_SUCCESS:
            return false;
        default:
            return state;
    }
}

function editChannelMembers(state = false, action: MMAction) {
    switch (action.type) {
        case ActionTypes.SET_EDIT_CHANNEL_MEMBERS:
            return action.active;
        case ActionTypes.UPDATE_RHS_STATE:
            if (!action.state) {
                return false;
            }
            return state;

        case UserTypes.LOGOUT_SUCCESS:
            return false;
        default:
            return state;
    }
}

function pendingChannelAttributeEdit(state: PendingChannelAttributeEdit | null = null, action: MMAction) {
    switch (action.type) {
        case ActionTypes.SET_PENDING_CHANNEL_ATTRIBUTE_EDIT:
            return {channelId: action.channelId, fieldId: action.fieldId};
        case ActionTypes.CLEAR_PENDING_CHANNEL_ATTRIBUTE_EDIT:
            return null;
        case ActionTypes.UPDATE_RHS_STATE:
            if (!action.state) {
                return null;
            }
            return state;

        case UserTypes.LOGOUT_SUCCESS:
            return null;
        default:
            return state;
    }
}

function shouldFocusRHS(state = false, action: MMAction) {
    switch (action.type) {
        case ActionTypes.SELECT_POST:
            return Boolean(action.postId);
        case Threads.CHANGED_SELECTED_THREAD:
            return Boolean(action.data.thread_id);
        case ActionTypes.HIGHLIGHT_REPLY:
            return false;
        case ActionTypes.RHS_FOCUSED:
            return false;
        default:
            return state;
    }
}

export default combineReducers({
    selectedPostId,
    selectedPostFocussedAt,
    selectedPostCardId,
    selectedChannelId,
    highlightedPostId,
    previousSelectedPostId,
    previousPluggableId,
    previousRhsStates,
    filesSearchExtFilter,
    selectedEntity,
    rhsState,
    searchTerms,
    searchTeam,
    mentionFilters,
    searchType,
    searchResultsTerms,
    searchResultsType,
    size,
    pluggableId,
    isSearchingFlaggedPost,
    isSearchingPinnedPost,
    isSidebarOpen,
    isSidebarExpanded,
    isMenuOpen,
    editChannelMembers,
    pendingChannelAttributeEdit,
    shouldFocusRHS,
});
