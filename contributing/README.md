# Contributor guides

Task guides for changing the provider: which files to create or edit, in what order, and which existing file to copy from. For how the provider is built and why, see the diagrams in [`architecture/README.md`](../architecture/README.md); the guides link there rather than repeat it. For setup, tests, commits and pull requests, see [`CONTRIBUTING.md`](../CONTRIBUTING.md).

Every guide has the same four sections: **Before you start** (the relevant diagram), **Steps**, **Pitfalls** and **Before you open the PR** (a checklist).

## Guides

- [Add a resource or data source](add-resource.md): read before adding a new `lakekeeper_*` resource or data source, other than an assignment resource. It also defines the internal ID.
- [Add an assignment resource](add-assignment-resource.md): read before adding or changing a `lakekeeper_*_assignment` resource: a new grant type, a new assignee at an existing kind of scope, or a new kind of scope.
- [Add an API method](add-api-method.md): read before calling a Lakekeeper endpoint that `*api.Client` has no method for yet, instead of importing the Lakekeeper Go SDK in a resource.
- [Testing](testing.md): read before writing or running tests. Which kind of test to write, its build tag, the shared helpers, and how to run one test against the local stack.

## Guides and their sources

Each guide and the source files its steps follow. When your change touches one of these files, check that the guide still matches, and update it in the same pull request.

| Guide | Source it follows |
| --- | --- |
| [Add a resource or data source](add-resource.md) | `internal/provider/registry.go`, `internal/provider/provider.go`, `internal/provider/resource_project.go`, `internal/provider/resource_user.go`, `internal/provider/resource_role.go`, `internal/provider/resource_namespace.go`, `internal/provider/resource_generic_table.go`, `internal/provider/datasource_role.go`, `internal/provider/datasource_project.go`, `internal/provider/datasource_server_info.go`, `internal/provider/datasource_whoami.go`, `internal/provider/datasource_namespace.go`, `internal/provider/datasource_generic_table.go`, `internal/provider/datasource_generic_tables.go`, `internal/provider/resource_role_test.go`, `internal/provider/resource_project_test.go`, `internal/provider/datasource_project_test.go`, `examples/README.md`, `tools/tools.go` |
| [Add an assignment resource](add-assignment-resource.md) | `internal/provider/assignment_descriptor.go`, `internal/provider/assignment_resource.go`, `internal/provider/assignment_adapter.go`, `internal/provider/assignment_adapter_*.go`, `internal/provider/assignment_validators.go`, `internal/provider/resource_*_assignment.go`, `internal/provider/resource_*_assignment_test.go`, `internal/provider/assignment_*_unit_test.go`, `internal/provider/assignment_memory_adapter_test.go`, `internal/provider/api/constants.go`, `internal/provider/api/permissions.go`, `internal/provider/api/namespaces.go`, `examples/resources/lakekeeper_*_assignment/` |
| [Add an API method](add-api-method.md) | `internal/provider/api/client.go`, `internal/provider/api/client_test.go`, `internal/provider/api/wire_test.go`, `internal/provider/api/testdata/wire.golden`, `internal/provider/api/management.go`, `internal/provider/api/warehouses.go`, `internal/provider/api/storage.go`, `internal/provider/api/permissions.go`, `internal/provider/api/namespaces.go`, `internal/provider/api/constants.go`, `internal/provider/api/protection.go`, `internal/provider/api/generic_tables.go`, `internal/provider/api/task_queues.go`, `internal/provider/api/tasks.go`, `internal/provider/api/warehouse_statistics.go`, `internal/provider/api/deleted_tabulars.go`, `internal/provider/resource_warehouse.go`, `internal/provider/resource_namespace.go`, `.golangci.yml` |
| [Testing](testing.md) | `Makefile`, `run/docker-compose.yml`, `internal/provider/provider_test.go`, `internal/provider/testutil/helpers.go`, `internal/provider/assignment_memory_adapter_test.go`, `internal/provider/assignment_helpers_unit_test.go`, `internal/provider/assignment_unit_test.go`, `internal/provider/assignment_warehouse_unit_test.go`, `internal/provider/assignment_adapter_project_unit_test.go`, `internal/provider/resource_role_test.go`, `internal/provider/resource_warehouse_test.go`, `internal/provider/resource_warehouse_user_assignment_test.go`, `internal/provider/drift_helpers_test.go`, `internal/provider/datasource_project_test.go`, `internal/provider/warehouse/refresh_test.go`, `.github/workflows/test.yml` |
