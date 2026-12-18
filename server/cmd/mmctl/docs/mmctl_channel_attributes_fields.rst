.. _mmctl_channel_attributes_fields:

mmctl channel attributes fields
-------------------------------

List the channel attributes

Synopsis
~~~~~~~~


List the channel attributes you can see, with their type, whether they are required, and their options.

Use these names and options with --attribute.

::

  mmctl channel attributes fields [flags]

Examples
~~~~~~~~

::

    channel attributes fields
    channel attributes fields --json

Options
~~~~~~~

::

  -h, --help[=true|false]   help for fields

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

