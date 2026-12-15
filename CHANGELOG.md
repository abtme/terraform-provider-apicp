# Changelog

## v0.6.0 (2026-12-15) - with apicp 0.8.7 (backup emails), 0.13.0 (per-site HTTP/2) and 0.15.0 (alias redirects)

- `apicp_web_domain`: `redirect_aliases` (apicp 0.15.0+): `true` makes every alias answer with a permanent redirect
  (301) to `https://<domain>` and the same path once the site has a certificate, so `www.example.com` sends visitors
  to `example.com`. The certificate keeps covering the aliases. Sent only when set, so older apicp sees the same
  request as before; an apicp that does not report it reads as `false`.
- `apicp_web_domain`: `http2` (apicp 0.13.0+): `false` keeps the site's HTTPS on HTTP/1.1. Left out: the site's own
  setting (HTTP/2, or HTTP/1.1 for a proxy site). Sent only when set; an apicp that does not report it reads as
  `true`.
- `apicp_system_backup_config`: `notify_emails` and `notify_on` (apicp 0.8.7+): who gets each backup run's result by
  email, and whether for `problems` (the default) or `always`. Like the other optional settings, only managed when
  set: left out keeps what the server has (set in the panel); removed from the configuration resets them (no
  addresses, `problems`).

## v0.5.0 (2026-11-28) - with apicp 0.9.0 (proxy sites), 0.10.0 (firewall address lists), 0.11.2 (plain HTTP on proxy sites)

Each new setting is sent only when it is set, so configurations that do not use them work as before with older apicp.

- `apicp_web_domain`: `proxy_port` makes the site a proxy site (apicp 0.9.0+): nginx passes every request except the
  certificate check to a service on `127.0.0.1:proxy_port`. Admin tokens only; not together with `php_version` or
  `node_version`. `php_version` also lists 8.5 and 8.6.
- `apicp_web_domain`: `http_redirect` (apicp 0.11.2+): `false` on a proxy site serves plain HTTP too instead of
  redirecting it to HTTPS (the service gets `X-Forwarded-Proto: http`). Admin tokens only; `false` without
  `proxy_port` is refused at plan time; removing `proxy_port` resets it to `true`. An apicp that does not report it
  reads as `true` (it always redirects).

- New resource `apicp_firewall_list`: a named set of addresses used by name from accept rules and restrictions;
  changing it updates every user in place (`PATCH`), apicp refuses to delete or rename one in use.
- `apicp_firewall_rule`: optional `list`, an address list or a built-in template such as `ovh-monitoring` (accept rules
  only; a rule with only a list never applies to anywhere). Sent only when set.
- `apicp_firewall_restriction`: optional `lists`; `sources = []` with lists means "from my lists only". Sent only when
  set, so older apicp sees the same request as before (`sources` is now sent as `[]` rather than `null` when empty).

## v0.4.0 (2026-10-31) - with apicp 0.8.5 (mailbox tokens)

- `apicp_account_token`: `mailbox_id` pins the token to one mailbox of the account (apicp 0.8.5 or later), with scopes `mailbox:read` and/or `mailbox:write`; it is sent only when set, so older apicp sees the same request as before.

## v0.3.0 (2026-10-26)

### apicp_mail_domain: compression defaults to zstd level 3

- `compression` left out is now `zstd` (was `off`), and `compression_level` left out is the method's own default
  (zstd 3, gz 6, bz2 9; 0 for lz4 and off). Upgrading from v0.2.0: a domain whose configuration leaves compression
  out and whose server has it off now plans `off -> zstd` (new mail is stored compressed; mail already stored is not
  changed). Set `compression = "off"` to keep such a domain uncompressed. Creating a mail domain on an apicpd before
  v0.8.0 now needs `compression = "off"`.
- apicp's level 0 ("the method's default") and that default count as the same level: a domain apicp or the CLI set
  to zstd at level 0 plans no change against a configuration with level 3 or none, and the other way round.

## v0.2.0 (2026-10-26) - with apicp v0.7.0 (per-domain backups) and v0.8.0 (a relay per mail domain, stored-mail compression)

The backup changes below need apicp v0.7.0 or later; the relay and compression changes need v0.8.0.

### apicp_mail_relay (new)

- One outbound relay (smart host) of a node: `node_id`, `name`, `host`, `port`, optional `username`/`password`
  (together or neither; write-only, as on `apicp_smtp_relay`), `default`, `skip_check`. apicp v0.8.0 lets a node
  have several relays: the default one carries all outgoing mail, and a mail domain whose `relay_id` names another
  relay sends through that one (mail whose envelope sender is in the domain; bounces and every other sender use the
  default).
- All relays of a node share Postfix's one TLS setting, so a relay a mail domain uses has no login and is not on
  port 465 (apicp refuses it; logins stay possible on the default relay).
- A node with relays always has exactly one default, and its first relay is it. `default` left out shows what apicp
  has; `default = false` on the node's first relay is an error after apply (the relay is saved and in state), and
  apicp refuses `false` on the default relay. To move the default, set `default = true` on another relay.
- apicp connects to a relay from the node before saving it (an SMTP greeting and STARTTLS); `skip_check = true`
  saves one that is not reachable yet.
- Every update sends all arguments, the password included: apicp only sends a stored password to the host and port
  it was given for, so a new host or port needs it again. `default` is only sent when set.
- Deleting fails with apicp's answer (409) while mail domains use the relay, for the node's only relay, and for the
  default while other relays exist. So destroying every relay of a node with this resource stops at the last one:
  remove it with `apicp_smtp_relay`'s destroy (apicp's single-relay DELETE, the one call that removes the last
  relay) or `terraform state rm`.
- Import: `node_id/relay_id`.
- On an apicpd before v0.8.0 creating one is an error saying so.

### apicp_smtp_relay

- Documented as the node's default relay. It keeps working against apicp v0.8.0 (the single-relay routes are the
  default relay there). New optional `skip_check` (apicp v0.8.0 connects to a relay before saving it; older apicpd
  ignores the field). Destroying it still removes the node's last relay; it is refused while mail domains name the
  default relay or the node has other relays. Do not also manage the same node's default with an
  `apicp_mail_relay`.

### apicp_account_backup

- One backup can now be several archives: with per-domain backups apicp makes the account's settings archive
  plus a web and a mail archive per domain. New computed `backups` (each archive's `id`, `scope`, `domain`,
  `name`, `size_bytes`, `verified`, `verify_error`) and `run_id`.
- `backups[*].verified` is apicp's restore check of that archive (apicp v0.7.0 checks one-off backups too, when
  the server's `verify` setting is on), refreshed from the backup list on every read, not only at create; null
  when it was not checked or the apicpd does not report it. New `backups[*].verify_error` says why a check failed
  (a computed attribute of each archive, so no new top-level argument).
- `run_id` is the `batch_id` apicp v0.7.0 records on every archive of a "back up now" run (the same ID as the
  run). When the server reports batch IDs, the backup is every archive of the account with that batch ID; on
  older apicpd, and for archives made before batch IDs, it is the archives named in state, as before.
- `id` and `created_at` are those of the first archive (the settings archive); `size_bytes` is the size of all
  archives together. On an apicpd with one archive per account nothing changes: `backups` lists that archive.
- Destroying deletes every archive of the backup. Archives removed on the server (retention) drop out of
  `backups`; the resource is gone once none is left.
- Warnings about what an archive could not capture in full are shown after apply.
- A run that fails part way is an error, and on apicp v0.7.0 nothing of it is left: apicp deletes the archives
  it had made (`removed` in the run), so nothing goes into state. A part apicp could not delete stays on the
  server marked incomplete (apicp does not restore it) and is named in the error.
- A run whose archives were all made but failed apicp's restore check keeps them on the server
  (`verified = false`, with `verify_error`). Creating is then an error naming the archives that failed, and every
  archive the run left (this case, or incomplete leftovers above) is saved in state with the error, so Terraform
  marks the resource tainted: the next apply deletes those archives and takes a new backup, destroying deletes
  them, and `terraform untaint` keeps them.
- Import also takes `account_id/bkp_a,bkp_b,...` (the archives of one backup) and `account_id/arun_...` (every
  archive of a run). On apicp v0.7.0 the run's archives are found by `batch_id` in the backup list, so this works
  after apicp has pruned the run's status (it keeps an account's latest 10); older apicpd still needs the run.
  Archives of a failed run that are marked incomplete import with a warning; a run still going is refused.
  `account_id/backup_id` still works.

### apicp_system_backup_config

- New optional `backup_unit` (`domain` or `account`) and `verify` (the restore check after each run), and
  computed `encryption_warning` and `last_run_warnings`.
- Only the settings in the configuration are written: on apicp v0.7.0 the provider uses
  `PATCH /v1/system/backup-config` with `enabled`, `destination` and the optional arguments that are set. A
  setting left out keeps what the server has saved (from the panel or `apicp backup configure`); removing an
  argument from the configuration puts that setting back to the server's default. Values read from the server
  are never written back (GET shows effective values, and saving them pinned `encrypt = false` on servers that
  got a key later).
- A warning is shown when the server has an encryption key but writes unencrypted backups, unless the
  configuration sets `encrypt = false`.
- `compress`, `encrypt`, `verify` and `backup_unit` set in the configuration are refreshed from the server, so a
  change made elsewhere shows as drift; settings the configuration leaves out stay null in state.
- Destroying sends only `enabled = false`; every other setting stays as it is.
- `retention` no longer defaults to `0`: left out, it keeps (and shows) the server's value. A configuration
  that relied on the default to reset retention to 0 must now set `retention = 0`.
- Older apicpd (no PATCH): the whole config is replaced with `PUT` as before, except that `retention`, when left
  out, keeps the server's value; `backup_unit` and `verify` are refused there with an error, before anything is
  sent. The `PUT` body holds only `enabled`, `destination`, `retention` and the optional `format`, `compress`,
  `encrypt`, `schedule_time`, `schedule_days`, `timezone` that are set - never a value read from the server.
- apicp v0.7.0 answers 422 to a setting it does not know (a provider newer than the server) on `PUT` and `PATCH`
  instead of ignoring it: that is now an error naming the argument ("this apicpd does not support ...; upgrade
  apicpd or remove the argument"), and no fallback is tried.

### apicp_database

- New optional `vhost_id`: links the database to the website that uses it, so it is backed up and restored with
  that website. Changing it only changes the link (`PATCH /v1/databases/{id}`, no replacement); `""` removes it;
  left out, the server's link (set by the importer or `apicp db link`) is kept and shown. On an apicpd without
  database links, create warns that the link was not made and an update is a clear error.
- Create sends only `engine`, `name` and (when set) `vhost_id`; an update sends only `vhost_id`. apicp v0.7.0's
  422 for a field it does not know reads as such, naming the argument, instead of as a refused link.

### apicp_account

- apicp's refusals read better: a name another account already has (409, names are unique ignoring case) says
  so and how to import that account; an invalid request (422), such as a parent of the wrong tier, explains the
  admin -> reseller -> user hierarchy.

### apicp_mail_domain

- New optional `relay_id`: the relay the domain's outgoing mail goes through (`""` = the server's default relay).
  Left out, the relay is left as it is on the server and the state shows the server's value (like
  `apicp_database.vhost_id`). Only sent when set (create) or changed (update), so configurations without it keep
  working on older apicpd. Setting it needs an admin account's token; the relay must have no login and not be on
  465, unless it is the default relay itself.
- On an apicpd before v0.8.0 (which ignores the field) a `relay_id` is an error naming the version; a domain created
  that way is kept in state, so Terraform replaces it on the next apply.

- New optional `compression` (`off`, the default, `zstd`, `lz4`, `gz`, `bz2`) and `compression_level` (`0`, the
  default, is the method's own default): how new mail of the domain is stored, through Dovecot's mail_compress
  plugin. Checked before anything is sent (unknown methods, xz, levels out of range, a level for lz4 or off);
  apicp itself refuses a method the server's Dovecot cannot write. Needs apicp v0.8.0: on an older apicpd, `off`
  works as before (nothing is sent) and any other method is an error after create (the domain is kept in state)
  or update.
- Compression is sent on update only when it changes: apicp refuses a compression change (409) while a
  compress-existing or decompress-existing job of the domain runs, and changes to the other arguments still go
  through then.
- New computed `compressed_mail`: some of the domain's stored mail may be compressed (apicp backups store it
  decompressed).
- Compressing or decompressing the mail already stored is a one-off job (`apicp mail compress-existing`,
  `decompress-existing`, the panel), deliberately not a resource.

### apicp_mail_settings

- New computed `compression_methods`: what the server's Dovecot can write for stored-mail compression (empty while
  compression is unavailable, and on apicp before v0.8.0). Compression itself is set per mail domain; there is no
  server-wide default.
- apicp v0.8.0 answers 422 to a mail settings field it does not know; the provider sends only the two it has
  always sent.
