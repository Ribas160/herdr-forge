# Security policy

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub's
[security advisories](https://github.com/Ribas160/herdr-forge/security/advisories/new) ("Report a vulnerability"
on the repository's Security tab). Do not open a public issue for them.

Include what you found, how to reproduce it and which version (`bin/herdr-forge --version`) and platform you used.
You will get an answer as soon as possible; fixes are released as a new version and noted in the changelog.

## Supported versions

Only the latest release gets security fixes.

## Scope

In scope, for example:

- PR or MR content (titles, descriptions, comments, image URLs, links) that makes herdr-forge send terminal escape
  sequences, write to the clipboard, run commands, or fetch something it should not.
- Requests to hosts outside the image allow-list described in the README, or anything that exposes a `gh` or
  `glab` token.
- The install step (`scripts/install.sh`, `scripts/install.ps1`) installing a binary that does not match the
  release checksums, or the release workflow publishing something other than what it built.
- Local files written with unsafe permissions or outside herdr-forge's config and state directories.

Out of scope: vulnerabilities in herdr, `gh`, `glab`, GitHub or GitLab themselves (report them to those projects),
and anything that requires an attacker who already controls your user account or the herdr server's environment.
