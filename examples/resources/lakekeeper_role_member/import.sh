# id is "{{project_id}}/{{role_id}}/{{member_type}}/{{member_id}}"
# A user member ID may contain "/"; the slash stays part of member_id.
terraform import lakekeeper_role_member.user "f892e96c-1070-45ba-a7b9-3319aaa3532e/7eec657a-9f86-4b64-b4f0-7e05e62e3c36/user/oidc~tenant/anna"
