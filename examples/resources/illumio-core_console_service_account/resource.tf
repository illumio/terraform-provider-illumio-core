# A service account for a CI pipeline, with a key that never expires. The
# secret is returned once and kept in state; mark anything derived from it
# sensitive.
resource "illumio-core_console_service_account" "ci" {
  name               = "terraform-ci"
  description        = "Applies segmentation policy from the pipeline"
  expires_in_seconds = -1

  roles_and_scopes {
    role_id = "ruleset_manager"

    scope {
      type  = "label"
      value = data.illumio-core_label.env_prod.href
    }
  }
}

data "illumio-core_label" "env_prod" {
  key   = "env"
  value = "prod"
}

output "ci_api_username" {
  value = illumio-core_console_service_account.ci.auth_username
}

output "ci_api_secret" {
  value     = illumio-core_console_service_account.ci.secret
  sensitive = true
}
