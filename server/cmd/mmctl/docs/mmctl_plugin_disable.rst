.. _mmctl_plugin_disable:

mmctl plugin disable
--------------------

Disable plugins

Synopsis
~~~~~~~~


Disable plugins. Disabled plugins are immediately removed from the user interface and logged out of all sessions. In local mode (--local), break-glass disable immediately suspends any active Plugin v2 fail-closed filters even if plugin pods are crash-looping.

::

  mmctl plugin disable [plugins] [flags]

Examples
~~~~~~~~

::

    plugin disable hovercardexample pluginexample
    plugin disable --local com.mattermost.example-guard

Options
~~~~~~~

::

  -h, --help[=true|false]   help for disable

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

