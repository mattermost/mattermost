.. _mmctl_user_preference_delete:

mmctl user preference delete
----------------------------

Delete a specific user preference

Synopsis
~~~~~~~~


Delete a specific user preference

::

  mmctl user preference delete --category [category] --name [name] [users] [flags]

Examples
~~~~~~~~

::

  preference delete --category display_settings --name use_military_time user@example.com

Options
~~~~~~~

::

  -c, --category string     The category of the preference
  -h, --help[=true|false]   help for delete
  -n, --name string         The name of the preference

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

* `mmctl user preference <mmctl_user_preference.rst>`_ 	 - Manage user preferences

