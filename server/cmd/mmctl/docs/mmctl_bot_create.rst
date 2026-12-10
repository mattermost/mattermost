.. _mmctl_bot_create:

mmctl bot create
----------------

Create bot

Synopsis
~~~~~~~~


Create bot.

::

  mmctl bot create [username] [flags]

Examples
~~~~~~~~

::

    bot create testbot
    bot create deploybot --with-token --expires-in 90d

Options
~~~~~~~

::

      --description string        Optional. The description text for the new bot.
      --display-name string       Optional. The display name for the new bot.
      --expires-in string         Duration after which the generated token expires (e.g. 90d, 12h, 30m). Requires --with-token.
  -h, --help[=true|false]         help for create
      --with-token[=true|false]   Optional. Auto generate an access token for the bot.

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

* `mmctl bot <mmctl_bot.rst>`_ 	 - Management of bots

