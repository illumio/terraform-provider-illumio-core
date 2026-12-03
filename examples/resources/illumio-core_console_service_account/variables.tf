# Configure the PCE and Console connection information as TF variables

variable "pce_url" {
  type        = string
  description = "URL of the Illumio Policy Compute Engine to connect to"
}

variable "console_url" {
  type        = string
  description = "URL of the tenant's Illumio Console, e.g. https://my-tenant.illumio.ai"
}

variable "pce_org_id" {
  type        = number
  description = "Illumio PCE Organization ID number"
  default     = 1
}

variable "pce_api_key" {
  type        = string
  description = "Illumio API key username"
  sensitive   = true
}

variable "pce_api_secret" {
  type        = string
  description = "Illumio API key secret"
  sensitive   = true
}
