.. _mmctl_bot_update:

mmctl bot update
----------------

Update bot

Synopsis
~~~~~~~~


Update bot information.

::

  mmctl bot update [username] [flags]

Examples
~~~~~~~~

::

    bot update testbot --username newbotusername

Options
~~~~~~~

::

      --description string    Optional. The new description text for the bot.
      --display-name string   Optional. The new display name for the bot.
  -h, --help[=true|false]     help for update
      --username string       Optional. The new username for the bot.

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

