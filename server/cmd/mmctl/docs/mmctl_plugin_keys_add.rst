.. _mmctl_plugin_keys_add:

mmctl plugin keys add
---------------------

Add plugin signature public keys

Synopsis
~~~~~~~~


Add public keys used to verify plugin signatures on your Mattermost server. Each key is named after its file name, and must not already exist. Only available in local mode.

::

  mmctl plugin keys add [keys] [flags]

Examples
~~~~~~~~

::

    plugin keys add my-pk-file1.asc my-pk-file2.gpg --local

Options
~~~~~~~

::

  -h, --help[=true|false]   help for add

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

* `mmctl plugin keys <mmctl_plugin_keys.rst>`_ 	 - List plugin signature public keys

