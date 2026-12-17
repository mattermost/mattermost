.. _mmctl_export_create:

mmctl export create
-------------------

Create export file

Synopsis
~~~~~~~~


Create export file

::

  mmctl export create [flags]

Options
~~~~~~~

::

      --channel-id string                        Export only the specified channel(s) by ID. Accepts a comma-separated list. The team is inferred from each channel when --team-name/--team-id is omitted; if teams are provided, each channel must belong to one of them. Mutually exclusive with --channel-name.
      --channel-name string                      Export only the specified channel(s) by name. Accepts a comma-separated list. Requires --team-name or --team-id. Mutually exclusive with --channel-id.
  -h, --help[=true|false]                        help for create
      --include-archived-channels[=true|false]   Include archived channels in the export file.
      --include-custom-emoji[=true|false]        Include the instance's custom emoji in a team- or channel-scoped export. Custom emoji are instance-wide, so scoped exports omit them by default. Full-instance exports always include them.
      --include-profile-pictures[=true|false]    Include profile pictures in the export file.
      --no-attachments[=true|false]              Exclude file attachments from the export file.
      --no-roles-and-schemes[=true|false]        Exclude roles and custom permission schemes from the export file.
      --team-id string                           Export only the specified team(s) by ID. Accepts a comma-separated list. Mutually exclusive with --team-name.
      --team-name string                         Export only the specified team(s) by name/slug. Accepts a comma-separated list. Mutually exclusive with --team-id.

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

* `mmctl export <mmctl_export.rst>`_ 	 - Management of exports

