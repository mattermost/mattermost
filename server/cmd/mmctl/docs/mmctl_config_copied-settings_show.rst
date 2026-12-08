.. _mmctl_config_copied-settings_show:

mmctl config copied-settings show
---------------------------------

Show the copied settings

Synopsis
~~~~~~~~


Lists the settings copied into the database and those whose value in config differs from the database. Such a value has no effect.

::

  mmctl config copied-settings show [flags]

Examples
~~~~~~~~

::

    config copied-settings show

Options
~~~~~~~

::

  -h, --help[=true|false]   help for show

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

* `mmctl config copied-settings <mmctl_config_copied-settings.rst>`_ 	 - Manage the settings copied from config into the database

