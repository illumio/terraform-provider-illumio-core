# Role ids such as "read_only" and "ruleset_manager" come from the Console;
# the illumio-core_console_roles data source lists them.

# A label that scopes the ruleset manager grant below.
data "illumio-core_label" "app_shop" {
  key   = "app"
  value = "shop"
}

resource "illumio-core_console_user" "example" {
  email      = "ada.lovelace@my-company.com"
  first_name = "Ada"
  last_name  = "Lovelace"

  # Default. A local user receives an invitation email; "external" signs in
  # through the tenant's identity provider.
  type = "local"

  # An unscoped role takes no scope block.
  roles_and_scopes {
    role_id = "read_only"
  }

  # A scoped role is limited to the labels (or label groups) it names. The
  # Console documents type and value as plain strings; the values the Console
  # itself stores can be seen on an existing user with the
  # illumio-core_console_user data source.
  roles_and_scopes {
    role_id = "ruleset_manager"

    scope {
      type  = "label"
      value = data.illumio-core_label.app_shop.href
    }
  }
}
