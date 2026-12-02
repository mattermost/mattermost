.. _mmctl_system:

mmctl system
------------

System management

Synopsis
~~~~~~~~


System management commands for interacting with the server state and configuration.

Options
~~~~~~~

::

  -h, --help[=true|false]   help for system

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
* `mmctl system clearbusy <mmctl_system_clearbusy.rst>`_ 	 - Clears the busy state
* `mmctl system getbusy <mmctl_system_getbusy.rst>`_ 	 - Get the current busy state
* `mmctl system nuke <mmctl_system_nuke.rst>`_ 	 - Destructive operations that permanently delete data
* `mmctl system setbusy <mmctl_system_setbusy.rst>`_ 	 - Set the busy state to true
* `mmctl system status <mmctl_system_status.rst>`_ 	 - Prints the status of the server
* `mmctl system supportpacket <mmctl_system_supportpacket.rst>`_ 	 - Download a Support Packet
* `mmctl system version <mmctl_system_version.rst>`_ 	 - Prints the remote server version

