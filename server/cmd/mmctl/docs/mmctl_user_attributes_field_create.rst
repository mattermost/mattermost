.. _mmctl_user_attributes_field_create:

mmctl user attributes field create
----------------------------------

Create a User Attributes field

Synopsis
~~~~~~~~


Create a new User Attributes field with the specified name and type.

::

  mmctl user attributes field create [name] [type] [flags]

Examples
~~~~~~~~

::

    user attributes field create "Department" text --managed
    user attributes field create "Skills" multiselect --option Go --option React --option Python
    user attributes field create "Level" select --attrs '{"visibility":"always"}'

Options
~~~~~~~

::

      --attrs string           Full attrs JSON object for advanced configuration
  -h, --help[=true|false]      help for create
      --managed[=true|false]   Mark field as admin-managed (overrides --attrs)
      --option strings         Add an option for select/multiselect fields (overrides --attrs, can be repeated)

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

* `mmctl user attributes field <mmctl_user_attributes_field.rst>`_ 	 - Management of User Attributes fields

