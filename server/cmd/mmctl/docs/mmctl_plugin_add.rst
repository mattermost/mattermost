.. _mmctl_plugin_add:

mmctl plugin add
----------------

Add plugins

Synopsis
~~~~~~~~


Add plugins to your Mattermost server.

::

  mmctl plugin add [plugins] [flags]

Examples
~~~~~~~~

::

    plugin add hovercardexample.tar.gz pluginexample.tar.gz

Options
~~~~~~~

::

  -f, --force[=true|false]   overwrite a previously installed plugin with the same ID, if any
  -h, --help[=true|false]    help for add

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

