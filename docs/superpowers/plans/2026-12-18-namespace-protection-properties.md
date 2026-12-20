# Namespace Protection and Properties Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `protected`, `properties` and `comment` management to `lakekeeper_namespace`, expose them on its data source, and make destroy of a protected namespace fail with an actionable diagnostic without losing state.

**Architecture:** Add two SDK-neutral namespace protection wrappers in `internal/provider/api/protection.go`; put namespace property/metadata helpers in a new `internal/provider/namespace_properties.go`; extend the existing resource and data source schemas, models and lifecycle in place; add unit, acceptance, docs, guide and diagram coverage.

**Tech Stack:** Go 1.26.3, Terraform Plugin Framework v1.19.0, `github.com/apache/iceberg-go` v0.8.0 REST catalog client, Lakekeeper Go SDK wrapped by `internal/provider/api`, `terraform-plugin-testing` acceptance tests.

**Spec:** `docs/superpowers/specs/2026-12-18-namespace-protection-properties-design.md`

## Global Constraints

- Go 1.26.3 (`go.mod`); do not bump dependencies.
- Only `internal/provider/api/*.go` may import `github.com/lakekeeper/go-lakekeeper` (depguard rule `lakekeeper-sdk` in `.golangci.yml`; lint runs with `--build-tags acceptance`).
- Never edit `docs/` by hand; schema descriptions and `examples/` are the sources, and `make generate` writes `docs/`. Do not touch `CHANGELOG.md` or `.release-please-manifest.json`.
- Conventional Commits only: lowercase description, imperative mood, no trailing period (e.g. `feat(namespace): manage namespace properties`).
- Acceptance tests start with `//go:build acceptance`; unit tests have no build tag and must run with `make test` (`RUN=TestName make test` for one test).
- Run `make reviewable` (build, fmt, generate, test) before committing; run `make lint` when the environment allows it. `make lint` needs Docker for `lint-links` and `uv` for `lint-zizmor`.
- Follow the drift rules: update `architecture/` diagrams and `contributing/` guides when touching source listed in their tables. Rebuild `graphify-out/graph.json` with `make graph` when `uv` is available (`uv` is available in this environment; `archify` and `docker` are not).
- `namespace_id`, `comment` and `location` are reserved keys: never accept them in `properties`, always strip them on read (`location` is derived by Lakekeeper on create and cannot be updated or removed). Import ID stays `project_id/warehouse_name/name`. Destroy never auto-unprotects.

## Review Focus

1. `properties` contains `namespace_id`, `comment` or `location` -> Create/Update fail with an attribute diagnostic on `properties` instead of silently dropping or sending the key (`TestNamespaceRejectsReservedProperties`).
2. Removing a key from a non-null `properties` map or setting `properties = {}` -> the key is removed server-side through `UpdateNamespaceProperties` removals, not left behind (`TestNamespacePropertyChanges`, `TestNamespaceUpdateProperties`, acceptance properties test).
3. Setting `comment = ""` -> removes the server's `comment` property instead of storing an empty value (`TestNamespacePropertyChanges`, `TestNamespaceUpdateProperties`, acceptance properties test).
4. Omitting `properties` or `comment` after import or drift -> preserves the server value rather than clearing it (`TestNamespacePropertyChanges`, acceptance import/omission steps).
5. Destroying a protected namespace -> Delete refuses before dropping, keeps state and prints `Namespace is protected` telling the user to set `protected = false` and apply; a 409/conflict from `DropNamespace` is mapped to the same actionable guidance (`TestNamespaceDelete`, `TestAccLakekeeperNamespace_protectedDeleteFails`).

---

## File Structure

- `internal/provider/api/protection.go` (modify): namespace protection wrappers.
- `internal/provider/api/wire_test.go`, `internal/provider/api/client_test.go`, `internal/provider/api/testdata/wire.golden` (modify): wire and status tests.
- `internal/provider/namespace_properties.go` (create): reserved key constants, model/property conversions, metadata split, property diff.
- `internal/provider/namespace_properties_unit_test.go` (create): helper unit tests.
- `internal/provider/resource_namespace.go` (modify): schema, model, Create/Read/Update/Delete/refresh changes.
- `internal/provider/resource_namespace_unit_test.go` (modify): resource unit tests.
- `internal/provider/datasource_namespace.go` (modify): schema, model, read result struct and read.
- `internal/provider/datasource_namespace_test.go` -> `internal/provider/datasource_namespace_unit_test.go` (rename/modify): data source unit tests.
- `internal/provider/datasource_namespace_test.go` (create after rename): data source acceptance test.
- `internal/provider/resource_namespace_test.go` (modify): resource acceptance tests.
- `examples/resources/lakekeeper_namespace/resource.tf` (modify), `docs/resources/namespace.md` and `docs/data-sources/namespace.md` (regenerate via `make generate`).
- `contributing/add-api-method.md` (modify) and `contributing/add-resource.md` (verify only).
- `architecture/domain-model.json`, `architecture/domain-model-*.svg`, `architecture/domain-model.html`, `architecture/README.md` (modify/regenerate).
- `graphify-out/graph.json` (regenerate with `make graph`).

---

### Task 1: API client namespace protection wrappers

**Files:**
- Modify: `internal/provider/api/protection.go`
- Test: `internal/provider/api/wire_test.go`, `internal/provider/api/client_test.go`
- Golden: `internal/provider/api/testdata/wire.golden`

**Interfaces:**
- Consumes: existing `protectionFromSDK(op string, r *managementv1.ProtectionResponse, resp *http.Response, err error) (bool, error)`; generated SDK methods `c.sdk.WarehouseAPI.GetNamespaceProtection(ctx, warehouseID, namespaceID)` and `SetNamespaceProtection(ctx, warehouseID, namespaceID).SetProtectionRequest(*managementv1.NewSetProtectionRequest(protected))`.
- Produces:
  - `func (c *Client) GetNamespaceProtection(ctx context.Context, warehouseID, namespaceID string) (bool, error)`
  - `func (c *Client) SetNamespaceProtection(ctx context.Context, warehouseID, namespaceID string, protected bool) (bool, error)`

- [ ] **Step 1: Write the failing tests**

In `internal/provider/api/wire_test.go`, add to `wireRoutes`:

```go
"GET /management/v1/warehouse/w1/namespace/n1/protection":  `{"protected":true}`,
"POST /management/v1/warehouse/w1/namespace/n1/protection": `{"protected":false}`,
```

Add steps next to the table/view/generic-table protection steps in `TestWire`:

```go
step("GetNamespaceProtection", func() (any, error) { return c.GetNamespaceProtection(ctx, "w1", "n1") })
step("SetNamespaceProtection", func() (any, error) { return c.SetNamespaceProtection(ctx, "w1", "n1", false) })
```

In `internal/provider/api/client_test.go`, extend `TestErrorsCarryStatusCode` after the raw Iceberg REST assertion:

```go
if _, err := c.GetNamespaceProtection(ctx, "w", "n"); !IsNotFound(err) {
    t.Fatalf("GetNamespaceProtection: IsNotFound(%v) = false", err)
}
if _, err := c.SetNamespaceProtection(ctx, "w", "n", true); !IsNotFound(err) {
    t.Fatalf("SetNamespaceProtection: IsNotFound(%v) = false", err)
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/provider/api -run 'TestWire|TestErrorsCarryStatusCode'`
Expected: FAIL to build with `undefined (type *Client has no field or method GetNamespaceProtection)` and the same for `SetNamespaceProtection`.

- [ ] **Step 3: Implement the wrappers in `internal/provider/api/protection.go`**

```go
// GetNamespaceProtection reports whether a namespace is protected from deletion.
func (c *Client) GetNamespaceProtection(ctx context.Context, warehouseID, namespaceID string) (bool, error)

// SetNamespaceProtection sets a namespace's protection flag and returns the
// value the server now holds.
func (c *Client) SetNamespaceProtection(ctx context.Context, warehouseID, namespaceID string, protected bool) (bool, error)
```

Use `protectionFromSDK("get namespace protection", r, resp, err)` and `protectionFromSDK("set namespace protection", r, resp, err)` so status codes and messages match the table/view/generic-table wrappers.

- [ ] **Step 4: Run the status test to verify it passes**

Run: `go test ./internal/provider/api -run TestErrorsCarryStatusCode`
Expected: PASS.

- [ ] **Step 5: Regenerate and verify the wire golden**

Run: `go test ./internal/provider/api -run TestWire -update`
Inspect `git diff -- internal/provider/api/testdata/wire.golden`: it must add:

```text
## GetNamespaceProtection
> GET /management/v1/warehouse/w1/namespace/n1/protection
< bool true

## SetNamespaceProtection
> POST /management/v1/warehouse/w1/namespace/n1/protection
  {"protected":false}
< bool false
```

Then run: `go test ./internal/provider/api`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add -- internal/provider/api/protection.go internal/provider/api/wire_test.go internal/provider/api/client_test.go internal/provider/api/testdata/wire.golden
git commit -m "feat(api): wrap namespace protection endpoints"
```

---

### Task 2: Namespace property helpers

**Files:**
- Create: `internal/provider/namespace_properties.go`
- Test: `internal/provider/namespace_properties_unit_test.go`

**Interfaces:**
- Consumes: `types.Map`, `types.String`, `github.com/google/uuid`, `api` package conventions.
- Produces:
  - `const namespacePropertyNamespaceID = "namespace_id"`
  - `const namespacePropertyComment = "comment"`
  - `func userNamespaceProperties(ctx context.Context, props types.Map) (map[string]string, error)`
  - `func namespaceCommentFromModel(comment types.String) string`
  - `func namespaceMetadataFromProperties(props map[string]string) (namespaceID string, userProperties map[string]string, comment string, err error)`
  - `func namespacePropertiesValue(ctx context.Context, props map[string]string) (types.Map, error)`
  - `func namespacePropertyChanges(current, planned map[string]string, currentComment, plannedComment string) (updates map[string]string, removals []string)`

Behavior fixed by tests:

- `userNamespaceProperties` returns an empty non-nil map for null or unknown `types.Map`; it rejects reserved keys in this order with exactly these errors:
  - `property "namespace_id" is reserved for Lakekeeper; remove it from properties`
  - `property "comment" is reserved; set the comment attribute instead`
- `namespaceMetadataFromProperties` validates `props["namespace_id"]` with `uuid.Parse` and returns `catalog returned an invalid namespace_id` on a missing/invalid UUID. It returns a non-nil `userProperties` map without `namespace_id` or `comment`, and `comment = props["comment"]` (empty when absent).
- `namespaceCommentFromModel` returns `""` for null/unknown, otherwise the value.
- `namespacePropertiesValue` returns an empty, non-null `types.Map` (not null) for an empty map; otherwise converts to `types.Map` of strings.
- `namespacePropertyChanges` returns only changed/added values in `updates`, removed keys in sorted `removals`, treats nil and empty maps the same, adds `comment` to `updates` when non-empty and changed, and adds `comment` to `removals` when the planned comment is empty and the current comment was non-empty.

- [ ] **Step 1: Write the failing tests in `internal/provider/namespace_properties_unit_test.go`**

Write these tests (table-driven where shown):

```go
func TestUserNamespaceProperties(t *testing.T) {
    // null -> map[string]string{}
    // unknown -> map[string]string{}
    // {"owner":"data"} -> {"owner":"data"}
    // {"namespace_id":"x"} -> error `property "namespace_id" is reserved for Lakekeeper; remove it from properties`
    // {"comment":"x"} -> error `property "comment" is reserved; set the comment attribute instead`
}

func TestNamespaceMetadataFromProperties(t *testing.T) {
    // {"namespace_id":"33333333-3333-4333-8333-333333333333","comment":"hello","owner":"me"}
    //   -> id, map{"owner":"me"}, "hello", nil
    // {"namespace_id":"33333333-3333-4333-8333-333333333333"}
    //   -> id, non-nil empty map, "", nil
    // missing/invalid namespace_id -> error containing "catalog returned an invalid namespace_id"
}

func TestNamespacePropertiesValue(t *testing.T) {
    // empty map -> value is not null and has zero elements
    // {"owner":"me"} -> elements equal {"owner":"me"}
}

func TestNamespaceCommentFromModel(t *testing.T) {
    // null -> "", unknown -> "", "hello" -> "hello"
}

func TestNamespacePropertyChanges(t *testing.T) {
    // inputs: current, planned map[string]string; currentComment, plannedComment string
    // wantUpdates map[string]string; wantRemovals []string
    // cases: add, change value, remove key (removals ["tier"]), clear map,
    //        no-op, set comment, change comment, clear comment (removals ["comment"]),
    //        property removal plus comment removal (sorted removals ["comment","tier"])
}
```

Use `types.MapNull(types.StringType)`, `types.MapUnknown(types.StringType)`, `types.MapValueMust(types.StringType, map[string]attr.Value{...})`, and `maps.Equal` / `slices.Equal` for comparisons.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `RUN='TestUserNamespaceProperties|TestNamespaceMetadataFromProperties|TestNamespacePropertiesValue|TestNamespaceCommentFromModel|TestNamespacePropertyChanges' make test`
Expected: FAIL to build with `undefined: userNamespaceProperties` (and the other helper names).

- [ ] **Step 3: Implement the helpers in `internal/provider/namespace_properties.go`**

Use the exact signatures and behavior above. `namespacePropertyChanges` uses `slices.Sort(removals)` and returns a non-nil `updates` map. `namespacePropertiesValue` uses `types.MapValueMust(types.StringType, map[string]attr.Value{})` for an empty map and `types.MapValueFrom(ctx, types.StringType, props)` otherwise.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `RUN='TestUserNamespaceProperties|TestNamespaceMetadataFromProperties|TestNamespacePropertiesValue|TestNamespaceCommentFromModel|TestNamespacePropertyChanges' make test`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -- internal/provider/namespace_properties.go internal/provider/namespace_properties_unit_test.go
git commit -m "feat(namespace): add namespace property helpers"
```

---

### Task 3: Resource properties and comment lifecycle

**Files:**
- Modify: `internal/provider/resource_namespace.go`
- Test: `internal/provider/resource_namespace_unit_test.go`

**Interfaces:**
- Consumes: all Task 2 helpers; existing `refreshNamespace`, `cat.CreateNamespace`, `cat.LoadNamespaceProperties`, `cat.UpdateNamespaceProperties`.
- Produces:
  - `lakekeeperNamespaceResourceModel` adds `Properties types.Map `tfsdk:"properties"`` and `Comment types.String `tfsdk:"comment"``.
  - Resource schema adds `"properties"` (`schema.MapAttribute`, `ElementType: types.StringType`, `Optional: true`, `Computed: true`, `mapplanmodifier.UseStateForUnknown()`) and `"comment"` (`schema.StringAttribute`, `Optional: true`, `Computed: true`, `stringplanmodifier.UseStateForUnknown()`).
  - Schema description strings (source of docs):
    - `properties`: `Arbitrary string properties stored on the namespace. The keys \`namespace_id\`, \`comment\` and \`location\` are reserved and cannot be set here: Lakekeeper manages \`namespace_id\` and \`location\`, and \`comment\` is set with the \`comment\` attribute. Omitting this attribute keeps the server's values; remove a key or set an empty map to remove properties on the server.`
    - `comment`: `A comment for the namespace, stored in the \`comment\` property. Omitting it keeps the server's value; set it to an empty string to clear it.`
  - Reserved-key diagnostic: `resp.Diagnostics.AddAttributeError(path.Root("properties"), "Invalid namespace properties", err.Error())`.
  - Update failure diagnostic: `resp.Diagnostics.AddError("Cannot update namespace properties", fmt.Sprintf("Unable to update properties of namespace %s, %v", state.Name.ValueString(), err))`.
  - `refreshNamespace` now loads properties, splits with `namespaceMetadataFromProperties`, writes `NamespaceID`, `Properties` and `Comment`; it rejects invalid metadata with the helper error. Missing comment becomes `types.StringValue("")`; empty user properties become an empty non-null map.

Lifecycle behavior to implement:

- **Create:** after reading the plan, validate/convert `state.Properties` with `userNamespaceProperties`; on error add the reserved-key attribute diagnostic and return before creating a catalog client. Build `props := plannedProperties`; `comment := namespaceCommentFromModel(state.Comment)`; if `comment != ""` set `props[namespacePropertyComment] = comment`. Call `cat.CreateNamespace(ctx, namespace, props)`. Save identity and then `refreshNamespace` as today. Create must not send requested reserved keys because validation rejects them.
- **Read:** unchanged flow; `refreshNamespace` now fills the new fields; errors from `namespacePropertiesValue`/metadata are returned as `Cannot read namespace` errors by Read.
- **Update:** keep `plan.ID = state.ID`, `plan.NamespaceID = state.NamespaceID`. Validate planned properties using `userNamespaceProperties(ctx, plan.Properties)`; if `plan.Properties` is null/unknown use `state.Properties` instead (preserve). Convert current state properties with `userNamespaceProperties(ctx, state.Properties)` (on error report `Invalid namespace state`). Determine `plannedComment`: `namespaceCommentFromModel(plan.Comment)` unless plan comment is null/unknown, in which case use current `namespaceCommentFromModel(state.Comment)`. Call `namespacePropertyChanges(currentProps, plannedProps, currentComment, plannedComment)`. If either list is non-empty, create the catalog client (reuse the existing `Could not create the Iceberg Catalog client` diagnostic) and call `cat.UpdateNamespaceProperties(ctx, catalog.ToIdentifier(state.Name.ValueString()), removals, updates)`. On success set `plan.Properties` via `namespacePropertiesValue` and `plan.Comment = types.StringValue(plannedComment)` so the state written is concrete. If no changes, still normalize `plan.Properties`/`plan.Comment` to the planned concrete values. Then existing managed-access sync and `resp.State.Set`.

- [ ] **Step 1: Write the failing unit tests**

Update existing `TestNamespaceReadNotFound` model literal to include `Properties: types.MapNull(types.StringType), Comment: types.StringNull()`.

Add `TestNamespaceReadProperties` to `internal/provider/resource_namespace_unit_test.go`:

- Server routes:
  - `GET /catalog/v1/config` -> `{"defaults":{},"overrides":{"prefix":"22222222-2222-4222-8222-222222222222"}}`
  - `GET /catalog/v1/22222222-2222-4222-8222-222222222222/namespaces/sales` -> `{"namespace":["sales"],"properties":{"namespace_id":"33333333-3333-4333-8333-333333333333","comment":"hello","owner":"me"}}`
- Model state with `ProjectID`, `WarehouseName: "wh"`, `Name: "sales"`, `ManagedAccess: types.BoolNull()`, `Properties: types.MapNull(types.StringType)`, `Comment: types.StringNull()`.
- Call `r.Read`; assert no diagnostics; read response state back into model and assert `NamespaceID == "33333333-..."`, `Comment == "hello"`, `Properties.ElementsAs` equals `map[string]string{"owner":"me"}` (no `namespace_id`, no `comment`). Add a second case where the server properties contain only `namespace_id` and assert `Properties.IsNull() == false`, zero elements, and `Comment == ""`.

Add `TestNamespaceUpdateProperties`:

- Server routes `GET /catalog/v1/config` as above and `POST /catalog/v1/22222222-.../namespaces/sales/properties` returning `{"removed":["comment","tier"],"updated":["owner"],"missing":[]}`, capturing the request body.
- State model: `ID: project+"/wh/sales"`, `NamespaceID: namespace`, `ProjectID`, `WarehouseName: "wh"`, `Name: "sales"`, `ManagedAccess: types.BoolNull()`, `Properties` = `{"owner":"old","tier":"gold"}`, `Comment: types.StringValue("old comment")`.
- Plan model: same identity, `Properties` = `{"owner":"new"}`, `Comment: types.StringValue("")`.
- Construct `resource.SchemaResponse`, `tfsdk.State`, `tfsdk.Plan`, call `r.Update`, assert no diagnostics and the captured JSON body has `"removals":["comment","tier"]` and `"updates":{"owner":"new"}`. Read response state back and assert `Properties` = `{"owner":"new"}`, `Comment == ""`, `ID` and `NamespaceID` unchanged.

Add `TestNamespaceRejectsReservedProperties`:

- Table over `{operation: "create"|"update", key: "namespace_id"|"comment"}`; server counts requests and fails if called.
- For create, plan has `Properties` containing the key; call `r.Create`; expect `resp.Diagnostics.HasError()`, first diagnostic summary `"Invalid namespace properties"`, detail containing the exact reserved-key error, and request count 0.
- For update, state and plan both have valid identity and the plan's `Properties` contains the key; call `r.Update`; same assertions and request count 0.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `RUN='TestNamespaceReadNotFound|TestNamespaceReadProperties|TestNamespaceUpdateProperties|TestNamespaceRejectsReservedProperties' make test`
Expected: FAIL to build with missing model fields/schema attributes and `Cannot update` behavior absent.

- [ ] **Step 3: Implement the schema, model, Create/Read/Update changes in `internal/provider/resource_namespace.go`**

Use the exact signatures, descriptions and diagnostics above. Import `github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier`.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `RUN='TestNamespaceReadNotFound|TestNamespaceReadProperties|TestNamespaceUpdateProperties|TestNamespaceRejectsReservedProperties' make test`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -- internal/provider/resource_namespace.go internal/provider/resource_namespace_unit_test.go
git commit -m "feat(namespace): manage namespace properties and comment"
```

---

### Task 4: Resource protection read, update and delete behavior

**Files:**
- Modify: `internal/provider/resource_namespace.go`
- Test: `internal/provider/resource_namespace_unit_test.go`

**Interfaces:**
- Consumes: Task 1 `GetNamespaceProtection` / `SetNamespaceProtection`; existing `Client.LookupWarehouseID(ctx, projectID, name) (string, error)`; `catalog.ErrNoSuchNamespace`, `catalog.ErrNamespaceNotEmpty`.
- Produces:
  - `lakekeeperNamespaceResourceModel` adds `Protected types.Bool `tfsdk:"protected"``.
  - Schema adds `"protected"`: `schema.BoolAttribute`, `Optional: true`, `Computed: true`, `Default: booldefault.StaticBool(false)`, PlanModifiers `[]planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}`, description `Whether the namespace is protected from deletion. While it is \`true\`, destroying the namespace fails: set it to \`false\` and apply first. Default is \`false\`.`
  - `func (r *lakekeeperNamespaceResource) resolveWarehouseID(ctx context.Context, state *lakekeeperNamespaceResourceModel) (string, error)` — calls `LookupWarehouseID(ctx, state.ProjectID.ValueString(), state.WarehouseName.ValueString())`.
  - `func (r *lakekeeperNamespaceResource) refreshNamespaceProtection(ctx context.Context, state *lakekeeperNamespaceResourceModel) error` — resolves warehouse ID, calls `GetNamespaceProtection(ctx, warehouseID, state.NamespaceID.ValueString())`, sets `state.Protected = types.BoolValue(protected)`.
  - `func namespaceDropConflict(err error) bool` — true when `errors.Is(err, catalog.ErrNamespaceNotEmpty)` or the lowercase error text contains `conflict` or `protected` (iceberg-go does not expose the HTTP status; it maps 409 to `ErrNamespaceNotEmpty` and keeps the server type/message in the error text).
  - Diagnostics:
    - Read protection error: `resp.Diagnostics.AddError("Cannot read namespace protection", err.Error())`.
    - Create/Update protection write error: `resp.Diagnostics.AddError("Cannot set namespace protection", fmt.Sprintf("Unable to set protection for namespace %q, %v", state.Name.ValueString(), err))`.
    - Delete protected: `resp.Diagnostics.AddError("Namespace is protected", fmt.Sprintf("Namespace %q is protected. Set protected = false in its configuration and apply, then destroy it again.", name))`.
    - Delete protection read error (non-404): `resp.Diagnostics.AddError("Cannot read namespace protection", err.Error())`.
    - Delete resolve warehouse error: `resp.Diagnostics.AddError("Cannot resolve warehouse", err.Error())`.
    - Delete drop conflict: `resp.Diagnostics.AddError("Cannot delete namespace", fmt.Sprintf("Lakekeeper refused to delete namespace %q. It may be protected or not empty. If it is protected, set protected = false and apply first; otherwise remove its tables, views and child namespaces. Server response: %v", name, err))`.
    - General drop error keeps existing summary `"REST Catalog API error occurred"` and detail `"Unable to delete namespace %s, %v"`.

Lifecycle behavior:

- **Read:** after `refreshNamespace`, call `refreshNamespaceProtection`; on error add the read-protection diagnostic and return without removing state.
- **Create:** after `refreshNamespace`, persist state (identity + metadata) before setting protection. If planned `Protected` is true, resolve warehouse ID and call `SetNamespaceProtection(ctx, warehouseID, state.NamespaceID.ValueString(), true)`, set `state.Protected` to the returned value, and on error report the set-protection diagnostic (state remains tracked). If planned protection is false, leave `state.Protected = types.BoolValue(false)` (server default). Save state after protection and before managed access as today.
- **Update:** if plan `Protected` is null/unknown treat it as `false`; if it differs from `state.Protected.ValueBool()`, resolve warehouse ID and call `SetNamespaceProtection(ctx, warehouseID, state.NamespaceID.ValueString(), target)`, set `plan.Protected` to the returned actual value. If it does not differ, normalize `plan.Protected` to the planned concrete bool.
- **Delete:** after building the catalog client (and its existing warehouse-not-found early return), resolve the warehouse ID. Read `GetNamespaceProtection`; treat `api.IsNotFound(err)` as "not protected, let DropNamespace decide" and any other error as the read-protection diagnostic, keeping state. If protected is true, emit the protected diagnostic and return without attempting DropNamespace or removing state. Call `cat.DropNamespace`; if `errors.Is(err, catalog.ErrNoSuchNamespace)` remove state; else if `namespaceDropConflict(err)` emit the conflict diagnostic and return; else emit the general drop diagnostic; otherwise remove state. Never call `SetNamespaceProtection(false)`.

- [ ] **Step 1: Write the failing tests**

Update `TestNamespaceReadNotFound` model literal with `Protected: types.BoolNull()`.

Extend `TestNamespaceReadProperties` server handler with:
- `GET /management/v1/warehouse` -> existing warehouse-list JSON containing the warehouse with `"id"`, `"warehouse-id"`, `"project-id"`, `"name":"wh"`, `"status":"active"`, `"protected":false`, storage/delete profiles.
- `GET /management/v1/warehouse/<warehouse>/namespace/<namespace>/protection` -> `{"protected":true}`.
Assert `model.Protected.ValueBool() == true` after Read. Also add a case where the protection route returns 500 and Read reports a diagnostic with summary `"Cannot read namespace protection"` while leaving state non-null.

Add `TestNamespaceDelete` table test in `internal/provider/resource_namespace_unit_test.go`:

- Each case creates an httptest server with routes:
  - `GET /catalog/v1/config` -> config prefix warehouse UUID
  - `GET /management/v1/warehouse` -> warehouse list
  - `GET /management/v1/warehouse/<warehouse>/namespace/<namespace>/protection` -> per-case status/body
  - `DELETE /catalog/v1/<warehouse>/namespaces/sales` -> per-case status/body, increment delete count
- State model has `ID: project+"/wh/sales"`, `NamespaceID: namespace`, `ProjectID`, `WarehouseName: "wh"`, `Name: "sales"`, `ManagedAccess: types.BoolNull()`, `Properties: empty map`, `Comment: ""`, `Protected: types.BoolNull()`.
- Cases and assertions:
  - `protected`: protection route 200 `{"protected":true}`, delete not called; diagnostics contain summary `"Namespace is protected"` and detail contains `protected = false`; `resp.State.Raw.IsNull() == false`.
  - `unprotected`: protection 200 `{"protected":false}`, delete 204; no diagnostics; state removed (`resp.State.Raw.IsNull() == true`).
  - `protection check fails`: protection 500 `{"error":{"code":500,"type":"Test","message":"fail"}}`; summary `"Cannot read namespace protection"`; no delete call; state kept.
  - `drop conflict`: protection 200 false, delete 409 `{"error":{"code":409,"type":"ProtectedNamespaceException","message":"Namespace is protected"}}`; summary `"Cannot delete namespace"`, detail contains `protected = false`; state kept; delete attempted.
  - `namespace gone`: protection 404, delete 404 `{"error":{"code":404,"type":"NoSuchNamespaceException","message":"missing"}}`; no diagnostics; state removed.

Add `TestNamespaceUpdateProtection`:

- Server routes `GET /management/v1/warehouse` (warehouse list) and `POST /management/v1/warehouse/<warehouse>/namespace/<namespace>/protection` returning `{"protected":true}`; capture request body. Any catalog request fails the test.
- State: identity fields, `Properties` empty map, `Comment: ""`, `Protected: types.BoolValue(false)`, `ManagedAccess: types.BoolNull()`.
- Plan: same identity, `Properties` empty map, `Comment: ""`, `Protected: types.BoolValue(true)`, `ManagedAccess: types.BoolNull()`.
- Call `r.Update`; assert no diagnostics, request body `{"protected":true}`, response state `Protected` true, and no catalog request.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `RUN='TestNamespaceReadNotFound|TestNamespaceReadProperties|TestNamespaceDelete|TestNamespaceUpdateProtection|TestNamespaceUpdateProperties|TestNamespaceRejectsReservedProperties' make test`
Expected: FAIL to build (no `Protected` field) and missing delete/protection behavior.

- [ ] **Step 3: Implement the schema, model, protection and delete changes in `internal/provider/resource_namespace.go`**

Use the exact signatures and diagnostics above.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `RUN='TestNamespaceReadNotFound|TestNamespaceReadProperties|TestNamespaceDelete|TestNamespaceUpdateProtection|TestNamespaceUpdateProperties|TestNamespaceRejectsReservedProperties' make test`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -- internal/provider/resource_namespace.go internal/provider/resource_namespace_unit_test.go
git commit -m "feat(namespace): enforce namespace protection"
```

---

### Task 5: Data source protection and properties

**Files:**
- Modify: `internal/provider/datasource_namespace.go`
- Rename/Modify: `internal/provider/datasource_namespace_test.go` -> `internal/provider/datasource_namespace_unit_test.go`

**Interfaces:**
- Consumes: Task 1 `GetNamespaceProtection`; Task 2 `namespaceMetadataFromProperties`, `namespacePropertiesValue`.
- Produces:
  - Model adds `Protected types.Bool `tfsdk:"protected"``, `Properties types.Map `tfsdk:"properties"``, `Comment types.String `tfsdk:"comment"``.
  - Schema adds computed `protected` (description `Whether the namespace is protected from deletion.`), `properties` (`MapAttribute{Computed: true, ElementType: types.StringType}`, description `User properties stored on the namespace, excluding \`namespace_id\`, \`comment\` and \`location\`.`), `comment` (description `The namespace comment, or an empty string when it has none.`).
  - Schema `MarkdownDescription` updated to: `Read an existing namespace by its project, warehouse UUID and dotted path. Returns its user properties, comment and protection flag. Verifies the warehouse belongs to the project. Requires OpenFGA to read managed access. No resources or permissions are changed.`
  - `type namespaceReadResult struct { NamespaceID string; Protected bool; Properties map[string]string; Comment string; Managed bool }`
  - `func readExistingNamespace(ctx context.Context, client *api.Client, project, warehouse, name string) (*namespaceReadResult, error)`

Behavior:

- `readExistingNamespace` keeps existing UUID/path/warehouse/path verification, then uses `namespaceMetadataFromProperties(result.Properties)` for the namespace UUID, user properties and comment (invalid UUID error stays `catalog returned an invalid namespace_id`). It calls `GetNamespaceManagedAccess` and `GetNamespaceProtection(ctx, warehouse, namespaceID)` and returns all details in `namespaceReadResult`.
- `Read` sets `NamespaceID`, `ManagedAccess`, `Protected`, `Comment`, and `Properties` via `namespacePropertiesValue` (empty map non-null) before `resp.State.Set`.

- [ ] **Step 1: Rename the unit test file and write the failing test updates**

Run: `git mv internal/provider/datasource_namespace_test.go internal/provider/datasource_namespace_unit_test.go`

In `internal/provider/datasource_namespace_unit_test.go`:
- Initialize model with `Protected: types.BoolNull(), Properties: types.MapNull(types.StringType), Comment: types.StringNull()`.
- Extend the handler:
  - `GET /management/v1/warehouse/<warehouse>/namespace/<namespace>/protection`: for new scenario `"protection error"` return 500 `{"error":{"code":500,"type":"Test","message":"protection"}}`; otherwise return `{"protected":true}`.
  - Catalog namespace response properties become `{"namespace_id": id, "comment": "hello", "owner": "me"}` (preserve scenario tweaks for missing UUID).
- Add `"protection error"` to the scenario list.
- On the `nested` success scenario assert `model.Protected.ValueBool() == true`, `model.Comment.ValueString() == "hello"`, and `model.Properties.ElementsAs` equals `map[string]string{"owner":"me"}` (no `namespace_id`, no `comment`).

- [ ] **Step 2: Run the tests to verify they fail**

Run: `RUN=TestExistingNamespaceRead make test`
Expected: FAIL to build with missing model fields/schema attributes and no protection request handling.

- [ ] **Step 3: Implement the data source changes in `internal/provider/datasource_namespace.go`**

Use the exact types, function signature and behavior above. Keep the verifying order: validate inputs/warehouse/path before any namespace property or protection call.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `RUN=TestExistingNamespaceRead make test`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -- internal/provider/datasource_namespace.go internal/provider/datasource_namespace_unit_test.go
git commit -m "feat(namespace): expose protection and properties on data source"
```

---

### Task 6: Resource acceptance tests

**Files:**
- Modify: `internal/provider/resource_namespace_test.go`

**Interfaces:**
- Consumes: resource schema/behavior from Tasks 3 and 4; `testutil.TestLakekeeperClient`; `api.Client.LoadNamespace`, `GetNamespaceProtection`, `SetNamespaceProtection`; iceberg catalog `LoadNamespaceProperties`.
- Produces test helper functions in `resource_namespace_test.go`:
  - `func testAccCheckNamespaceProperties(resourceName string, want map[string]string) resource.TestCheckFunc` — reads the namespace's catalog properties, deletes the server-managed `namespace_id` and `location`, and asserts `maps.Equal(props, want)`; `want` includes `comment` only when non-empty.
  - `func testAccCheckNamespaceProtection(resourceName, warehouseID string, want bool) resource.TestCheckFunc` — reads `namespace_id` from Terraform state and calls `testutil.TestLakekeeperClient.GetNamespaceProtection(context.Background(), warehouseID, namespaceID)`.

Add acceptance tests (all use `resource.ParallelTest`, `testAccProtoV6ProviderFactories`, and `CheckDestroy: testAccCheckLakekeeperNamespaceDestroy`):

- [ ] **Step 1: Write the tests**

`TestAccLakekeeperNamespace_properties`:
- Setup project, warehouse and random name (`testutil.CreateProject`, `testutil.CreateWarehouse(t, project.ID, fmt.Sprintf("key-prefix-%d", rand.Int()))`, `acctest.RandString(8)`).
- Step 1: config with `comment = "created by test"`, `properties = { owner = "data", tier = "gold" }`. Check `properties.% = "2"`, `properties.owner = "data"`, `properties.tier = "gold"`, no `properties.location`, `comment = "created by test"`, and `testAccCheckNamespaceProperties("lakekeeper_namespace.this", map[string]string{"owner":"data","tier":"gold","comment":"created by test"})`; then import verify step (`ImportStateVerify: true`).
- Step 2: config with `comment = ""` and `properties = { owner = "analytics" }`. Check `properties.% = "1"`, `properties.owner = "analytics"`, `resource.TestCheckNoResourceAttr("lakekeeper_namespace.this", "properties.tier")`, `comment = ""`, and `testAccCheckNamespaceProperties(..., map[string]string{"owner":"analytics"})`; import verify step.
- Step 3 (omission preserves): config with both `properties` and `comment` attributes omitted. Check `properties.owner = "analytics"`, `properties.% = "1"`, `comment = ""`; rely on the test framework's empty-plan check (no `ExpectNonEmptyPlan`).
- Step 4 (clear map): config with `properties = {}` and `comment` omitted. Check `properties.% = "0"` and `testAccCheckNamespaceProperties(..., map[string]string{})`; import verify step.

`TestAccLakekeeperNamespace_protection`:
- Config function `config(protected bool)` sets `protected = %t`.
- Step 1: `protected = true`; check `protected = "true"` and `testAccCheckNamespaceProtection("lakekeeper_namespace.this", warehouse.ID, true)`; import verify step.
- Step 2: `protected = false`; check `protected = "false"` and server false; import verify step.
- Step 3 (drift): `PreConfig` calls:
  ```go
  ctx := context.Background()
  ns, err := testutil.TestLakekeeperClient.LoadNamespace(ctx, project.ID, warehouse.ID, []string{rName})
  if err != nil { t.Fatalf("could not read namespace: %v", err) }
  if _, err := testutil.TestLakekeeperClient.SetNamespaceProtection(ctx, warehouse.ID, ns.Properties["namespace_id"], true); err != nil {
      t.Fatalf("could not protect namespace outside Terraform: %v", err)
  }
  ```
  with the same `protected = false` config, `ConfigPlanChecks.PreApply` containing `plancheck.ExpectResourceAction("lakekeeper_namespace.this", plancheck.ResourceActionUpdate)`, and checks that `protected` and the server are false after apply.

`TestAccLakekeeperNamespace_protectedDeleteFails`:
- Config function `config(protected bool)`.
- Step 1: `protected = true`; check `protected = "true"`.
- Step 2: same config with `Destroy: true`, `ExpectError: regexp.MustCompile(`(?s)Namespace is protected.*protected = false`)`.
- Step 3: `protected = false`; check `protected = "false"` so the test's final destroy succeeds.

- [ ] **Step 2: Compile the acceptance tests without a server**

Run: `go vet -tags acceptance ./internal/provider/`
Expected: PASS (no compile errors).

- [ ] **Step 3: Run the new acceptance tests against the local stack**

If Docker is available:
```bash
make testacc-up
RUN='TestAccLakekeeperNamespace_properties$' make testacc
RUN='TestAccLakekeeperNamespace_protection$' make testacc
RUN='TestAccLakekeeperNamespace_protectedDeleteFails$' make testacc
```
Expected: PASS for all three tests. If `docker` is unavailable (it is not on `PATH` in this environment), record that the acceptance run was not executed and do not claim it passed.

- [ ] **Step 4: Commit**

```bash
git add -- internal/provider/resource_namespace_test.go
git commit -m "test(namespace): cover protection and properties"
```

---

### Task 7: Data source acceptance test

**Files:**
- Create: `internal/provider/datasource_namespace_test.go`

**Interfaces:**
- Consumes: Task 5 data source fields; `testutil.CreateNamespace`, `testutil.TestLakekeeperClient`, iceberg catalog clients.
- Produces: `TestAccDataLakekeeperNamespace_basic` acceptance test.

- [ ] **Step 1: Write the test**

`TestAccDataLakekeeperNamespace_basic`:
- Setup `project := testutil.CreateProject(t)`, `warehouse := testutil.CreateWarehouse(t, project.ID, fmt.Sprintf("key-prefix-%d", rand.Int()))`, `rName := acctest.RandString(8)`, `testutil.CreateNamespace(t, project.ID, warehouse, rName)`.
- Outside Terraform, create a catalog client and call:
  - `cat.UpdateNamespaceProperties(ctx, catalog.ToIdentifier(rName), nil, map[string]string{"owner":"data","comment":"hello"})`
  - `props, err := cat.LoadNamespaceProperties(ctx, catalog.ToIdentifier(rName))`; `nsID := props["namespace_id"]`
  - `testutil.TestLakekeeperClient.SetNamespaceProtection(ctx, warehouse.ID, nsID, true)`
  - Register `t.Cleanup` that calls `SetNamespaceProtection(..., false)` (registered after `CreateNamespace`, so it runs before that helper's drop cleanup).
- Run `resource.ParallelTest` with a single step whose config is:
  ```hcl
  data "lakekeeper_namespace" "this" {
    project_id   = "<project.ID>"
    warehouse_id = "<warehouse.ID>"
    name         = "<rName>"
  }
  ```
  Check `data.lakekeeper_namespace.this` attributes:
  - `id` = `<project.ID>/<warehouse.ID>/<nsID>`
  - `namespace_id` = `<nsID>`
  - `protected` = `"true"`
  - `comment` = `"hello"`
  - `properties.%` = `"1"`, `properties.owner` = `"data"`
  - `resource.TestCheckNoResourceAttr("data.lakekeeper_namespace.this", "properties.namespace_id")` and the same for `properties.comment`.

- [ ] **Step 2: Compile the acceptance test**

Run: `go vet -tags acceptance ./internal/provider/`
Expected: PASS.

- [ ] **Step 3: Run the acceptance test against the local stack**

If Docker is available:
```bash
make testacc-up
RUN='TestAccDataLakekeeperNamespace_' make testacc
```
Expected: PASS. If Docker is unavailable, record that the acceptance run was not executed.

- [ ] **Step 4: Commit**

```bash
git add -- internal/provider/datasource_namespace_test.go
git commit -m "test(namespace): cover data source protection and properties"
```

---

### Task 8: Docs, examples, guides, diagram, graph and final verification

**Files:**
- Modify: `examples/resources/lakekeeper_namespace/resource.tf`
- Generated (via `make generate`, do not hand-edit): `docs/resources/namespace.md`, `docs/data-sources/namespace.md`
- Modify: `contributing/add-api-method.md`; verify `contributing/add-resource.md`
- Modify: `architecture/domain-model.json`, `architecture/README.md`; render `architecture/domain-model-*.svg` and `architecture/domain-model.html` if tooling allows
- Generated: `graphify-out/graph.json`

**Interfaces:**
- Consumes: all schema descriptions and examples from Tasks 1-7.
- Produces: regenerated documentation, updated guide, updated domain-model diagram source (and renders when Archify is available), rebuilt graph.

- [ ] **Step 1: Update the example and guide**

`examples/resources/lakekeeper_namespace/resource.tf`:

```hcl
resource "lakekeeper_namespace" "example" {
  project_id     = "891d18c8-1da4-471e-89f1-6e43eb4dcb38"
  warehouse_name = "warehouse_example"
  name           = "namespace_name"
  protected      = false
  comment        = "Managed by Terraform"
  properties = {
    owner = "data-platform"
  }
}
```

`contributing/add-api-method.md`:
- Change the `protection.go` row in the file table to: `protection flags for tables, views, generic tables and namespaces`.
- In the `Not found and removing from state` section, extend the `resource_namespace.go` bullet with: `Read also loads the namespace's properties and protection; a protection lookup failure is reported as an error and never removes the namespace from state.`
- Review `contributing/add-resource.md`; it needs no wording change because it only points at `resource_namespace.go` for the composite ID format and unexported type naming (verified unchanged).

- [ ] **Step 2: Regenerate docs**

Run: `make generate`
Inspect `git diff -- docs/resources/namespace.md docs/data-sources/namespace.md`: the resource page must list `comment`, `properties`, `protected` under Optional and the data source page must list them under Read-Only. Do not edit those files manually.

- [ ] **Step 3: Update the domain-model diagram source**

In `architecture/domain-model.json`, in the `namespace` type:
- Add attributes after `warehouse_name`:
  ```json
  {
    "name": "protected",
    "type": "boolean"
  },
  {
    "name": "properties",
    "type": "map<string,string>"
  },
  {
    "name": "comment",
    "type": "string"
  }
  ```
- Update the `resource_namespace.go` source entry `line`/`end_line` to the exact bounds of `func (r *lakekeeperNamespaceResource) Schema` in the committed file. Find them with:
  ```bash
  grep -n 'func (r \*lakekeeperNamespaceResource) Schema' internal/provider/resource_namespace.go
  ```
  and the matching closing `}` line after it.

Then render:
```bash
make diagrams-render DIAGRAMS=domain-model
```
- If rendering succeeds, it updates `architecture/domain-model-light.svg`, `-dark.svg`, `domain-model.html`, and commit the result; then update the `[Domain model](#domain-model)` row's `Last checked` in `architecture/README.md` to `2026-12-18`.
- `archify` is not on `PATH` in this environment (Node, Chrome and `uv` are installed, `archify` and `docker` are not). If `make diagrams-render` exits with `Archify not found`, do not hand-edit the generated SVG/HTML; commit the JSON change, leave the drift-table date unchanged, and report the blocked render in the final summary.

- [ ] **Step 4: Rebuild the shared knowledge graph**

Run: `make graph`
Expected: `uv` is available; it rewrites `graphify-out/graph.json`. Inspect the diff and keep only the generated graph change.

- [ ] **Step 5: Run final verification**

Run:
```bash
make reviewable
go vet -tags acceptance ./internal/provider/
```
Expected: PASS; commit any formatting/generated changes produced by `make reviewable` as part of this task.

Then, when the environment allows:
```bash
make lint
```
Expected: PASS. If Docker is unavailable, run `make lint-golangci lint-examples-tf lint-examples-sh lint-actions lint-generated` and record that `lint-links` (Docker) was not run.

If Docker is available, run the acceptance tests once more (or rely on the Task 6/7 runs):
```bash
make testacc-up
RUN='TestAccLakekeeperNamespace_properties$' make testacc
RUN='TestAccLakekeeperNamespace_protection$' make testacc
RUN='TestAccLakekeeperNamespace_protectedDeleteFails$' make testacc
RUN='TestAccDataLakekeeperNamespace_' make testacc
make testacc-down
```

- [ ] **Step 6: Commit**

```bash
git add -- examples/resources/lakekeeper_namespace/resource.tf docs/resources/namespace.md docs/data-sources/namespace.md contributing/add-api-method.md architecture/domain-model.json architecture/README.md architecture/domain-model-light.svg architecture/domain-model-dark.svg architecture/domain-model.html graphify-out/graph.json
git commit -m "docs(namespace): document protection and properties"
```

(Include the rendered SVG/HTML paths only if the render succeeded; never stage unrelated files.)
