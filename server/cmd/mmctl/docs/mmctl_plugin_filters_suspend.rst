.. _mmctl_plugin_filters_suspend:

mmctl plugin filters suspend
----------------------------

Suspend fail-closed hook filters for plugins (local break-glass)

Synopsis
~~~~~~~~


Immediately suspend the fail-closed hook filters, login checks and settings checks of one or more plugins via the local UNIX socket, restoring traffic even while plugin pods crash-loop. Enabling a plugin ends its suspension. Only available in local mode.

::

  mmctl plugin filters suspend [plugins] [flags]

Examples
~~~~~~~~

::

    plugin filters suspend --local com.mattermost.dlp-guard
    plugin filters suspend --local com.mattermost.dlp-guard com.mattermost.compliance

Options
~~~~~~~

::

  -h, --help[=true|false]   help for suspend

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

* `mmctl plugin filters <mmctl_plugin_filters.rst>`_ 	 - Manage Plugin v2 hook filters

