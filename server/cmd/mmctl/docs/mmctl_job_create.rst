.. _mmctl_job_create:

mmctl job create
----------------

Create a new job

Synopsis
~~~~~~~~


Create a new job of the given type. Use --data to pass type-specific options as key=value pairs.

::

  mmctl job create [type] [flags]

Examples
~~~~~~~~

::

    job create ldap_sync
  	job create data_retention
  	job create message_export --data batch_size=1000

Options
~~~~~~~

::

      --data stringToString   Comma-separated list of key=value pairs passed to the job as type-specific options (default [])
  -h, --help[=true|false]     help for create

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

* `mmctl job <mmctl_job.rst>`_ 	 - Management of jobs

