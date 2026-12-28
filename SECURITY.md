# Security

## Report a problem

Please do not open a public issue. Use the
[private report form](https://github.com/ribesh07/uma/security/advisories/new) and include:

- the output of `uma version` and your system
- the steps to repeat the problem
- what an attacker could do with it

You can expect an answer on that form. The problem is made public after a fix is released.

## Supported versions

Only the [latest release](https://github.com/ribesh07/uma/releases/latest) gets security fixes.

## Good to know

- uma uses `sudo` for the system package manager and for starting services.
- Database services are for development. They use simple, public passwords and accept connections
  from your own machine only. This is intended, so it is not a security problem by itself.
- `uma compose` saves the values you type in a `.env` file that only your user can read. They are
  not encrypted.
