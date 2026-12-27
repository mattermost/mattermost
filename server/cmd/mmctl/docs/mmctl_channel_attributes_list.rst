.. _mmctl_channel_attributes_list:

mmctl channel attributes list
-----------------------------

List the attribute values of a channel

Synopsis
~~~~~~~~


List the attribute values a channel holds.
Channel can be specified by [team]:[channel]. ie. myteam:mychannel or by channel ID.

::

  mmctl channel attributes list [channel] [flags]

Examples
~~~~~~~~

::

    channel attributes list myteam:mychannel
    channel attributes list myteam:mychannel --json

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

* `mmctl channel attributes <mmctl_channel_attributes.rst>`_ 	 - Management of channel attribute values

