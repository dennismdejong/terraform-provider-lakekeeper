# Warehouse format-version policy and managed-by design

Date: 2026-12-18
Issue: [#67](https://github.com/lakekeeper/terraform-provider-lakekeeper/issues/67)
Branch: `feat/warehouse-format-version-policy-managed-by`

## Intent

Lakekeeper's warehouse API now carries two pieces of configuration that the
provider does not expose yet:

- the **format-version policy**: which Iceberg table format versions
  (`allowed_format_versions`, a non-empty subset of `[1, 2, 3]`) may be used and
  which one is the `default_format_version`;
- the **managed-by marker** (`managed_by`): `self-managed` (default) or
  `instance-admin`.

Issue #67 asks the provider to manage both on `lakekeeper_warehouse` and expose
them on the `lakekeeper_warehouse` data source, including create, in-place
updates through the dedicated endpoints, import, drift visibility and clear
errors when the caller lacks the required privilege.

## Goals

- Add `allowed_format_versions`, `default_format_version` and `managed_by` to the
  `lakekeeper_warehouse` resource and data source schemas and models.
- Send them on create when supplied; omit omitted/unknown Optional+Computed
  values rather than sending zero values.
- Reconcile updates through the dedicated Lakekeeper endpoints, never by
  replacing the full warehouse:
  - `POST /management/v1/warehouse/{warehouse_id}/format-version-policy`
    (`allowed-format-versions` required, `default-format-version` optional);
  - `POST /management/v1/warehouse/{warehouse_id}/managed-by`.
- Read the values back from `GetWarehouse` so refresh, plan drift, import and
  the data source reflect server state.
- Reject a default version outside the allowed set (including after narrowing
  the allowed set), with a clear error telling the user to choose a valid
  default.
- Turn a 403 from the managed-by path into a clear instance-admin privilege
  error; keep the generic error for other failures.
- Cover the behavior with unit and acceptance tests, generated docs, examples
  and the required architecture/graph artifacts.

## Non-goals

- No changes to Lakekeeper's Go SDK or its façades.
- No new provider resource or data source.
- No full-warehouse update endpoint (none exists in the API scope for this
  change); do not touch unrelated unconditional updates such as active,
  storage, delete profile or managed-access behavior.
- No table-level format-version selection.
- No `CHANGELOG.md` or `.release-please-manifest.json` edits (release-please).
- No attempt to make `managed_by` changes succeed for a non-instance-admin
  caller, and no local-stack configuration change to grant that privilege.

## Anti-goals

- Do not send `0`, empty strings or empty slices for unset Optional+Computed
  fields on create.
- Do not silently drop or overwrite a default that falls outside a newly
  narrowed allowed set.
- Do not treat removing an attribute from configuration as a request to clear
  it; standard Optional+Computed behaviour with `UseStateForUnknown` keeps the
  prior value.
- Do not import the Lakekeeper Go SDK outside `internal/provider/api`; the
  `lakekeeper-sdk` depguard rule forbids it.
- Do not return framework diagnostics from the `warehouse` module; conversions
  return Go errors.

## Constraints and verified facts

- Terraform Plugin Framework pinned versions in `go.mod`:
  `terraform-plugin-framework v1.19.0`, `terraform-plugin-framework-validators
  v0.19.0`. Verified APIs exist:
  - `rschema.SetAttribute` with `ElementType`, `Optional`, `Computed`,
    `Validators []validator.Set`, `PlanModifiers []planmodifier.Set`;
  - `dschema.SetAttribute` with `ElementType` and `Computed`;
  - `setplanmodifier.UseStateForUnknown()`;
    `int64planmodifier.UseStateForUnknown()`;
    `stringplanmodifier.UseStateForUnknown()`;
  - `setvalidator.SizeAtLeast(1)`; `setvalidator.ValueInt64sAre(...)`;
    `int64validator.OneOf(1, 2, 3)`; `stringvalidator.OneOf(...)`;
  - `types.SetValueMust(types.Int64Type, []attr.Value{...})`.
- Go SDK pin: `github.com/lakekeeper/go-lakekeeper
  v0.1.1-0.20261211101656-0356f14cf3bf`. Verified generated API:
  - `WarehouseAPI.UpdateWarehouseFormatVersionPolicy(ctx, warehouseID)`
    returns a builder whose `.UpdateWarehouseFormatVersionPolicyRequest(value)`
    takes the request by value; `.Execute()` returns
    `(*GetWarehouseResponse, *http.Response, error)`, request body built from
    `managementv1.NewUpdateWarehouseFormatVersionPolicyRequest([]int32)` with
    `SetDefaultFormatVersion(int32)`.
  - `WarehouseAPI.SetWarehouseManagedBy(ctx, warehouseID)` returns a builder
    whose `.SetWarehouseManagedByRequest(value)` takes the request by value;
    body from `managementv1.NewSetWarehouseManagedByRequest(managementv1.ManagedBy)`,
    where `ManagedBy` is a string alias with `MANAGEDBY_SELF_MANAGED` (`"self-managed"`)
    and `MANAGEDBY_INSTANCE_ADMIN` (`"instance-admin"`).
  - `GetWarehouseResponse` and `CreateWarehouseRequest` expose
    `AllowedFormatVersions []int32`, `DefaultFormatVersion NullableInt32`,
    `ManagedBy *ManagedBy`; `CreateWarehouseRequest` also has setters.
  - `NullableInt32.Get()` returns `*int32`, nil when absent or explicit null.
- Local acceptance stack (`run/docker-compose.yml`) sets no
  `LAKEKEEPER__INSTANCE_ADMINS`; the test principal is not an instance admin.
  Successful changes to `managed_by` therefore cannot be acceptance-tested
  against this stack; see Testing below.
- Current repository paths (verified): existing example directories are
  `examples/resources/lakekeeper_warehouse/` (including `import.sh`) and
  `examples/data-sources/lakekeeper_warehouse/`.

## Approaches considered

1. **Extend the warehouse module and add API client wrappers for the dedicated
   endpoints (chosen).** Keeps all schema/model/conversion logic in
   `internal/provider/warehouse`, adds SDK-neutral fields/methods in
   `internal/provider/api`, and leaves `resource_warehouse.go` with lifecycle
   orchestration. Matches the repository's module boundaries and guides.
2. **Full warehouse PUT on update.** There is no full-update endpoint in scope
   (the SDK exposes targeted endpoints such as storage, delete profile,
   format-version policy and managed-by). Sending a whole spec would risk
   overwriting unrelated fields and is not supported by the current client
   surface. Rejected.
3. **Raw HTTP request through `Client.do`.** The SDK already exposes generated
   methods for both endpoints; the contributor guide says to call the generated
   client, and raw requests bypass wrapper conventions. Rejected.
4. **Change the SDK façade upstream first.** Not needed: the generated client
   embedded in `c.sdk` already has both methods, and the existing provider
   already calls generated methods directly for missing façade features.
   Rejected as unnecessary scope.

## Decided design

### Schema and model

Resource (`warehouse.ResourceSchema`, `ResourceModel`):

- `allowed_format_versions`: `rschema.SetAttribute{ElementType: types.Int64Type,
  Optional: true, Computed: true, Validators: [setvalidator.SizeAtLeast(1),
  setvalidator.ValueInt64sAre(int64validator.OneOf(1, 2, 3))], PlanModifiers:
  [setplanmodifier.UseStateForUnknown()]}`.
- `default_format_version`: `rschema.Int64Attribute{Optional: true, Computed:
  true, Validators: [int64validator.OneOf(1, 2, 3)], PlanModifiers:
  [int64planmodifier.UseStateForUnknown()]}`. The `OneOf` validator is an
  additive guard for the `[1, 2, 3]` value domain; membership in the allowed set
  is validated in the model conversion.
- `managed_by`: `rschema.StringAttribute{Optional: true, Computed: true,
  Validators: [stringvalidator.OneOf(api.WarehouseManagedBySelfManaged,
  api.WarehouseManagedByInstanceAdmin)], PlanModifiers:
  [stringplanmodifier.UseStateForUnknown()]}`.
- Model fields on both `ResourceModel` and `DataSourceModel`:
  `AllowedFormatVersions types.Set`, `DefaultFormatVersion types.Int64`,
  `ManagedBy types.String`.

Data source (`warehouse.DataSourceSchema`): the same three attributes as
`Computed` only, with resource descriptions reused for consistency.

Descriptions are the docs source; exact strings are fixed in the implementation
plan.

### API client layer

- Add constants in `internal/provider/api/constants.go`:
  `WarehouseManagedBySelfManaged = "self-managed"` and
  `WarehouseManagedByInstanceAdmin = "instance-admin"`.
- Add to `api.Warehouse`: `AllowedFormatVersions []int32`,
  `DefaultFormatVersion *int32`, `ManagedBy string`.
- Add to `api.CreateWarehouseRequest`: same three fields; `nil` slice,
  `nil` pointer and `""` mean "omit on create".
- `CreateWarehouse` sets SDK body fields only when provided (length > 0,
  pointer non-nil, non-empty string).
- `GetWarehouse` converts:
  - `AllowedFormatVersions` from the response slice;
  - `DefaultFormatVersion`: non-nil pointer when `NullableInt32.Get()` is
    non-nil, otherwise `nil`;
  - `ManagedBy`: absent/nil response marker maps to
    `WarehouseManagedBySelfManaged`; any value other than the two constants is a
    conversion error wrapped in `*api.Error` (message
    `incorrect managed_by: <value>, valid: [self-managed,instance-admin]`).
- New methods on `*api.Client`:
  - `UpdateWarehouseFormatVersionPolicy(ctx context.Context, warehouseID string, allowedFormatVersions []int32, defaultFormatVersion *int32) error`
  - `SetWarehouseManagedBy(ctx context.Context, warehouseID string, managedBy string) error`
  Both discard the returned `GetWarehouseResponse`, re-fetch `GetWarehouse` in
  the resource as today, and wrap errors with `wrapGenErr` using operation names
  `"update warehouse format version policy"` and `"set warehouse managed by"`.

### Warehouse module conversions and validation

- New file `internal/provider/warehouse/format_version_policy.go`:
  - `func (m ResourceModel) FormatVersionPolicy() (allowed []int32, defaultFormatVersion *int32, err error)`
    for create: null/unknown allowed -> `nil` (omitted); null/unknown default ->
    `nil`; a known empty allowed set is an error; values outside `1..3` are
    errors; if allowed is known and default is known, default must be in
    allowed, otherwise an error naming both and the sorted allowed list.
  - `func (m ResourceModel) FormatVersionPolicyUpdate() (allowed []int32, defaultFormatVersion *int32, err error)`
    for the policy endpoint: allowed must be known and non-empty (clear error
    otherwise); default may be null/unknown (omitted); same value/membership
    validation.
  - Output allowed values are sorted ascending for deterministic requests and
    messages.
- `ResourceModel.WarehouseRequest` populates `AllowedFormatVersions`,
  `DefaultFormatVersion` via `FormatVersionPolicy()` and `ManagedBy` via
  `managedByFromModel(m.ManagedBy)`. `managedByFromModel` returns `""` for
  null/unknown and rejects values other than the two constants with
  `incorrect managed_by: <value>, valid: [self-managed,instance-admin]`.
- Server read conversion (`readServerWarehouse`, shared by `Refresh` and
  `DataSourceModelFromAPI`):
  - `AllowedFormatVersions` -> known set of `types.Int64` via
    `types.SetValueMust`;
  - `DefaultFormatVersion == nil` -> `types.Int64Null()`, else
    `types.Int64Value(int64(*v))`;
  - `ManagedBy` -> validated against the two constants, unknown values error
    (defensive mirror of the API conversion); `serverWarehouse` carries the
    three fields and `Refresh`/`DataSourceModelFromAPI` write them out.

### Resource lifecycle

- Create: `WarehouseRequest` already carries the new fields, so create sends
  them when set. On a 403 from `CreateWarehouse` when the request had
  `managed_by = instance-admin`, append the instance-admin privilege hint to
  the diagnostic.
- Update:
  - Compute changed flags with `types.Set.Equal` for
    `allowed_format_versions`, `types.Int64.Equal` for `default_format_version`
    (combined as format-version policy changed) and `types.String.Equal` for
    `managed_by`.
  - If the policy changed, call `plan.FormatVersionPolicyUpdate()` before any
    mutations (so an invalid membership cannot follow a partial update) and
    surface its Go error as diagnostic summary `Invalid format version policy`.
  - Call `UpdateWarehouseFormatVersionPolicy` only when the policy changed; call
    `SetWarehouseManagedBy` only when `managed_by` changed. Place the calls
    after the existing protection block and before storage/delete/read, or
    otherwise before the final `GetWarehouse`/`Refresh`. Do not make the
    existing unconditional active/storage/managed-access calls conditional.
  - For managed-by errors, a small pure helper
    `managedByPrivilegeHint(err error) string` returns
    `"setting or clearing managed_by requires instance-admin privilege"` for
    HTTP 403 and `""` otherwise; append it to the diagnostic detail.
  - Final `GetWarehouse` + `warehouse.Refresh(plan, wh)` re-reads server state
    including the new fields.
- Read/import: `warehouse.Refresh(state, wh)` fills the new fields from the
  server; no extra endpoint call.
- Data source: `DataSourceModelFromAPI` fills the three fields;
  `datasource_warehouse.go` needs no lifecycle change.

### Testing

- `internal/provider/api`:
  - `wire_test.go`: canned routes and steps for the two new endpoints, a
    create-with-fields step, and `-update` regeneration/review of
    `testdata/wire.golden` showing omission on existing creates, bodies with
    and without `default-format-version`, managed-by body, and the new fields
    on `GetWarehouse`.
  - `client_test.go`: conversion tests for nil managed-by -> `self-managed`,
    unknown managed-by -> error, nullable default absent -> `nil`, present
    values; 403 status wrapping for both new methods.
- `internal/provider/warehouse`:
  - `schema_test.go`: decode tests assert the new attributes are present.
  - `warehouse_request_test.go`: create inclusion/omission, validation errors
    (empty set, out-of-range values, default not in allowed, invalid
    managed_by), and `FormatVersionPolicyUpdate` cases including unknown allowed.
  - `refresh_test.go`: update shared `serverWarehouse` helper and full-model
    expectations; add server-wins assertions for policy and managed_by, nullable
    default, and unknown managed_by error.
- `internal/provider`:
  - New untagged `resource_warehouse_unit_test.go` tests
    `managedByPrivilegeHint` for 403, non-403 and non-API errors.
  - Acceptance (`resource_warehouse_test.go`, `//go:build acceptance`): create
    with restricted allowed set + explicit default and checks; in-place update
    of default only and allowed only (plan action Update); import verify with
    `storage_profile.s3.credential` ignored; removing the three attributes from
    config gives an empty plan and keeps prior values; invalid default after
    narrowing allowed gives the clear membership error; drift on the format
    version policy mutated out of band is detected and repaired; managed_by
    defaults to `self-managed` and is visible; changing to `instance-admin`
    (update and create) returns the clear instance-admin privilege error in the
    local non-admin stack.
  - Data source acceptance (`datasource_warehouse_test.go`): extend the basic
    test to assert `managed_by`, `default_format_version` and
    `allowed_format_versions` defaults from the testutil warehouse.
- Managed-by success acceptance limitation: because the local stack has no
  instance-admin configured, the successful change to/from `instance-admin` and
  out-of-band `managed_by` drift are not acceptance-tested. API wire tests pin
  the request shape, Refresh tests pin server-wins drift (including
  `managed_by`), and acceptance pins the 403 error wording.

### Documentation, examples and required artifacts

- Update schema `MarkdownDescription`s and run `make generate` so
  `docs/resources/warehouse.md` and `docs/data-sources/warehouse.md` are
  regenerated (never hand-edit `docs/`).
- Update `examples/resources/lakekeeper_warehouse/resource.tf` to show
  `allowed_format_versions`, `default_format_version` and `managed_by`; keep
  `terraform fmt` valid. `examples/data-sources/lakekeeper_warehouse/data-source.tf`
  needs no change; `import.sh` stays.
- Architecture drift: source changes touch
  `warehouse-module`, `domain-model` and `package-layers` JSON sources. Update
  cited line ranges (new `format_version_policy.go` included where relevant),
  show the format-version policy/managed_by conversions and dedicated endpoints
  in the warehouse module diagram, update `architecture/README.md` warehouse
  module prose and drift-table source list, and attempt
  `make diagrams-render DIAGRAMS="warehouse-module domain-model package-layers"`
  (if Archify/Chrome are unavailable, leave SVGs and dates untouched and
  report). Rebuild `graphify-out/graph.json` with `make graph` if uv tooling
  works; otherwise report.
- Do not touch `CHANGELOG.md` or `.release-please-manifest.json`.

## Left to the builder

- Follow the implementation plan
  `docs/superpowers/plans/2026-12-18-warehouse-format-version-policy.md` task by
  task, using TDD and the exact signatures/values pinned there.
- Verify the SDK builder calls compile exactly as described (value-typed request
  builders and `NullableInt32` access); adjust only if the pinned module cache
  differs from the verified facts above.
- Run `make reviewable`, `make lint` (noting Docker is required for
  `lint-links` and uv for zizmor) and targeted acceptance tests when Docker is
  available; record any environment-imposed skips (acceptance stack, Archify
  render, graph rebuild) in the final report.
