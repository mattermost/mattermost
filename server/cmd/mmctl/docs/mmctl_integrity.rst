.. _mmctl_integrity:

mmctl integrity
---------------

Check database records integrity.

Synopsis
~~~~~~~~


Perform a relational integrity check which returns information about any orphaned record found.

::

  mmctl integrity [flags]

Options
~~~~~~~

::

      --confirm[=true|false]   Confirm you really want to run a complete integrity check that may temporarily harm system performance
  -h, --help[=true|false]      help for integrity
  -v, --verbose[=true|false]   Show detailed information on integrity check results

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

* `mmctl <mmctl.rst>`_ 	 - Remote client for the Open Source, self-hosted Slack-alternative

