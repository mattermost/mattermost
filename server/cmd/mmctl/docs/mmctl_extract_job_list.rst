.. _mmctl_extract_job_list:

mmctl extract job list
----------------------

List content extraction jobs

Synopsis
~~~~~~~~


List content extraction jobs

::

  mmctl extract job list [flags]

Examples
~~~~~~~~

::

    extract job list

Options
~~~~~~~

::

      --all[=true|false]    Fetch all extract jobs. --page flag will be ignore if provided
  -h, --help[=true|false]   help for list
      --page int            Page number to fetch for the list of extract jobs
      --per-page int        Number of extract jobs to be fetched (default 200)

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

* `mmctl extract job <mmctl_extract_job.rst>`_ 	 - List and show content extraction jobs

