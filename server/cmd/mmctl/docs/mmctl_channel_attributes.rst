.. _mmctl_channel_attributes:

mmctl channel attributes
------------------------

Management of channel attribute values

Synopsis
~~~~~~~~


Show the channel attributes defined on the server and list or set the values a channel holds.

Options
~~~~~~~

::

  -h, --help[=true|false]   help for attributes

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

* `mmctl channel <mmctl_channel.rst>`_ 	 - Management of channels
* `mmctl channel attributes fields <mmctl_channel_attributes_fields.rst>`_ 	 - List the channel attributes
* `mmctl channel attributes list <mmctl_channel_attributes_list.rst>`_ 	 - List the attribute values of a channel
* `mmctl channel attributes set <mmctl_channel_attributes_set.rst>`_ 	 - Set attribute values on a channel

