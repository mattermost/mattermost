.. _mmctl_import_list:

mmctl import list
-----------------

List import files

Synopsis
~~~~~~~~


List import files

Examples
~~~~~~~~

::

   import list

Options
~~~~~~~

::

  -h, --help[=true|false]   help for list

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

* `mmctl import <mmctl_import.rst>`_ 	 - Management of imports
* `mmctl import list available <mmctl_import_list_available.rst>`_ 	 - List available import files
* `mmctl import list incomplete <mmctl_import_list_incomplete.rst>`_ 	 - List incomplete import files uploads

