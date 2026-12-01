# Security policy

## Supported versions

Only the latest release receives fixes. Movio checks for updates at launch and offers a one-click update.

## Reporting a vulnerability

Please do **not** open a public issue for security problems. Report them privately with GitHub's [private vulnerability reporting](../../security/advisories/new) for this repository, or contact the maintainer through the email on their [GitHub profile](https://github.com/HasibulHasan098).

Include what you found, the steps to reproduce, the Movio version and the impact you expect. You should get a reply within a few days. Fixes are released as a new version and credited to you if you wish.

## Scope and design notes

- Movio runs entirely on your PC and has no accounts or telemetry.
- The local proxy and torrent stream server listen on `127.0.0.1` only.
- Provider scripts run in a sandboxed JavaScript interpreter with a restricted set of helpers; they have no file-system access.
- The updater downloads only from this repository's GitHub releases.
- Third-party sources are outside the project's control; add only sources you trust.
