.. _mmctl_health_check:

mmctl health check
------------------

Report current health findings

Synopsis
~~~~~~~~


Report the findings of the server's latest health evaluation. By default only open findings and checks that couldn't run are shown.

With --packet, evaluate a Support Packet on this machine instead. No server connection is needed, and findings meant for support engineers are included.

::

  mmctl health check [flags]

Examples
~~~~~~~~

::

    health check
    health check --include-resolved --include-muted
    health check --packet mm_support_packet.zip --locale de

Options
~~~~~~~

::

  -h, --help[=true|false]               help for check
      --include-muted[=true|false]      Include muted findings
      --include-resolved[=true|false]   Include resolved findings
      --locale string                   Language of the report, as a server locale code such as de, ja or pt-BR (default "en")
      --packet string                   Path to a Support Packet zip, or the directory it was unzipped to, to evaluate without a server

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

