# Changelog

All notable changes to Semaphore EX are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versions use the
`vX.Y.Z-ex.N` scheme: `X.Y.Z` is the upstream Semaphore UI line the release is
based on, `N` is the fork release number, which continues across upstream lines.
Release candidates append `-rcM`
and share the section of their final tag.

`task release:notes` copies the section of the tag being released into the GitHub
release, so every release needs its section here before the tag is pushed.

## [Unreleased]

## [v2.20.26-ex.2.1.12] - 2026-12-24

Based on upstream Semaphore UI release v2.20.26. Includes the reviewed direct
project secret reads, credential deletion and dialog changes, inventory path
validation, and release dependency security updates.

### Upgrade notes

- EX migration `2.20.18-ex1.6` adds the tables
  `global_secret_storage_secret_project` and `project__environment_storage_secret`.
- `DELETE /api/global-credentials/{id}` now requires `confirm_name` with the
  credential's current name and deletes its grants in the same step; the
  credential no longer has to be disabled first. New routes:
  `GET /api/global-credentials/{id}/dependents`,
  `GET /api/project/{id}/global-secret-sources` and
  `GET /api/project/{id}/global-secret-sources/{provider_id}/browse`.
- Variable Group `credentials` entries can carry `secret` (a storage secret
  reference) with `credential_id` 0. Key Store keys accept
  `source_storage_type: global`.
- Creating a task through the API ignores client-supplied `schedule_id` and
  `integration_id`.

### Security

- Validate file inventory paths on create, update and execution using both POSIX
  and Windows interpretations. Absolute paths and repository escapes are rejected.
  Select a local repository and a relative inventory path for files on the server.
- Enforce `dirs.repos` for local template and inventory repositories before local
  and container preparation, while ignoring inactive inventory repository links.
  The check is lexical and does not provide filesystem or symlink isolation.
- Omit global secret-storage key references from project backups. Restored keys
  remain empty placeholders until an authorized user binds them again.
- Update Go to 1.26.12, x/net to 0.64.0 and OpenTelemetry to 1.47.0, with required
  transitive updates, to address reachable dependency advisories.
- Update axios to 1.22.0, Vue I18n to 11.4.22 and Vite to 8.3.7.

### Added

- A global secret storage can grant projects direct secret reads, each limited
  to scopes inside the storage's own. In a granted project, Variable Groups and
  Key Store keys pick a secret straight from the storage in the secret browser,
  without one global credential per secret. Tasks read it at dispatch for a
  person allowed to consume granted credentials; schedules, integrations and
  Key Store keys only where the grant allows unattended use.

### Changed

- Deleting a global credential lists its grants and the Variable Group
  references it leaves broken, asks for its name and removes the grants with
  it. The references stay, are marked as broken in the Variable Group and
  block a task until a credential is chosen again.
- Every dialog built for the fork uses the upstream dialog frame: icon and
  close button in the title, text buttons, translated text and errors shown in
  the dialog.

### Fixed

- A rerun of a task stayed waiting forever because it carried the earlier
  task's end time and runner assignment.

- Preserve existing narrower project secret scopes when editing their global
  storage, without widening grants after a connection scope is removed.
- Keep failed credential-deletion previews inside the confirmation dialog and
  prevent deletion until the preview has loaded.
- Port upstream inventory validation guidance and alert spacing to the fork UI.
- Refresh production third-party attributions using the full-product Go workspace.

## [v2.20.24-ex.2.1.11] - 2026-11-16

Based on upstream Semaphore UI release v2.20.24. Secret stores are browsed by
name instead of typed by identifier, global connections cover Vault and OpenBao
as well as Infisical, and project Infisical storages supply Key Store values.

### Upgrade notes

- No database migration, no removed configuration key and no changed existing
  API route. New routes: `/api/global-secret-storage-drafts/test` and `/browse`,
  `/api/global-secret-storages/{id}/test`,
  `/api/global-credential-providers/{id}/browse`, and
  `/api/project/{id}/secret_storages/{id}/identity` and `/browse`.
- `GET /api/global-credential-providers` reports each source's real type and a
  new `source` field (`database` or `configuration`).
- A global connection can no longer take a `SEMAPHORE_` environment variable as
  its credential. Changing the address, CA certificate, namespace,
  authentication, client ID or organization of a global connection, or allowing
  remote runners, requires entering the credential again.
- Configuration-file global credential providers named `storage-<number>` are
  shadowed by database connections with that ID; rename such providers.

### Added

- Secret stores are browsed instead of typed. Forms list Infisical projects,
  environments, folders and secrets, and Vault/OpenBao mounts, folders, secrets
  and fields by name, with a breadcrumb, search and manual entry as a fallback.
  This covers global connection scopes, global credential references, Key Store
  keys from a storage and managed sync targets. Listings never carry values.
- Connection tests report who a connection acts as, or what to fix, next to the
  button; global connections can be tested before they are saved.
- Global Vault and OpenBao connections under Administration > Global secret
  storages, with token, AppRole or Kubernetes authentication and mount-and-folder
  scopes. Providers from the configuration file are listed read-only.
- Key Store keys can read their value from a project Infisical storage once
  the storage's "Supply Key Store values" option is on; it is off for existing
  storages.

### Changed

- Changing the address, CA certificate, authentication or remote-runner access
  of a global connection requires entering its credential again.
- Key Store versions use an "always read the latest version" switch instead of
  the number 0, and the credential source choice wraps on phones.

## [v2.20.24-ex.2.1.10] - 2026-11-15

Based on upstream Semaphore UI release v2.20.24. Passwords, license keys and
other secrets can now be configured once for the whole server and passed to any
task, with Infisical as a source.

### Added

- Variable Groups reference global credentials granted to their project, as an
  extra variable or an environment variable. Tasks receive the value at
  dispatch, locally and on runners; it never becomes a command-line argument
  and is redacted in the task log. Terraform and OpenTofu receive extra
  variables as `TF_VAR_<name>`.
- Global Infisical connections under Administration > Global secret storages.
  A global credential can read one secret from a connection, limited to the
  project, environment and folder scopes an administrator sets. A connection
  can also carry PAM SSH routes for selected projects; its machine identity
  reaches remote runners only when the connection allows it.
- Grants have a new operation, *schedules and integrations*, that lets tasks
  without a starting user consume a credential. The user who last saved the
  schedule or integration answers for it and must be active and allowed to
  consume; any later change by someone else ends that responsibility.

### Upgrade notes

- Migrations `v2.20.18-ex1.4` and `v2.20.18-ex1.5` add the Variable Group
  references, the credential principals of schedules and integrations, and the
  global secret storages.
- Unattended use is off for every existing grant. Schedules and integrations
  that should receive a credential need the new grant operation and a save by a
  user allowed to consume it.
- Variable Group references are not part of project backups.

## [v2.20.24-ex.2.1.9] - 2026-11-15

Based on upstream Semaphore UI release v2.20.24. A usability overhaul of
administration, directory sign-in and project permissions, checked with
first-time users on seven everyday tasks.

### Upgrade notes

- Directory (LDAP) sign-in now admits only people who match an enabled group
  mapping. An active provider without one keeps working for administrators with
  local accounts, but directory users are refused until a mapping exists:
  create one under Administration > Group mappings before or right after the
  upgrade. People who lose every mapping lose their managed roles, sessions and
  API tokens at the next reconciliation.
- Project permissions are split per resource type and action (templates,
  inventories, repositories, keys, variable groups, schedules, integrations,
  views). Migration `v2.20.18-ex1.3` gives every existing role the equivalent
  set, so no assignment gains or loses access, and its rollback restores the
  original masks. The permission IDs `project.resources.view` and
  `project.resources.manage` are retired; role writes that use them are refused.
- API responses with a project permission mask also carry `permission_ids`, and
  role writes accept them. Masks now use bits beyond 2^53, which JavaScript
  numbers cannot hold exactly: browser clients should use `permission_ids`.
- The built-in Guest role no longer includes "approve workflows".
- Changing a password ends the user's other sessions.

### Added

- An Administration area with its own sections (users, roles, authentication,
  group mappings, notifications, audit, credentials, workflows, runners,
  cluster, tasks, system information). Settings left the System information
  dialog, which now only shows information.
- LDAP setup in five numbered steps with Active Directory and OpenLDAP presets,
  a test that reports each stage and the reason of a failure, and directory
  group search for mappings.
- User deactivation and reactivation; deactivated users cannot sign in, use API
  tokens or act through integrations.
- A role matrix (resource type by action), grouped permission summaries, and an
  effective permissions view that names the granting roles.
- The task summary names the reason when a task failed before any host
  reported a result, and the activity feed can be filtered by person.

### Changed

- Test alerts report per channel whether they were delivered, failed, or are
  not configured, and name the server settings to set.
- New schedules start at a daily time instead of every minute and preview their
  next runs.
- The execution review names the selected keys and leaves out "None" keys.
- Two-factor login policy, TOTP enrollment and recovery codes are clearer, with
  the secret shown as text.
- Status colours and controls meet WCAG 2.2 AA on the overhauled pages.

### Fixed

- Group mapping apply no longer fails because one directory user has no account.
- Template grants no longer widen to permissions on other resource types.
- The last-administrator and TOTP recovery checks no longer count deactivated
  administrators.
- Test alert failures no longer echo webhook URLs or tokens.
- Missing Galaxy requirements are logged once instead of once per path.

## [v2.20.24-ex.2.1.8] - 2026-11-13

Based on upstream Semaphore UI release v2.20.24. From this release on, the fork
integrates final upstream releases instead of upstream `develop`; this release
also contains upstream `develop` work up to 2026-11-11 that upstream has not
released yet.

### Upgrade notes

- The `process` configuration section (`user`, `uid`, `gid`, `chroot`,
  `no_new_privs`, `app_namespaces`) is no longer supported. A configuration that
  still sets it stops the server at startup with a message naming the settings.
  Tasks now run with the privileges of the Semaphore process; restrict that
  process through its service unit or a non-root container user, then remove
  the settings.
- New project tasks reject survey answers the template survey does not declare,
  and secret answers sent in the clear environment, with HTTP 400. API clients
  that pass extra variables through `environment` must declare them in the
  template survey.
- The environment variable for `auth.max_session_life_hours` is now
  `SEMAPHORE_SESSION_MAX_LIFE_HOURS`; `SEMAPHORE_AUTH_MAX_SESSION_LIFE_HOURS`
  still works when the new name is unset. The new
  `auth.session_inactivity_hours` (`SEMAPHORE_SESSION_INACTIVITY_HOURS`) sets
  how long an unused session stays valid; the default is seven days.

### Added

- `read_project` permission and object-level read grants: lists, task logs,
  live task updates, events and workflows show only what a member may read.
- Workflow permissions: workflow verbs in roles, per-workflow role grants with a
  Permissions tab, and effective permissions in the API. Backups write format
  version 4 and carry workflow grants.
- Workflow approval audit events.
- LDAP group search at sign-in for group-to-role mappings, with paged search
  and case-insensitive uid matching.
- Runner cache that keeps runner state across HA nodes, with authoritative
  revocation.
- `tools/releaseline` reports the newest upstream release, whether `develop`
  contains it, and the next EX release tag.

### Changed

- The web interface runs on Vue 3.5 and Vuetify 4, built with Vite 8 and tested
  with Vitest; screens keep their previous look.
- Upstream maintenance merges final upstream release tags, and the daily sync
  automation publishes the EX release after a new upstream release passed CI
  ([ADR 0060](https://github.com/freefair/semaphore-ex/wiki/ADR-0060-Release-Based-Upstream-Sync)).
- Telegram alerts are more compact and name the schedule as author.
- Local task processes inherit the service identity; task-private SSH resources
  and cancellation are preserved.

### Fixed

- Survey defaults of mixed types keep their value in the API schema.
- Template, vault and state screens behave correctly for members without read
  permission.

### Security

- Survey answer validation for new tasks (upstream v2.20.24).
- `PUT /users/{id}` requires the current password for a password change
  (GHSA-3gg5-457g-m9cg).
- Regression coverage for cross-project repository creation
  (GHSA-q9cq-8j9q-r93m) and vault reparenting (GHSA-ffp6-w57q-758q).
- Built with Go 1.26.11 for the `net/http` server crash GO-2026-6859.
- go-jose 4.1.6 and follow-redirects 1.16.2.

## [v2.20.16-ex.2.1.7] - 2026-11-01

### Changed

- The release version now names the upstream Semaphore UI line the product is
  based on: 2.20.16 (upstream `v2.20.16-beta9` and later commits). The fork
  releases up to v2.20.0-ex.2.1.6 kept the 2.20.0 label after the upstream base
  had moved on. The EX release number continues across upstream lines. The
  product content matches v2.20.0-ex.2.1.6. Packages (`2.20.16~ex.2.1.7`) sort
  above `2.20.0~ex.2.1.6`, so apt and dnf upgrade normally.

## [v2.20.0-ex.2.1.6] - 2026-10-31

### Added

- Optional Infisical PAM routing for SSH of local-executor tasks: a per-task
  broker opens PAM sessions for configured host routes, and the execution
  review lists the routed hosts before a task starts.
- `semaphore client` manages a running server over its REST API with an API
  token: projects, templates, tasks, inventories, repositories, keys,
  variable groups, schedules, views, runners and users, with table, JSON and
  YAML output and documented exit codes.
- String access keys hold a single secret value and can authenticate token,
  HMAC, GitHub and Bitbucket integrations.
- Project restore imports Semaphore UI format 2 backups. Template permissions
  of roles the file does not define are reported, and the restore dialog
  assigns them to a chosen role.
- Projects can have several roles per member; workflow surveys, OIDC role
  mappings, workflow integrations, global roles, Redis Sentinel and integer
  HTTP listen ports are available.
- Release executables come with CycloneDX software bills of materials.

### Changed

- A failed project restore or project setup deletes the new project again
  instead of keeping a partial project. Schedules are restored last.
- A template accepts one permission entry per role.
- The API rejects unknown access key types, and integrations reject an auth
  secret that does not fit their authentication method.
- Every local task uses its own SSH control path, so tasks no longer reuse
  each other's multiplexed SSH connections.
- User metadata, preferences and system information load in parallel.

### Fixed

- Workflow survey arrays keep their shape in API responses.
- The API client's debug trace masks String key values and created API tokens.

### Security

- Builds use Go 1.26.10, which distrusts compromised intermediate certificates
  in `crypto/x509` (GO-2026-6809, reachable through LDAP TLS).
- The web frontend ships `follow-redirects` 1.16.2 (GHSA-q3jh-wrc6-jgq8,
  GHSA-8r9p-f939-6h3c, GHSA-mrwp-f3q8-3g9p).
- `semaphore client` drops terminal control sequences from task logs and
  table output except colours, writes backup files with mode 0600 even when
  they already exist, and masks every password, token and secret field in its
  debug trace.

## [v2.20.0-ex.2.1.5] - 2026-10-16

### Added

- Workflow revisions, input mappings and output views preserve immutable run
  definitions and carry workflow context through task execution. Validated task
  outputs reach downstream nodes across local and remote executors.
- An administrator audit browser supports filtering, pagination and JSON export.
  Canonical events cover authentication, permissions, resources, credentials,
  task execution and runner lifecycle. Configurable retention and Syslog/Splunk
  HEC delivery include durable export cursors and backlog metrics.
- Repository monorepo mode shares a checkout across templates. Repository path
  suggestions and shallow browsing simplify template setup while preserving
  manually entered paths and project access controls.

### Fixed

- Access-key API responses always include the Boolean fields `empty` and
  `synchronized`, including `false`, so clients can distinguish explicit values
  from absent fields.
- Task dialogs use the available desktop width and show execution review beside
  the inputs. Routine provisional runner placement no longer appears as a
  permanent warning, and Terraform defaults are distinguished from run-time
  override prompts.
- Remote task completion preserves status and validated outputs across concurrent
  progress, cancellation and confirmation updates. HA recovery retains complete
  schema identities and fences stale runner assignments.
- Runner preparation failures remain failures; cancellation retains its separate
  outcome and stops work through the existing cancellation path.
- Templates remain usable with scoped template permissions when the user cannot
  read repositories. Inventory and repository execution policies stay consistent
  across previews, snapshots and remote execution.
- Private Galaxy dependencies retain repository and host-mapping credentials
  across local, remote and container execution. Repository URL credentials are
  redacted from task logs.
- Concurrent static inventories use isolated files. Ansible secret extra-vars
  use per-task Vault delivery, while unsafe-value handling applies only to Jinja
  data that requires it.
- Workflow inputs reject forged task fields and unsafe expression injection.
  Secret-storage deletion preserves atomic credential cleanup and scoped
  reference checks on all supported database dialects.

### Changed

- Release builds use Go 1.26.9 and `golang.org/x/net` v0.60.0 to address the
  reachable Go advisories identified by the release dependency checks.
- Updated the upstream integration while preserving independent upstream and EX
  migration histories, full-product permissions and workflow execution contracts.
- Removed vulnerable frontend dependency paths through compatible dependency
  overrides and refreshed third-party license attribution.
- HA fault verification keeps a killed owner offline during runner recovery and
  records actual task/attempt results. Existing recovery limits and uniqueness
  assertions remain enforced.

## [v2.20.0-ex.2.1.4] - 2026-09-25

### Fixed

- Inventory refreshes on Build templates no longer allocate build versions or
  trigger autorun deployments. Refresh tasks cannot be used as deployment builds;
  version numbering and build selection retain access to older real builds.
- Local SSH host and URL mappings can authenticate through their dedicated agents
  when task-specific SSH keys are also configured. Container mappings preserve
  inventory fallback keys and do not consume the task identity routing limit.
- Container mappings accept the same host names as the API, including mixed-case
  names and underscores. URL mappings no longer cause false conflicts for
  repositories without an explicit SSH identity.
- Credential redaction preserves public login names and structured inventory
  results while continuing to hide passwords, private keys and passphrases.
- Local inventory resolution respects configured process-user ownership without
  weakening resolver file permissions.

## [v2.20.0-ex.2.1.3] - 2026-09-25

### Added

- Inventory detail pages show resolved host membership. The project Hosts view
  supports search, inventory filtering and grouping, with per-host task history,
  execution timestamps, trigger information and task output.
- Inventory membership refreshes during normal Ansible runs and through an
  explicit refresh task. Failed refreshes retain the last complete snapshot;
  remote runners must advertise support before accepting refresh-only tasks.
- Project host and repository URL mappings select credentials for Git operations,
  nested dependencies and Ansible SSH connections. Mappings participate in
  project backup and restore, key-reference checks and executor configuration.

### Fixed

- Inventory links in resource-reference dialogs open a supported detail route.
- Direct Terraform task options reach execution review and start requests.
  Confirmation decisions survive concurrent runner progress and HA updates.
- Rerun parameter edits no longer mutate the original task's nested data.

### Changed

- Release workflows reuse successful CI for the exact commit and build signed
  packages, server images and runner images in parallel. Stable image aliases
  advance only after all artifacts succeed; Beta dry runs are optional diagnostics.

## [v2.20.0-ex.2.1.2] - 2026-09-23

### Fixed

- Task dialogs display the execution review automatically when opened and refresh
  it after input changes. One Run click starts the reviewed task; Run stays
  disabled while a current review is loading, failed or denied.
- Normal heartbeats from healthy runners no longer invalidate execution reviews.
  Actual availability, placement and policy changes remain checked before enqueue.
- Obsolete preview responses cannot replace a newer review or restore a closed
  dialog. Failed previews provide an explicit Retry action.
- Log selection excludes timestamps, and schedule timezone alerts can be dismissed
  consistently.
- Database migration compatibility preserves the upstream event-backup cleanup.

### Added

- HMAC-SHA512 authentication for incoming integration webhooks.

## [v2.20.0-ex.2.1.1] - 2026-09-22

### Added

- Project-owned task groups with explicit project sharing, independent management
  permissions, concurrency limits and runner constraints. Templates select one
  or more existing groups through a searchable catalog.
- Atomic group admission across server nodes: queued tasks reserve no partial
  set of groups, and every selected group's capacity and runner restrictions apply.
- API access to configured runtime-secrets lifecycle metadata.

### Fixed

- Terraform, OpenTofu and Terragrunt respect backend state locking during init,
  plan and apply. Cancellation requests graceful shutdown without automatic
  SIGKILL and waits for process exit and state unlock.
- Protected local and remote tasks retain group capacity while stopping, including
  cancellation during confirmation, cross-node progress races and delayed unlocks.
- Contradictory group and template/inventory runner policies are rejected;
  temporarily unavailable compatible runners remain a waiting condition.
- Group policy updates, template memberships and deletion checks share atomic
  validation. Shared groups use their owning project's mutation permissions.
- Upstream SSH key generation changes preserve EX key creation, rotation and
  public-key display contracts.

### Changed

- Upstream and EX migrations use independent registries, SQL directories and
  history tables. Existing mixed-history EX databases require an operator-managed
  migration; automatic adoption is not included.
- Product documentation is maintained directly in the GitHub Wiki, without a
  local documentation checkout or generation pipeline.

## [v2.20.0-ex.2.1] - 2026-09-20

### Fixed

- Git over SSH emits a single `ssh` executable with the default `no` host-key
  policy, restoring repository clones affected by a duplicated command prefix.
- Git SSH commands use `known_hosts` under `tmp_path` when `yes` or `accept-new`
  is selected without an explicit file. Both repository and task commands retain
  the selected policy and quote configured paths consistently.
- Task cancellation stops local process groups, prevents commands from starting
  after cancellation, and finalizes gracefully stopped jobs. Terraform execution
  stops after a cancelled plan, and output draining is bounded.
- Process-group and audit retry regressions no longer depend on scheduler or TLS
  handshake timing.

### Changed

- Release image caches stay with published server and runner images instead of
  consuming the shared GitHub Actions cache quota.
- Updated upstream SQLite, OpenAI client, dotenv and formatting dependencies.

## [v2.20.0-ex.2] - 2026-09-19

### Added

- Task-scoped SSH agents offer the template Repository key alongside the
  Inventory SSH key. Requirements installation and nested Git commands can use
  the Repository identity for private collections, modules and dependencies.
- Additional SSH keys can be selected through project defaults, always-included
  keys, template overrides and authorized per-run overrides. Migration `2.20.71`
  persists these bindings; execution snapshots and project backups retain them.
- Automatic SSH host selection works on local, remote and container runners.
  Host lists are optional below five distinct public-key identities and required
  from five onward; explicit host lists apply at every size.
- Encrypted Terraform HTTP state with workspace aliases, credential bindings,
  append-only versions and durable locks. Migration `2.20.70` adds the backend
  tables; legacy plaintext state requires the documented vault rekey procedure.
- Provider-facing API contracts for environment storage bindings, Terragrunt
  inventories, stable API-token references and permission catalogs.

### Fixed

- Duration labels use one clock reference so rounding boundaries, such as
  90 seconds becoming two minutes, remain stable during rendering.
- Documentation builds preserve distinct route contexts when generated route
  hashes collide, including the German GitHub Pages deployment.
- Terraform backend aliases are resolved only when backend override is enabled;
  tasks using an external backend retain their configuration.
- API integration fixtures exercise Terraform state and alias operations on
  MySQL, MariaDB, PostgreSQL and SQLite, including persisted results and
  credential rebinding.

### Changed

- Upstream reference generation, documentation navigation, task logging and
  frontend dependency updates are merged while preserving the EX product
  contracts.
- Transitive build and test dependencies of the web frontend are pinned to patched versions
  through an `overrides` block; `npm audit` now reports only the documented inherited Vue 2
  findings. These overrides affect build and test tooling.
- `THIRD-PARTY-LICENSES.md` reflects the current dependency versions.

### Removed

- The unused `qrterminal` and `rsc.io/qr` Go modules.

## [v2.20.0-ex.1] - 2026-09-13

First published release of the fork.

### Upstream base

- Built on upstream `semaphoreui/semaphore` `develop` as of 2026-09-11
  (commit `9b90ea43`, between `v2.20.0-alpha2` and the upcoming `v2.20.0`),
  merged in commit `41965a6f`. Upstream migrations `2.20.4` and `2.20.5` ship as
  local migrations `2.20.68` and `2.20.69`; see `maintenance/migrations.yml`.
- Go 1.26.8 toolchain and container base images; Node 24 frontend build.

### Added

- One full-featured edition without edition selection, licensing or subscription
  quotas. `/api/info` reports `"edition": "enhanced"` together with the core and
  enhanced revisions the binary was built from.
- Runners and placement: project runner registration, lifecycle, health and
  history, reconciliation, tag-based placement, executor images, secure mode.
- Task diagnostics and secrets: task summaries, structured file logs, audit
  webhook export, debug log filtering, Vault and OpenBao runtime secrets, managed
  secret storage, TOTP and LDAP capability lifecycles.
- Workflows: graphical editor with validation, linear and conditional parallel
  runs, artifacts, parameters and overrides, triggers, approvals, reconciliation,
  versions and cross-project references, workflow RBAC and role-based approvals.
- High availability: cluster dashboard, cross-node coordination, task recovery,
  workflow progression and a resilience verification gate that runs in CI.
- Roles and identity: custom project roles, global and template roles, LDAP and
  OIDC group mapping.
- Container executors: Docker and Kubernetes executors with hardening policies.
- Governance and delivery: notification governance, PagerDuty, Opsgenie and
  ServiceNow delivery, signed webhooks.
- Credentials: global credential grants, dispatch-time resolution with audit,
  server-generated SSH keys, template search, per-schedule time zones.
- Policy controls: execution preflight, deployment windows, policy guardrails,
  artifact retention and provenance.

### Packaging

- Container images `ghcr.io/freefair/semaphore-ex` (server) and
  `ghcr.io/freefair/semaphore-ex-runner` for `linux/amd64` and `linux/arm64`,
  published with SBOM and provenance attestations.
- Archives, `deb` and `rpm` packages named `semaphore-ex`; the package conflicts
  with the upstream `semaphore` package because both install `/usr/bin/semaphore`.
  Checksums are signed with the release key in
  `deployment/packaging/semaphore-ex-release.asc`.

### Known inherited risks

- The web frontend uses Vue 2 and Vuetify 2, which are end of life upstream and
  carry open advisories (see `SECURITY.md`). A migration is an upstream project
  and not part of this release.

### Upgrade notes

- Upgrading from upstream Semaphore UI is supported along the shared migration
  history up to upstream `2.20.5`; the fork appends its own migrations after it.
  Take a database backup first. Downgrading back to upstream is not supported.
