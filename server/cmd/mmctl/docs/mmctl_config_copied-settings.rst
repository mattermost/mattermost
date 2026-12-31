.. _mmctl_config_copied-settings:

mmctl config copied-settings
----------------------------

Manage the settings copied from config into the database

Synopsis
~~~~~~~~


With the MultiAuthPolicy feature flag on, the MFA and Session Lengths settings are copied once from config into the database, and take effect from there. Changing them through the API, "config set" or a plugin changes the database; config keeps its values, so that a binary rollback or turning the flag off runs on config again. Environment variables keep overriding them.

Editing config by hand has no effect on these settings and is reported as a difference.

Options
~~~~~~~

::

  -h, --help[=true|false]   help for copied-settings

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

* `mmctl config <mmctl_config.rst>`_ 	 - Configuration
* `mmctl config copied-settings import <mmctl_config_copied-settings_import.rst>`_ 	 - Take copied settings from config into the database
* `mmctl config copied-settings show <mmctl_config_copied-settings_show.rst>`_ 	 - Show the copied settings
* `mmctl config copied-settings write-back <mmctl_config_copied-settings_write-back.rst>`_ 	 - Write the copied settings from the database back to config

