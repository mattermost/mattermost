// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {IntlProvider} from 'react-intl';
import type {MessageValue} from 'react-intl';

import {render, screen} from 'tests/react_testing_utils';

import {injectIntl} from './inject_intl';
import type {WrappedComponentProps} from './inject_intl';

type Props = WrappedComponentProps & {
    name: string;
};

class Greeting extends React.PureComponent<Props> {
    static staticValue = 'hoisted';

    getName() {
        return this.props.name;
    }

    render() {
        return <span>{this.props.intl.formatMessage<{readonly name: MessageValue}>({id: 'greeting', defaultMessage: 'Hello {name}'}, {name: this.props.name})}</span>;
    }
}

describe('injectIntl', () => {
    test('should pass intl from the nearest IntlProvider', () => {
        const Wrapped = injectIntl(Greeting);

        render(
            <IntlProvider
                locale='fr'
                messages={{greeting: 'Bonjour {name}'}}
            >
                <Wrapped name='Ada'/>
            </IntlProvider>,
        );

        expect(screen.getByText('Bonjour Ada')).toBeInTheDocument();
    });

    test('should throw without an IntlProvider', () => {
        const Wrapped = injectIntl(Greeting);
        jest.spyOn(console, 'error').mockImplementation(() => {});

        expect(() => render(<Wrapped name='Ada'/>)).toThrow('<IntlProvider> needs to exist in the component ancestry.');
    });

    test('should hoist statics and expose the wrapped component', () => {
        const Wrapped = injectIntl(Greeting);

        expect((Wrapped as unknown as typeof Greeting).staticValue).toBe('hoisted');
        expect(Wrapped.WrappedComponent).toBe(Greeting);
        expect(Wrapped.displayName).toBe('injectIntl(Greeting)');
    });

    test('should forward refs to the wrapped component when asked to', () => {
        const Wrapped = injectIntl(Greeting, {forwardRef: true});
        const ref = React.createRef<Greeting>();

        render(
            <IntlProvider locale='en'>
                <Wrapped
                    ref={ref}
                    name='Ada'
                />
            </IntlProvider>,
        );

        expect(ref.current?.getName()).toBe('Ada');
    });
});
