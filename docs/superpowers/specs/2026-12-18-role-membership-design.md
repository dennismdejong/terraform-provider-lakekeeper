# Role membership and role metadata design

- Issue: [#64](https://github.com/lakekeeper/terraform-provider-lakekeeper/issues/64)
- Date: 2026-12-18
- Status: proposed
- Scope: `lakekeeper_role_member` resource, `lakekeeper_role_members` and
  `lakekeeper_role_member_of` data sources, and the `lakekeeper_role` metadata /
  source-system extension.

## Intent and why

Lakekeeper roles are both assignees and scopes. A **role assignment** grants an
assignee (`user` or `role`) a grant on the role, such as `assignee` or
`ownership`. A **role membership** makes a user or role a *member* of the role,
so it inherits the role's grants on other objects (warehouses, projects,
namespaces, the server). The provider manages role assignments, but not members,
member lists or the reverse `member-of` relation.

The Management API also exposes role metadata (`ident`, `provider-id`,
`source-id`) and allows changing a role's source system. `api.Role` currently
drops those fields, so Terraform cannot read or manage them.

This change adds one membership resource, two list data sources, and additive
metadata/source-system support on `lakekeeper_role`. It also documents the
assignment-versus-membership distinction explicitly, since the two are easy to
confuse and confer different permissions.

## Goals

- Add `lakekeeper_role_member` with identity `(role_id, member_type, member_id)`
  for one direct membership edge: create, read, delete and import.
- Refuse create when the member already exists, with an import hint matching the
  assignment resources' adoption rule.
- Reconcile from the server on every path: out-of-band removals, role deletion,
  and partial failures converge; a failed read never precedes a write.
- Add `lakekeeper_role_members` (direct members, optional `transitive`,
  `member_type` filter) and `lakekeeper_role_member_of` (parent roles, direct or
  transitive).
- Expose computed `ident`, `provider_id`, `source_id` on `lakekeeper_role`'s
  resource and data source; add optional `source_system { provider_id, source_id }`
  on the resource.
- Document assignment versus membership in the guide, examples and generated
  pages; cover everything with API, unit and acceptance tests.

## Non-goals

- User-side reverse lookup (roles a user belongs to): the API only has
  role-based `member-of`; it can become a data source if an endpoint appears.
- Managing transitive membership with `lakekeeper_role_member`; it manages one
  direct edge only. No client-side closure fallback on 501.
- Provisioning users or roles while adding a member; missing or unprovisioned
  principals surface the server error.
- Separate Terraform types for metadata or source system (approved decision:
  extend `lakekeeper_role`).
- Changing role assignment resources, role IDs/import IDs, or existing required
  role attributes.
- Bulk adoption of memberships, IdP role sync, or deleting a role when a
  source-system update is rejected.
- Changing `lakekeeper_role`'s name/description lifecycle beyond combining the
  source-system update.

## Anti-goals

- No Lakekeeper Go SDK imports outside `internal/provider/api`; no raw HTTP for
  endpoints the pinned SDK already provides.
- Never return generated-client errors without `wrapGenErr`, or `IsNotFound` and
  `StatusCode` (including 501) stop working.
- Never adopt an existing membership on create; never treat 403 alone as "role
  deleted" (OpenFGA also uses 403 for lost permissions) — confirm with
  `RoleExists`.
- Never swallow transitive 501 as an empty list; never parse member IDs with
  `strings.Split` (user IDs may contain `/`; use `SplitN(..., 3)`).
- Never send a project header to metadata or require a project ID for
  membership.
- Never populate/clear `source_system` on import or when the block is removed.
- Never hand-edit generated `docs/` or `CHANGELOG.md`; never bump the SDK just
  for these endpoints.

## Constraints and assumptions

- Terraform Plugin Framework only; code in `internal/provider` calls
  `*api.Client`, with one registered file per new type.
- Pinned SDK `go-lakekeeper v0.1.1-0.20261211101656-0356f14cf3bf` has all six
  membership operations plus `GetRoleMetadata` and `UpdateRoleSourceSystem`;
  `CreateRoleRequest` accepts optional `provider-id`/`source-id`.
- Membership endpoints use `/management/v1`, address roles by globally unique
  UUID, and accept optional `x-project-id`; omit it like the role assignment
  methods. `GET /role/{id}/metadata` takes no project header.
- List responses paginate with `next-page-token` (null/empty ends). Member lists
  are `RoleMember` unions; `member-of` returns role summaries without a `type`
  filter.
- `POST /members` is atomic/idempotent and answers 404 for an unprovisioned
  member under catalog-backed auth; system/provider roles may get 400/403.
  `DELETE` is idempotent (204 even when absent). `PUT /source-system` returns the
  full `Role`, replaces both fields, and rejects system/provider roles; create
  source-system fields must be given together.
- Transitive endpoints answer 501 when assignments are not catalog-managed
  (OpenFGA, including the local acceptance stack); direct endpoints work on
  both.
- Existing role states need no migration: new attributes are additive.
  Documentation is generated; diagram/guide drift rules apply.

## Approaches considered and decisions

### Membership: reuse assignment module vs dedicated resource

- **Reuse/extend the assignment module:** reuses lifecycle/import code, but the
  module assumes a fixed assignee kind and a grant-type set on a scope.
  Membership has a typed principal `(member_type, member_id)`, no grant set,
  different IDs, a member-list API and all-replacement attributes; extending it
  would add single-use branches.
- **Generic membership factory:** avoids coupling but adds indirection for one
  resource.
- **Dedicated `lakekeeper_role_member`:** explicit schema/lifecycle, reusing
  package validators and a small pagination helper; deliberately repeats the
  refusal/import-hint contract.

**Decision:** dedicated `internal/provider/resource_role_member.go`. Mirror the
assignment lifecycle contract (read before write, refuse adoption, scope-gone
handling, import validation, keep state on errors) without changing the
assignment module; extract only trivial helpers such as a page-token guard or
role-gone check.

### Metadata and source system: extend role vs separate types vs read-only

- **Extend `lakekeeper_role`:** one Terraform object per role, matching the API
  `Role`; additive/backward compatible and no ownership conflict with a separate
  source-system resource. Adds an optional block and update ordering.
- **Separate source-system resource + metadata data source:** leaves role
  untouched, but two resources manage one object, complicating import/destroy
  and duplicating docs; read-only metadata duplicates what role already returns.
- **Read-only computed attributes only:** cannot satisfy `PUT /source-system`.

**Decision:** extend `lakekeeper_role` (approved direction): computed actual
values plus optional `source_system` on the resource; only computed metadata on
the data source. Add `GetRoleMetadata` to the API layer and use it in
`RoleExists`; role resource/data source read the same fields from full `GetRole`
to avoid an extra request.

### Transitive support: option vs separate data sources vs always-on

- **`transitive` option (default `false`):** one type per concept; the direct
  default is cheap and works on OpenFGA, while transitive is explicit and can
  return a clear 501.
- **Separate `*_transitive_*` data sources:** duplicates schema/examples/tests
  and forces a type swap to change mode.
- **Always transitive:** changes direct semantics, fails on OpenFGA, and the
  resource still needs direct queries.

**Decision:** optional `transitive`, default `false`, on both list data sources
(null/unknown also means direct). Surface 501 with a dedicated explanation; no
client-side closure fallback.

## Concrete design

### 1. API client layer (`internal/provider/api`)

Keep role methods in `management.go` (per the contributor guide); add constants
to `constants.go`.

**Extend `Role` and `RoleRequest`:**
- `Role` gains `Ident string`, `ProviderID string`, `SourceID string`; map
  `r.Ident`, `r.ProviderId`, `r.SourceId` in `roleFromSDK`.
- `RoleRequest` gains optional `ProviderID *string`, `SourceID *string`.
  `CreateRole` sets both SDK fields only when both are non-nil; if only one is
  set, return a plain request-side error without sending. `UpdateRole` stays
  name/description only.

**New SDK-neutral types:**
- `RoleMember { Type, ID string; Name, Email, UserType, Ident *string }`:
  `Type` uses member constants; users have nil `Ident` and possibly nil
  `Name`/`Email`/`UserType`; roles have non-nil `Name`/`Ident` and nil
  `Email`/`UserType`.
- `RoleMemberRef { Type, ID string }`;
  `RoleMemberListOptions { Type, PageToken *string }`;
  `RoleMemberListResult { Members []RoleMember; NextPageToken *string }`.
- `RoleMembership { ID, Ident, Name string }`;
  `RoleMembershipListOptions { PageToken *string }`;
  `RoleMembershipListResult { Roles []RoleMembership; NextPageToken *string }`.
- `RoleMetadata { ID, Ident, Name, ProjectID, ProviderID, SourceID string }`;
  `RoleSourceSystemRequest { ProviderID, SourceID string }`.

Add `RoleMemberTypeUser = "user"` / `RoleMemberTypeRole = "role"` to
`constants.go` (same wire values as `AssigneeType*`, kept as their own enum);
convert with `managementv1.RoleMemberType(...)` at the boundary.

**Methods (no `projectID` parameter; no `x-project-id` header):**
- `ListRoleMembers(ctx, roleID, opts) (*RoleMemberListResult, error)` and
  `ListRoleTransitiveMembers`: call the generated builders, apply `.Type_(...)`
  and `.PageToken(...)` when set, convert unions, map empty token to nil, wrap
  with `wrapGenErr("list role members" / "list transitive role members", resp,
  err)`.
- `AddRoleMember(ctx, roleID string, member RoleMemberRef) error`: validate type,
  build one SDK union variant, send a one-element `Members` list via
  `AddRoleMembers`, wrap with `wrapGenErr("add role member", resp, err)`.
- `RemoveRoleMember(ctx, roleID, memberType, memberID string) error`: call
  generated `RemoveRoleMember(ctx, roleID, managementv1.RoleMemberType(...),
  memberID)` (IDs unescaped; SDK escapes path), wrap with
  `wrapGenErr("remove role member", resp, err)`.
- `ListRoleMemberOf(ctx, roleID, opts) (*RoleMembershipListResult, error)` and
  `ListRoleTransitiveMemberOf`: map summaries/next token, wrap generated errors.
- `GetRoleMetadata(ctx, roleID) (*RoleMetadata, error)`: generated call with
  **no** project header, convert, wrap with `wrapGenErr("get role metadata",
  resp, err)`.
- `UpdateRoleSourceSystem(ctx, roleID, req) (*Role, error)`: validate non-empty,
  generated call with both fields, convert returned `Role`, wrap with
  `wrapGenErr("update role source system", resp, err)`.

**Refactors/wire obligations:** implement `RoleExists` via `GetRoleMetadata`
plus `IsNotFound` handling (preserve behavior, add no-project-header assertion).
Add `TestWire` steps/routes for list and transitive members with type/token, add,
remove (with a `/` user ID to pin escaping), member-of direct and transitive with
token, metadata, source-system update, and role create/read showing new fields.
Regenerate and review `testdata/wire.golden` (`Role` JSON gains `ident`,
`provider-id`, `source-id`) with `go test ./internal/provider/api -run TestWire
-update`. Add `client_test.go` cases for 404/501 status propagation,
source-system pair validation and metadata headers.

### 2. `lakekeeper_role_member` resource

File `internal/provider/resource_role_member.go`, registered with
`registerResource`; implements `Resource`, `ResourceWithConfigure`,
`ResourceWithImportState` and `ResourceWithValidateConfig`.

**Schema:**
- `id`: computed string `{{role_id}}/{{member_type}}/{{member_id}}`,
  `UseStateForUnknown`.
- `role_id`: required string, UUID validator, `RequiresReplace`.
- `member_type`: required string, `OneOf(user, role)`, `RequiresReplace`.
- `member_id`: required string, non-empty, `RequiresReplace`. Validate per type
  in `ValidateConfig` (user ID `<idp>~<subject>` with Lakekeeper's 127-byte
  subject limit and no control chars; role ID a UUID), skipping null/unknown
  values; point diagnostics at `member_id`. Import repeats these checks.
- Description covers one direct membership, assignment-vs-membership, the
  refusal/import rule, and the **Upstream API** role member operation links.

**ID and import:** `buildRoleMemberID` joins parts with `/`; parsing uses
`strings.SplitN(id, "/", 3)` so `/` in user IDs survives. Reject wrong part
count, empty parts, bad UUIDs, invalid member type and invalid per-type member
ID with `Invalid import ID`. `ImportState` sets `role_id`, `member_type`,
`member_id` and the full `id` (no separate passthrough without attributes). No
`project_id` attribute.

**Read helper:** shared paginated direct-member lookup sends the `member_type`
filter and also matches `(Type, ID)` client-side, so identity does not rely on
the server honoring the filter and cannot match another principal. It follows
nil/empty `next-page-token`, errors on repeated tokens, wraps errors, and only
queries the requested `role_id`.

**Lifecycle:**
- **Create:** read plan; call the direct member lookup (never transitive). On
  read error, emit a diagnostic and return without writing. If the matching
  principal exists, error with summary that the member already exists and
  detail telling the operator to import first:
  `terraform import <resource address> "<role_id>/<member_type>/<member_id>"`
  (assignment-message shape); do not write. Otherwise store plan + computed ID
  in state **before** `AddRoleMember` (like assignment resources, to track a lost
  response), then call Add. On error report it and keep pre-write state; next
  Read reconciles absence/presence. On success state is plan + ID; membership has
  no additional server-computed fields.
- **Read:** list direct members for `role_id`, matching `(member_type,
  member_id)`. Present: keep state. Absent: remove from state so the next plan
  recreates it (out-of-band removal converges).
  - List error 404: remove from state (role gone).
  - List error 403: confirm with `RoleExists(ctx, role_id)`; remove only when it
    reports absent without error; if present or check fails, report error and
    keep state.
  - Any other error: report and keep state. No state mutation or writes.
- **Update:** all configurable attributes are `RequiresReplace`; Terraform
  replaces rather than updates. Implement Update only as a defensive error
  diagnostic and never call the API.
- **Delete:** call `RemoveRoleMember`. Success (including 204 for absent member)
  removes state. Treat 404 as gone; for 403 confirm role absence with
  `RoleExists` (delete succeeds if gone, else error and keep state). Other errors
  keep state for retry.
- **No-write rule:** failed reads/existence checks never lead to add/remove
  requests; errors keep state (apart from Create's pre-write ID tracking).

### 3. `lakekeeper_role` resource and data source extension

**Resource schema additions:**
- Computed `ident`, `provider_id`, `source_id` strings (with
  `UseStateForUnknown` where appropriate). Descriptions say these are server
  actuals (`ident` is `provider~source_id`; defaults are provider `lakekeeper`
  and source ID equal to role ID).
- Optional nested block `source_system` with required non-empty `provider_id`
  and `source_id` strings. It is optional, not computed: presence means Terraform
  manages the source system. Omitting/removing the block stops management without
  resetting server values, because the API only replaces both fields.

**Resource lifecycle:**
- **Create:** if `source_system` is configured, pass both values in
  `RoleRequest` to `CreateRole`; if absent, send neither. Populate computed
  fields from the returned `Role`; set state's `source_system` to configured
  values when present, null when absent. No extra source-system PUT on create.
- **Read:** after `GetRole`, fill `ident`, `provider_id`, `source_id` from the
  server. When prior `source_system` is non-null, refresh its fields from the
  server too so out-of-band changes become plan drift and get corrected; when
  null, leave null (imported/unmanaged roles stay unmanaged).
- **Update:** call `UpdateRole` only if name/description changed. If
  `source_system` is present in plan and differs from the server-refreshed state,
  call `UpdateRoleSourceSystem` with the planned pair after the role update. Set
  state from the last returned `Role`; on any API error report a diagnostic and
  do not write new state so the next apply retries idempotently. If the block is
  removed from config, make no source-system call and clear the block in state
  while computed attrs keep actual server values. Provider/system-role rejection
  surfaces the API error; no retry or role deletion.
- **Delete/import:** unchanged (`project_id/role_id`). After import, Read fills
  computed metadata and leaves `source_system` null; no server source system
  changes unless config adds the block.

**Data source:** add computed `ident`, `provider_id`, `source_id` populated from
`GetRole` for both ID and name lookup paths; no source-system input. Update unit
test fixtures (which already carry the JSON fields) to assert values.

### 4. Data sources `lakekeeper_role_members` and `lakekeeper_role_member_of`

Files `datasource_role_members.go` and `datasource_role_member_of.go`, registered
via `registerDataSource`, following plural list patterns.

**`lakekeeper_role_members`:**
- Inputs: `role_id` required UUID validator; `transitive` optional bool default
  `false` (`booldefault.StaticBool(false)`, null/unknown treated as false);
  `member_type` optional string `OneOf(user, role)`.
- Outputs: `members` computed list (empty list `[]`, never null) of nested
  objects with computed strings and explicit nullability: `type` (`user`|`role`),
  `id`, `name` (null for unprovisioned users; present for roles), `email` (users
  only; null if unknown or for roles), `user_type` (users only;
  `human`/`application`, null if unprovisioned or for roles), `ident` (roles
  only; null for users). Absent optional values are null, never empty strings.
- Read: validate UUID at runtime too; call direct/transitive list with type
  filter when set; page all results with the repeated-token guard; also drop
  results not matching requested `member_type` client-side. Sort by `type`, then
  `id`. Diagnostics on 404/invalid responses; on 501 with `transitive = true`,
  return the dedicated transitive error. Query is scoped to the requested
  `role_id` only; no global cache.

**`lakekeeper_role_member_of`:**
- Inputs: `role_id` required UUID validator; `transitive` optional bool default
  `false`.
- Outputs: `roles` computed list (empty `[]`) of nested objects with computed
  non-null strings `id`, `ident`, `name`; sorted by `name`, then `id`. No `type`
  input because the API has none.
- Read: validate UUID; call direct/transitive `member-of`, paginate with
  repeated-token guard; 501 transitive uses the dedicated error; 404/other errors
  are diagnostics. Explicitly role-scoped (parent roles of `role_id`); no
  user-side reverse lookup.

**Transitive error:** shared helper checks `api.StatusCode(err) ==
http.StatusNotImplemented` when `transitive` is true and emits a diagnostic:
transitive membership is unavailable on this authorization backend (501, e.g.
requires catalog-managed role assignments; OpenFGA does not support it), retry
with `transitive = false`; include the wrapped API error. Never return `[]`.

**Pagination helper:** shared provider helper lists all member/membership pages,
terminates on nil/empty token, errors on repeated token with operation context,
and is independent per call/role.

### 5. Documentation, examples and drift

- **Examples:** new
  `examples/resources/lakekeeper_role_member/{resource.tf,import.sh}` (user and
  role member; comment with `{{role_id}}/{{member_type}}/{{member_id}}` and a
  quoted import example); new
  `examples/data-sources/lakekeeper_role_members/data-source.tf` (direct,
  transitive, filter) and `.../lakekeeper_role_member_of/data-source.tf` (direct
  and transitive); extend `examples/resources/lakekeeper_role/resource.tf` with
  an optional `source_system` example while keeping existing examples.
- **Schema descriptions:** add **Upstream API** links for role member/member-of
  and role metadata/source-system operations; document refusal/import, direct vs
  transitive, 501 limitation, assignment vs membership, nullability and
  source-system removal semantics.
- **Guide:** extend `templates/guides/set-up-permissions.md.tmpl` with a section
  distinguishing role assignments (`assignee`/`ownership` on the role via
  `lakekeeper_role_user_assignment` / `lakekeeper_role_role_assignment`) from
  membership (`lakekeeper_role_member`, inheriting the role's grants), with a
  membership example and import/refusal workflow. Correct the existing "Assign
  the Role to a User" narrative so it does not conflate the two; mention metadata
  and direct/transitive queries.
- **Generated docs:** run `make generate` and commit generated
  `docs/resources/lakekeeper_role_member.md`, updated role/data-source pages, new
  data-source pages and regenerated guide. Never hand-edit `docs/`.
- **Drift:** run `make graph` if available and commit
  `graphify-out/graph.json`. Check `contributing/README.md` guide/source tables
  and update add-resource/testing guide guidance where new files/helpers change
  it. This touches files cited by the architecture drift table
  (`resource_role.go`, `management.go`, `constants.go`, etc.): update affected
  diagram sources (domain model terms/wording for assignment vs membership,
  citations), re-render with `make diagrams-render DIAGRAMS=...` where
  Archify/Chrome/Node exist and bump dates. Run `make lint-links` if headings or
  links change.

### 6. Test plan and verification

**API unit tests (`internal/provider/api`):** extend `TestWire`, routes and
golden for all new methods/options (member list/transitive with type/token, add,
remove with slash escape, member-of direct/transitive with token, metadata with
no project header, source-system PUT, create with source system, new Role
fields); `client_test.go` for `RoleExists`, 404/501/403 statuses, pair
validation, headers and union conversion of nullable fields.

**Provider unit tests (httptest):**
- `lakekeeper_role_member`: create success body; refusal when existing (error
  has import hint, no POST); read present; out-of-band absent removes state;
  role-gone 404 and 403+`RoleExists` absent; 403 with role present/check error
  keeps state; pagination and repeated token; failed read sends no POST/DELETE;
  delete success/204/404/403 variants; import valid user ID with `/` and all
  invalid forms; per-type validation; Update guard.
- `lakekeeper_role_members` / `lakekeeper_role_member_of`: direct/transitive
  paths, pagination, repeated token, filter/client-side filtering, sorting, null
  mapping, empty list, invalid UUID, 404, 501 message, no cross-role requests.
- `lakekeeper_role`: computed metadata on resource/data source, source-system
  create pass-through, PUT only when configured/changed, block removal no-op,
  managed-block drift refresh, import leaves block null; assert request
  bodies/headers.

**Acceptance tests (`//go:build acceptance`):**
- `resource_role_member_test.go`: user and role member add/remove, import step;
  refusal after seeding via `testutil.TestLakekeeperClient` (api client, no SDK
  imports) with `ExpectError`; out-of-band removal and role deletion
  reconciliation; destroy cleanup.
- `datasource_role_members_test.go` / `datasource_role_member_of_test.go`:
  direct results and sorting, `member_type` filter, transitive capability
  detection (assert documented 501 error on OpenFGA; assert transitive results
  on catalog-managed servers).
- Extend role resource/data-source acceptance tests: source-system create/update,
  computed metadata, import behavior, provider-managed role rejection, name and
  ID lookups.

**Commands:** `make reviewable`; `go vet -tags acceptance
./internal/provider/`; `make lint` / `make lint-generated` where Docker/uv
exist; `make lint-links` after guide/heading changes; `make testacc-up`, run
`RUN='TestAcc(LakekeeperRoleMember|DataLakekeeperRoleMembers|DataLakekeeperRoleMemberOf|LakekeeperRole_|DataLakekeeperRole_)' make testacc`, then `make testacc-down` if cleaning up; confirm `make generate` leaves only intended docs changes; `make graph` / `make diagrams-render` if available.

## What is left to the builder

- Exact diagnostic wording and schema prose (preserve documented intent, import
  hint shape, nullability and verified Upstream API anchors).
- Whether shared pagination/role-gone helpers live inline or in a helper file,
  and whether reused validators move; keep in `package provider` and update guide
  source tables if files move.
- Exact SDK union/constructor and nullable conversions against the pinned types.
- Verify runtime edge cases and record in tests: source-system validation and
  system/provider role error statuses, cross-project membership constraints, role
  deletion behavior, and whether any membership call needs `x-project-id` for
  non-default project roles (assumed optional/omitted). Defer unknown
  `provider_id` validation to the server beyond non-empty checks.
- Update contributor guide text, architecture diagram JSON/terms, render
  diagrams when tooling is available, update graph if available, and handle
  acceptance transitive capability detection/import ID construction.
