# Global Infisical in projects, one-step credential delete, upstream dialogs

Requested 2026-11-18. Global credentials stay, but one per secret makes the project
pickers unmanageable; deleting one needs grants revoked and deleted one by one; the
dialogs built for the fork look different from the upstream ones.

## Decisions (Dennis, 2026-11-18)

1. **Project grant with scope.** An administrator grants a global Infisical storage to
   a project with one or more scopes (Infisical project ID + environment, optional
   folder). The project reads only secrets inside its scopes. The existing storage
   scopes (which bound delegated credential administrators) are unaffected.
2. **Both project surfaces.** Variable Groups (extra variable / environment variable)
   and Key Store keys can read a value directly from a granted global storage, chosen
   in the existing secret browser, restricted to the project's scopes.
3. **Delete in one step.** Deleting a global credential shows its grants and every
   Variable Group reference, and needs the credential's name typed in. Grants and the
   credential are deleted in one transaction. References stay in their Variable
   Groups, are shown as broken there and can be bound to another credential or
   global storage secret. A task that would use a broken reference is blocked, as
   today.
4. **Dialogs.** Every dialog built for the fork uses `EditDialog` (form dialogs:
   icon and close button in the title, text buttons) or `YesNoDialog`
   (confirmations), with translated text.

## Order

A. Delete: dependents endpoint, cascading delete with typed confirmation, broken
   references in the Variable Group form, tests.
B. Project grants of global storages with scopes: migration, repository, admin API
   and UI, browse restricted to scopes for project users.
C. Variable Group references to global storage secrets: migration, API, dispatch
   resolution, form, tests.
D. Key Store keys from a global storage: source type, serializer, form, tests.
E. Dialog alignment across all fork dialogs.
F. Gates (`tools/upstream-sync/verify.sh`), Terra security review of B–D, Codex
   review, browser verification of every changed flow (desktop and 390 px), Wiki
   and ADR, CHANGELOG.

## Out of scope

- Backups of the new references (the existing backlog item a3187e92 covers
  credential references in backups).
- Browsing for storage types other than Infisical.
