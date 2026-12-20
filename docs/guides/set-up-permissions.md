---
page_title: "Set Up Permissions"
subcategory: ""
description: |-

---

# Set Up Permissions

This guide explains how to manage users, projects, warehouses, roles, and permission assignments in Lakekeeper using Terraform.

## Load the Default Project (or create a new one)

First, retrieve the default project used as a base for assigning users and roles:

```hcl
data "lakekeeper_default_project" "default" {}
```

This allows other resources to reference the `project_id` consistently.

You can also create a seperate project in case of large company setup.

```terraform
resource "lakekeeper_project" "project" {
    name = "my-project"
}
```

## Define Users

Each user must be declared using their OIDC subject identifier, along with their name, email, and user type:

```terraform
resource "lakekeeper_user" "anna" {
  id        = "oidc~d223d88c-85b6-4859-b5c5-27f3825e47f6"
  name      = "Anna Cold"
  email     = "anna@example.com"
  user_type = "human"
}

resource "lakekeeper_user" "peter" {
  id        = "oidc~cfb55bf6-fcbb-4a1e-bfec-30c6649b52f8"
  name      = "Peter Cold"
  email     = "peter@example.com"
  user_type = "human"
}
```

## Assign Users Directly to Objects

Users can be explicitly assigned to a project. You can grant specific project-level permissions such as `project_admin`.

```terraform
resource "lakekeeper_project_user_assignment" "default_anna" {
  project_id  = data.lakekeeper_default_project.default.id
  user_id     = lakekeeper_user.anna.id
  assignments = ["project_admin"]
}
```

> In this example, Anna is granted admin rights on the default project.

_You can assign users to other objects with the appropriate resources._

## Assign Role to Objects

Grant specific permissions to a role for a warehouse using a `lakekeeper_warehouse_role_assignment`:

```terraform
resource "lakekeeper_role" "select" {
  project_id  = data.lakekeeper_default_project.default.id
  name        = "test-role"
  description = "this role gives select permissions on test-warehouse"
}

resource "lakekeeper_warehouse_role_assignment" "wh_select" {
  warehouse_id = lakekeeper_warehouse.gcs.warehouse_id
  role_id      = lakekeeper_role.select.role_id
  assignments  = ["select", "describe"]
}
```

> A `test-role` is created.
> it grants read-only access to `test-warehouse` warehouse.

_You can assign roles to other objects with the appropriate resources._

## Assign the Role to a User

`lakekeeper_role_user_assignment` and `lakekeeper_role_role_assignment` manage role assignments: they grant a user or another role permissions on the role object itself, such as the `assignee` and `ownership` grants. A role assignment is not role membership; it does not make the user or role a member of the role.

```terraform
resource "lakekeeper_role_user_assignment" "select_peter" {
  role_id     = lakekeeper_role.select.role_id
  user_id     = lakekeeper_user.peter.id
  assignments = ["assignee"]
}
```

> Peter is assigned the role with the `assignee` grant on the role object. To make Peter inherit the role's grants on other objects, add him as a role member below.

## Role Membership

A role membership makes a user or another role a member of a role, so the member inherits the role's grants (for example the warehouse permissions granted above). Manage one direct membership with `lakekeeper_role_member`. Every membership request is scoped to `project_id`; both the role and the member must belong to that project.

```terraform
# Make Peter a direct member of the select role, so he inherits its grants.
resource "lakekeeper_role_member" "peter" {
  project_id  = data.lakekeeper_default_project.default.id
  role_id     = lakekeeper_role.select.role_id
  member_type = "user"
  member_id   = lakekeeper_user.peter.id
}

# A role can be a member of another role; its members also inherit the parent role's grants.
resource "lakekeeper_role_member" "nested_role" {
  project_id  = data.lakekeeper_default_project.default.id
  role_id     = lakekeeper_role.select.role_id
  member_type = "role"
  member_id   = "9d8fd24b-55a7-473f-ad7f-66d4b8e8d6ae"
}
```

If the user or role is already a direct member of the role, for example one added in the Lakekeeper UI, creating the resource fails with an error that asks you to import it instead of silently taking it over. Import the existing membership first using the ID `{{project_id}}/{{role_id}}/{{member_type}}/{{member_id}}`:

```shell
terraform import lakekeeper_role_member.peter "<project_id>/<role_id>/user/<member_id>"
```

A user member ID is `<idp>~<subject>` and may contain `/`; the slash stays part of `member_id`. A role member ID is a UUID.

Use the `lakekeeper_role_members` data source to list a role's members, optionally filtering by `member_type = "user"` or `"role"`. Set `transitive = true` to include members of member roles too. The `lakekeeper_role_member_of` data source lists the parent roles of a role; it defaults to direct parent roles and also accepts `transitive = true`:

```terraform
data "lakekeeper_role_members" "select" {
  project_id = data.lakekeeper_default_project.default.id
  role_id    = lakekeeper_role.select.role_id
}

data "lakekeeper_role_member_of" "select" {
  project_id = data.lakekeeper_default_project.default.id
  role_id    = lakekeeper_role.select.role_id
  transitive = true
}
```

`transitive = true` requires catalog-managed role assignments. With an authorizer such as OpenFGA, which does not support transitive role membership, Lakekeeper answers HTTP 501 and the data source reports an error instead of an empty list; use the direct query (`transitive = false`) there.

The `lakekeeper_role` resource and data source also expose the server's role metadata as computed `ident`, `provider_id` and `source_id` attributes. The resource accepts an optional `source_system = { provider_id = "...", source_id = "..." }` block to manage which source system owns the role; omit or remove the block to leave the server's current source system alone.

## Import Existing Grants Before Managing Them

An assignment resource manages all direct grants of one user or role on one object. Grants that other users and roles hold on the same object are left untouched.

If the user or role already holds a direct grant on the object, for example one given in the Lakekeeper UI, creating the assignment resource fails with an error that asks you to import it. This keeps Terraform from silently taking over grants that someone else manages. Import the assignment first, then apply your configuration:

```terraform
import {
  to = lakekeeper_project_role_assignment.data_analysts
  id = "${data.lakekeeper_default_project.default.id}/${lakekeeper_role.select.role_id}"
}

resource "lakekeeper_project_role_assignment" "data_analysts" {
  project_id  = data.lakekeeper_default_project.default.id
  role_id     = lakekeeper_role.select.role_id
  assignments = ["describe", "select"]
}
```

You can also run `terraform import` on the command line:

```shell
terraform import lakekeeper_project_role_assignment.data_analysts "<project_id>/<role_id>"
```

After the import, the next apply changes the grants to match your configuration: grants missing from `assignments` are revoked and new ones are granted, in one request. Each resource's documentation lists its import ID format.