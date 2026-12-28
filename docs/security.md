# Running Gidora safely

This is how to run Gidora so other people can reach it. Report a security problem
as [SECURITY.md](../SECURITY.md) describes.

## Before others use it

- **HTTPS.** Gidora itself speaks only HTTP. Put a proxy in front that has a certificate, and
  don't publish Gidora's own port to other computers. `compose.yaml` publishes it only to
  the computer it runs on.
- **`GIDORA_URL`.** Set it to the address that people use, such as `https://gidora.example.com`.
  Then cookies only travel over HTTPS, and browsers never use the site without it for a year.
  Links in emails also need it.
- **`GIDORA_PROXIES`.** Name your proxy's network, or
  [limits for sign-in attempts](sign-in-limits.md) can't tell visitors apart.
- **The database.** Only Gidora should reach it. If it is on another computer, add
  `sslmode=verify-full` to `GIDORA_DATABASE_URL`, so that nobody on the way can read it or
  pretend to be it.

A proxy needs little. This is all for [Caddy](https://caddyserver.com), which gets a
certificate by itself:

```
gidora.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

[Notifications](notifications.md) says what other proxies need for live updates.

## Secrets

- Give settings such as `GIDORA_SMTP_PASSWORD` in a file `.env` that only you can read
  (`chmod 600 .env`), not on the command line, where others on the computer can see them.
- Passwords and tokens for signing in are stored only as hashes. **A copy of the database
  still holds secrets that Gidora itself needs,** such as those that sign webhooks, and
  everything people wrote. Encrypt backups and keep them on another computer.
- If a secret has leaked, replace it first and look for the cause after that.

The [README](../README.md#backups) says how to back up. Try restoring a copy now and then.

## Who can do what

- Give administrator rights to few people. They see every project.
- Deactivate accounts of people who leave. That also ends their sessions and tokens.
- The administration log, under **Account → People**, shows changes to rights and refused sign-ins.

## Updates

The newest release gets fixes, and the one before it for 90 days more, as
[SECURITY.md](../SECURITY.md#supported-versions) says. Watch the repository's releases on GitHub to hear of
them, and make a backup before each update.

## Check a release

Each release is built by GitHub from the public code, which leaves a signed proof. This
fails if a file or image was made or changed anywhere else. It needs
[GitHub's command line tool](https://cli.github.com):

```sh
gh attestation verify gidora_1.0.0_linux_amd64.tar.gz --repo occupysaas/gidora
gh attestation verify oci://ghcr.io/occupysaas/gidora:1.0.0 --repo occupysaas/gidora
```

To be sure that an image stays the same, name it by the digest in the release's text:
`ghcr.io/occupysaas/gidora:1.0.0@sha256:…`.
