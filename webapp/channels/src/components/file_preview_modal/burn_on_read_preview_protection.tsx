// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useBurnOnReadScreenshotDetection} from 'hooks/useBurnOnReadScreenshotDetection';

// Keeps the BoR deterrents active while a revealed BoR attachment is previewed.
const BurnOnReadPreviewProtection = (): null => {
    useBurnOnReadScreenshotDetection(true);
    return null;
};

export default BurnOnReadPreviewProtection;
