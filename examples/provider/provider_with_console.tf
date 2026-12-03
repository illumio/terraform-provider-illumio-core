terraform {
  required_providers {
    illumio-core = {
      source = "alexgoller/illumio-core"
    }
  }
}

provider "illumio-core" {
  pce_host     = "https://pce.my-company.com:8443"
  api_username = "api_xxxxxx"
  api_secret   = "xxxxxxxxxx"
  org_id       = 1

  # Only needed for the illumio-core_console_* resources and data sources.
  # Tenant specific: the Console URL cannot be derived from the PCE host.
  console_host = "https://my-tenant.illumio.ai"
}
