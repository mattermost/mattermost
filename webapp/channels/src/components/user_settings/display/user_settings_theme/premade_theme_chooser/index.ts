// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';

import {getAllowedThemeKeys, getCustomDefaultTheme} from 'mattermost-redux/selectors/entities/preferences';
import type {ThemeScheme} from 'mattermost-redux/selectors/entities/preferences';

import type {GlobalState} from 'types/store';

import PremadeThemeChooser from './premade_theme_chooser';

function mapStateToProps(state: GlobalState, ownProps: {scheme?: ThemeScheme}) {
    return {
        allowedThemes: getAllowedThemeKeys(state),
        customDefault: getCustomDefaultTheme(state, ownProps.scheme),
    };
}

export default connect(mapStateToProps)(PremadeThemeChooser);
