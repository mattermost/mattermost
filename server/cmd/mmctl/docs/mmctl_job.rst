.. _mmctl_job:

mmctl job
---------

Management of jobs

Synopsis
~~~~~~~~


Management of jobs

Options
~~~~~~~

::

  -h, --help[=true|false]   help for job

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
* `mmctl job cancel <mmctl_job_cancel.rst>`_ 	 - Cancel a job
* `mmctl job create <mmctl_job_create.rst>`_ 	 - Create a new job
* `mmctl job list <mmctl_job_list.rst>`_ 	 - List the latest jobs
* `mmctl job show <mmctl_job_show.rst>`_ 	 - Show a job
* `mmctl job update <mmctl_job_update.rst>`_ 	 - Update the status of a job

