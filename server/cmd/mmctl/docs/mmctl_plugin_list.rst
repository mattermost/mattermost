.. _mmctl_plugin_list:

mmctl plugin list
-----------------

List plugins

Synopsis
~~~~~~~~


List all enabled and disabled plugins installed on your Mattermost server. Pass --v2 to include Plugin v2 runtime diagnostics (mode, runtime, DB tier, endpoints, health).

::

  mmctl plugin list [flags]

Examples
~~~~~~~~

::

    plugin list
    plugin list --v2

Options
~~~~~~~

::

  -h, --help[=true|false]   help for list
      --v2[=true|false]     Include Plugin v2 runtime diagnostics (mode, runtime, DB tier, endpoints, health)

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

* `mmctl plugin <mmctl_plugin.rst>`_ 	 - Management of plugins

