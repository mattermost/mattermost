.. _mmctl_import:

mmctl import
------------

Management of imports

Synopsis
~~~~~~~~


Management of imports

Options
~~~~~~~

::

  -h, --help[=true|false]   help for import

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
* `mmctl import delete <mmctl_import_delete.rst>`_ 	 - Delete an import file
* `mmctl import job <mmctl_import_job.rst>`_ 	 - List and show import jobs
* `mmctl import list <mmctl_import_list.rst>`_ 	 - List import files
* `mmctl import process <mmctl_import_process.rst>`_ 	 - Start an import job
* `mmctl import upload <mmctl_import_upload.rst>`_ 	 - Upload import files
* `mmctl import validate <mmctl_import_validate.rst>`_ 	 - Validate an import file

