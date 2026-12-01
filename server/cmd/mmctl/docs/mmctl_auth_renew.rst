.. _mmctl_auth_renew:

mmctl auth renew
----------------

Renews a set of credentials

Synopsis
~~~~~~~~


Renews the credentials for a given server

::

  mmctl auth renew [flags]

Examples
~~~~~~~~

::

    auth renew local-server

Options
~~~~~~~

::

  -t, --access-token-file string   Access token file to be read to use instead of username/password
  -h, --help[=true|false]          help for renew
  -m, --mfa-token string           MFA token for the credentials
  -f, --password-file string       Password file to be read for the credentials

Options inherited from parent commands
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

::

      --config string                             path to the configuration file (default "$XDG_CONFIG_HOME/mmctl/config")
      --disable-pager[=true|false]                disables paged output
      --insecure-sha1-intermediate[=true|false]   allows to use insecure TLS protocols, such as SHA-1
      --insecure-tls-version[=true|false]         allows to use TLS versions 1.0 and 1.1
      --json[=true|false]                         the output format will be in json format
      --local[=true|false]                        allows communicating with the server through a unix socket
      --quiet[=true|false]                        prevent mmctl to generate output for the commands
      --strict[=true|false]                       will only run commands if the mmctl version matches the server one
      --suppress-warnings[=true|false]            disables printing warning messages

SEE ALSO
~~~~~~~~

* `mmctl auth <mmctl_auth.rst>`_ 	 - Manages the credentials of the remote Mattermost instances

