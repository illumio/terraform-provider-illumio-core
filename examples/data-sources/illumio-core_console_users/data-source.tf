# Every user in the tenant.
data "illumio-core_console_users" "all" {}

# Only locked-out local users.
data "illumio-core_console_users" "locked_local" {
  type   = "local"
  locked = true
}

output "locked_emails" {
  value = data.illumio-core_console_users.locked_local.items[*].email
}
