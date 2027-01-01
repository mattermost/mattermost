// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

jest.mock('react-virtualized-auto-sizer', () => {
    return {
        AutoSizer: function AutoSizer({renderProp}: {renderProp: (size: {height: number; width: number}) => React.ReactNode}) {
            return renderProp({height: 100, width: 100});
        },
    };
});

export default {};
