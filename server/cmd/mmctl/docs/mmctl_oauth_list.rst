.. _mmctl_oauth_list:

mmctl oauth list
----------------

List OAuth2 apps

Synopsis
~~~~~~~~


list all OAuth2 apps

::

  mmctl oauth list [flags]

Examples
~~~~~~~~

::

    oauth list

Options
~~~~~~~

::

  -h, --help[=true|false]   help for list
      --page int            Page number to fetch for the list of OAuth2 apps
      --per-page int        Number of OAuth2 apps to be fetched (default 200)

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

* `mmctl oauth <mmctl_oauth.rst>`_ 	 - Management of OAuth2 apps

