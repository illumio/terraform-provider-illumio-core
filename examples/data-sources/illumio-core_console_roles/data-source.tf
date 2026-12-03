data "illumio-core_console_roles" "all" {}

# Roles that can be granted without a scope ("unscoped" or "optional").
output "unscoped_roles" {
  value = [for r in data.illumio-core_console_roles.all.items : r.id if r.scope != "required"]
}

# Roles that must be scoped to labels or label groups.
output "scoped_roles" {
  value = [for r in data.illumio-core_console_roles.all.items : r.id if r.scope == "required"]
}
