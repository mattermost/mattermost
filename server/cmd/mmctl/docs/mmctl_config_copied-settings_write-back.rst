.. _mmctl_config_copied-settings_write-back:

mmctl config copied-settings write-back
---------------------------------------

Write the copied settings from the database back to config

Synopsis
~~~~~~~~


Writes the database values of every copied setting into config, so that a planned binary rollback, or turning the MultiAuthPolicy flag off, runs on the latest values. Values set by environment variables are not written.

Where each server of a cluster has its own config file, run it in --local mode on every server.

::

  mmctl config copied-settings write-back [flags]

Examples
~~~~~~~~

::

    config copied-settings write-back
    config copied-settings write-back --confirm

Options
~~~~~~~

::

      --confirm[=true|false]   write to config without asking for confirmation
  -h, --help[=true|false]      help for write-back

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

* `mmctl config copied-settings <mmctl_config_copied-settings.rst>`_ 	 - Manage the settings copied from config into the database

