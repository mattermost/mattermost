.. _mmctl_health_run:

mmctl health run
----------------

Run the health check now and report its findings

Synopsis
~~~~~~~~


Run the health check now, wait for it to finish, then report its findings as health check does. If a run is already pending or in progress, wait for that one instead of starting another.

::

  mmctl health run [flags]

Examples
~~~~~~~~

::

    health run
    health run --include-resolved --include-muted

Options
~~~~~~~

::

  -h, --help[=true|false]               help for run
      --include-muted[=true|false]      Include muted findings
      --include-resolved[=true|false]   Include resolved findings
      --locale string                   Language of the report, as a server locale code such as de, ja or pt-BR (default "en")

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

* `mmctl health <mmctl_health.rst>`_ 	 - Inspect workspace health findings

