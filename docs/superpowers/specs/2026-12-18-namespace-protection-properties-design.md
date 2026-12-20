# Namespace Protection and Properties Design

## Intent

Issue #68 asks the provider to manage two things Lakekeeper already supports on
namespaces: protection from deletion and namespace metadata. Today
`lakekeeper_namespace` only manages lifecycle and `managed_access`; a protected
namespace makes a Terraform destroy fail with a bare catalog conflict, and
users cannot set or update namespace properties, including the Iceberg
`comment` property. The data source exposes neither.

The change is small and stays on the existing resources: add the three
attributes to `lakekeeper_namespace`, expose them on the `lakekeeper_namespace`
data source, and make destroy fail clearly when the namespace is protected.

## Goals

- `lakekeeper_namespace` supports `protected` (optional, default `false`),
  `properties` (map of string) and `comment`.
- `properties` and `comment` round-trip through the Iceberg REST catalog client
  the resource already uses; removing a map key or setting `comment = ""`
  removes it on the server.
- Omitting `properties` or `comment` preserves the server value; import picks
  up protection, properties and comment.
- `lakekeeper_namespace` data source exposes computed `protected`,
  `properties` and `comment`.
- A protected namespace cannot be destroyed by Terraform. Destroy fails with
  an actionable diagnostic and keeps the resource in state; Terraform never
  auto-unprotects it.

## Non-goals

- No separate `lakekeeper_namespace_protection` resource.
- No change to the namespace import ID (`project_id/warehouse_name/name`), the
  permission/assignment APIs, or the `namespace_id` attribute.
- No general-purpose namespace property validation beyond rejecting the
  reserved keys.

## Anti-goals

- Silently ignoring reserved keys in `properties`, or sending `namespace_id`
  and `comment` as ordinary user properties.
- Treating an empty map or empty string as "nothing configured" and leaving
  server values behind.
- Auto-unprotecting on destroy, removing state after a failed destroy, or
  surfacing a bare 409.
- Importing the Lakekeeper Go SDK outside `internal/provider/api`.

## Constraints

- Terraform Plugin Framework provider; Go 1.26.3 (`go.mod`).
- All Lakekeeper API calls go through `*api.Client`; only
  `internal/provider/api` may import `github.com/lakekeeper/go-lakekeeper`
  (depguard rule `lakekeeper-sdk`).
- `properties`, `comment` and `protected` state and read semantics follow
  existing provider patterns: Optional + Computed with `UseStateForUnknown`,
  `protected` with `booldefault.StaticBool(false)`, empty map/comment
  represented as empty.
- `docs/` is generated; acceptance tests carry `//go:build acceptance`; drift
  rules for `architecture/` and `contributing/` apply; commits use
  Conventional Commits.

## Approaches considered

### Namespace property updates: catalog client vs raw REST

- **Iceberg REST catalog client (chosen).** `resource_namespace.go` already
  creates a `*rest.Catalog` for `CreateNamespace`, `LoadNamespaceProperties`
  and `DropNamespace`. `UpdateNamespaceProperties(ctx, namespace, removals,
  updates)` takes the exact removals/updates shape the feature needs, and
  `CreateNamespace` accepts properties. No new catalog REST plumbing.
- **Raw REST helpers in `api.Client`.** Would duplicate namespace path
  encoding, catalog config, auth and response handling already provided by
  `iceberg-go`, for no extra capability. Rejected.

### Protected namespace destroy: fail vs auto-unprotect

- **Fail with an actionable diagnostic (chosen).** Matches the warehouse and
  table-protection resources: the user sets `protected = false` and applies,
  then destroys. The provider resolves the warehouse UUID and checks
  `GetNamespaceProtection` before `DropNamespace`, and maps a conflict from
  `DropNamespace` if the pre-check is raced or the error text exposes
  protection.
- **Auto-unprotect then drop.** Destroys the protection guarantee and hides a
  deliberate safeguard. Rejected.

### Namespace protection endpoint: SDK wrapper vs raw HTTP

- **Generated SDK methods in `api/protection.go` (chosen).**
  `c.sdk.WarehouseAPI.GetNamespaceProtection` and
  `SetNamespaceProtection` exist; wrapping them with `protectionFromSDK` keeps
  status handling (`api.IsNotFound`) consistent with table/view/generic-table
  protection. Rejected raw HTTP.

## Decisions already made

1. Resource schema:
   - `protected`: Optional + Computed + `Default(false)` +
     `UseStateForUnknown`; Read always fetches protection.
   - `properties`: Optional + Computed map(string) + `UseStateForUnknown`.
     Omitting preserves server values; removing a key from a configured map or
     setting `properties = {}` removes it/them with `UpdateNamespaceProperties`.
   - `comment`: Optional + Computed string + `UseStateForUnknown`. Maps to the
     Iceberg `comment` property. Omitting preserves; `comment = ""` removes the
     server property.
   - Missing values read as empty map / empty string, never null, so empty
     configuration round-trips.
2. Data source: computed `protected`, `properties`, `comment`, sharing the
   metadata split with the resource.
3. Reserved keys: `namespace_id` and `location` are server-managed and
   `comment` is exposed separately; all three are stripped from `properties` on
   read. Supplying any of them in `properties` fails Create/Update with an
   attribute diagnostic on `properties` (never silently ignored). Lakekeeper
   derives `location` from the warehouse storage on create and refuses to update
   or remove it.
4. Lifecycle:
   - Create sends user properties plus non-empty comment in `CreateNamespace`
     props and sets protection when planned true.
   - Read loads properties, strips reserved keys, populates
     `properties`/`comment`/`namespace_id`, then calls `GetNamespaceProtection`
     to populate `protected`.
   - Update sends only changed/removed keys and comment changes via
     `UpdateNamespaceProperties`; syncs protection when changed.
   - Delete never auto-unprotects: it resolves the warehouse UUID, checks
     namespace protection before `DropNamespace`, and fails with an actionable
     message telling the user to set `protected = false` and apply. A conflict
     from `DropNamespace` gets the same actionable guidance. State is removed
     only after a successful drop or a not-found drop.
   - Import ID format is unchanged; Read populates the new attributes.
5. API layer: add SDK-neutral `GetNamespaceProtection(ctx, warehouseID,
   namespaceID) (bool, error)` and `SetNamespaceProtection(ctx, warehouseID,
   namespaceID string, protected bool) (bool, error)` in
   `internal/provider/api/protection.go`, with wire test route coverage, golden
   entries and status tests as `contributing/add-api-method.md` requires.
6. Verification and docs: unit tests for helpers, reserved keys, read/update
   diff behavior, protected read/delete diagnostics and data source fields;
   acceptance tests for protect/unprotect/drift, failed protected destroy,
   property add/update/remove, comment set/clear and import; `make generate`
   docs, examples, guides, domain-model diagram and graph as the drift rules
   require.

## What's left to the builder

The implementation plan (`docs/superpowers/plans/2026-12-18-namespace-protection-properties.md`)
fixes the helper names and signatures, exact diagnostic wording, test names,
and task order. The builder should follow that plan task by task.
