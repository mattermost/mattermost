// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * A self-signed, PEM-encoded X.509 certificate (CN=e2e-test-idp, valid until 2126) the server accepts when it is
 * uploaded as a SAML IdP or SP certificate. It carries no secret: its key was discarded.
 */
export const samlTestCertificate = [
    '-----BEGIN CERTIFICATE-----',
    'MIIC8DCCAdigAwIBAgIUPSliPscBhsf3laNKtvgIJK5BQtQwDQYJKoZIhvcNAQEL',
    'BQAwFzEVMBMGA1UEAwwMZTJlLXRlc3QtaWRwMCAXDTI2MTIyOTA4MjEyMVoYDzIx',
    'MjYxMjA1MDgyMTIxWjAXMRUwEwYDVQQDDAxlMmUtdGVzdC1pZHAwggEiMA0GCSqG',
    'SIb3DQEBAQUAA4IBDwAwggEKAoIBAQDA9q4Kozq+HWaKGUvQO7dJbI7kvdjihWM0',
    'gBjGM0kjEy6WkT4gLKdHDG1E4b36TFgr9g7MmGjiEy4BEC9s4GYBbtASyAiM8cVu',
    'miiL5/znQvVbL7QYG9NsTFhDW9BlqAjMaIZ5Wa9zerfT8VsQhNjukK8gZHe1aqgC',
    '52SY8oynI+1FooLVWjHjiGAjRJTnpm0qSKky4ErOmnv9De6kK8mg32q0CSgBS73J',
    'gcBEBqHZ1JUFmD9DyCrLLDNdav0venvxY3EcgRzS4FyFrg5TAJuU3iUixZ3APybn',
    'RTdb2yzI/0NKKkZ7ySA+tvdQ8IJDxSTUyACEkpBFYY27KSpZ+tqLAgMBAAGjMjAw',
    'MB0GA1UdDgQWBBTM7BjZ+8l95dwkUflXjx1P7EsPoDAPBgNVHRMBAf8EBTADAQH/',
    'MA0GCSqGSIb3DQEBCwUAA4IBAQCdGnXAv9buKiVgXDevVyGY/gPK4+DJmpW/eNHI',
    'E8eB6TSqSgJaWc4m3EsD2CcRoE/PiOFHoDex7V9SRqkB/0N1asDYnjtdCtSQBaMt',
    'br3GaK3yrQJbcmCnyc5BpMFG+bXOtAgZPtrm0SIBtzSwaCfdKNSZ3+gwBh0ElSJw',
    'jby8sYqdCtTdDLlBy2SDX+M8w3esLcGd1Fmuj/zsigwfunhgbr2MYFFleVKS6god',
    '3CdE/e8jyN6MmXKSd0zmq/cAthAgh1Z1nMXoBWaPZEoxDANIGPp/tNq1wYix5Buc',
    'X+HX4I0Jlssy+a+ilCon+ms43w1Qly/dNAqH+S5DQvnPEjXN',
    '-----END CERTIFICATE-----',
    '',
].join('\n');
