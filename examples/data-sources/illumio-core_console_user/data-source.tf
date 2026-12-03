# Look a Console user up by email...
data "illumio-core_console_user" "ada" {
  email = "ada.lovelace@my-company.com"
}

# ...or by id.
data "illumio-core_console_user" "by_id" {
  id = "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
}

output "ada_roles" {
  value = data.illumio-core_console_user.ada.roles_and_scopes[*].role_id
}
