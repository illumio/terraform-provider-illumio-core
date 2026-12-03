terraform {
  required_providers {
    illumio-core = {
      source = "alexgoller/illumio-core"
    }
  }
}

provider "illumio-core" {
  pce_host     = var.pce_url
  org_id       = var.pce_org_id
  api_username = var.pce_api_key
  api_secret   = var.pce_api_secret

  # Users and permissions live in the Illumio Console, which is tenant
  # specific and separate from the PCE. The same API key is used.
  console_host = var.console_url
}
