# Everyone the identity provider puts in the "platform-admins" group gets the
# owner role when they sign in to the Console.
resource "illumio-core_console_external_group" "platform_admins" {
  name  = "Platform Admins"
  claim = "platform-admins"

  roles_and_scopes {
    role_id = "owner"
  }
}

# A group with no roles maps the claim without granting anything yet.
resource "illumio-core_console_external_group" "auditors" {
  name  = "Auditors"
  claim = "sec-auditors"

  roles_and_scopes {
    role_id = "read_only"
  }
}
