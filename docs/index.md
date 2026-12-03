---
page_title: "Provider: Illumio Segmentation"
sidebar_current: "docs-illumio-core-index"
description: |-
  The Illumio Segmentation provider is used to interact with and manage resources in the Illumio Policy Compute Engine (PCE).
---

# Illumio Segmentation Provider

~> This is a **fork** of the upstream `illumio/illumio-core` provider, published
separately as `alexgoller/illumio-core`. It is a superset: nothing was removed
and no schema changed incompatibly. It adds deny rules and override-deny rules,
a Terraform-native `illumio-core_provisioning` resource, adopt-on-create for
existing PCE objects, and workload import by hostname. See
[Using this fork](guides/using-this-fork) for installation and for migrating to
or from the upstream provider.

The Illumio Terraform provider can be used to manage resources and policy objects on the Illumio Policy Compute Engine (PCE). Users can represent their infrastructure and policy as code and manage the PCE state using Terraform. The resulting configuration can be leveraged in a broader security automation pipeline to manage network policy in a flexible, consistent, and reliable way. At a minimum, the PCE URL and API key credentials must be provided to connect the provider to the PCE.

## Provider Configuration

To connect to the PCE, the provider must be configured at minimum with the `pce_host` URL and an `api_username` and `api_secret` for authentication.

```terraform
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
}
```

Some attributes can also be specified using environment variables. Refer to the [schema](#schema) for details.

Proxy, TLS, and HTTP timeout configuration for the PCE connection can be specified as necessary:

```terraform
terraform {
  required_providers {
    illumio-core = {
      source = "alexgoller/illumio-core"
    }
  }
}

provider "illumio-core" {
  # PCE connection config
  pce_host     = "https://pce.my-company.com:8443"
  api_username = "api_xxxxxx"
  api_secret   = "xxxxxxxxxx"
  org_id       = 1

  # HTTP request config
  request_timeout = 60
  backoff_time    = 5
  max_retries     = 5

  # TLS config
  ca_file  = "/path/to/devtest-selfsign.pem"
  insecure = yes

  # Proxy config
  proxy_url   = "http://10.0.1.111:3128"
  proxy_creds = "username:password"
}
```

### Illumio Console (users and permissions)

Users, their roles, external (identity provider) groups and service accounts are
not PCE objects: they are managed by the **Illumio Console** through its own REST
API at `https://<tenant>.illumio.ai/api/public/v3`. The Console URL is tenant
specific and cannot be derived from the PCE host, so it is a separate provider
argument, `console_host`. The same API key is used for both; it must hold the
Owner role in the Console.

```terraform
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
```

`console_host` is only required by the `illumio-core_console_*` resources and
data sources. Configurations that manage PCE policy alone can leave it unset.
The Console API is available to tenants on `illumio.ai`, not on
`console.illum.io`.

## Example Usage

The following HCL (try it out by copying it to a `main.tf` file locally!) sets up an unmanaged workload in the PCE:

```terraform
terraform {
  required_providers {
    illumio-core = {
      source = "alexgoller/illumio-core"
    }
  }
}

# Configure the PCE connection information as
# TF variables and set up the provider

variable "pce_url" {
  type        = string
  description = "URL of the Illumio Policy Compute Engine to connect to"
}

variable "pce_org_id" {
  type        = number
  description = "Illumio PCE Organization ID number"
  default     = 1
}

variable "pce_api_key" {
  type        = string
  description = "Illumio PCE API key username"
  sensitive   = true
}

variable "pce_api_secret" {
  type        = string
  description = "Illumio PCE API key secret"
  sensitive   = true
}

provider "illumio-core" {
  pce_host     = var.pce_url
  org_id       = var.pce_org_id
  api_username = var.pce_api_key
  api_secret   = var.pce_api_secret
}

# Define labels to be used by the workload

resource "illumio-core_label" "role_load_balancer" {
  key   = "role"
  value = "R-LB"
}

resource "illumio-core_label" "app_core_services" {
  key   = "app"
  value = "A-CORE-SERVICES"
}

resource "illumio-core_label" "env_prod" {
  key   = "env"
  value = "E-PROD"
}

resource "illumio-core_label" "loc_new_york" {
  key   = "loc"
  value = "L-NY"
}

# Define unmanaged workloads to represent application servers

resource "illumio-core_unmanaged_workload" "nginx_lb_ny" {
  name             = "nginx"
  hostname         = "ny.lb.illum.io"
  public_ip        = "10.10.10.1"
  description      = "NGINX load balancing proxy - NY - Prod"
  enforcement_mode = "full"
  online           = true

  labels {
    href = illumio-core_label.role_load_balancer.href
  }

  labels {
    href = illumio-core_label.app_core_services.href
  }

  labels {
    href = illumio-core_label.env_prod.href
  }

  labels {
    href = illumio-core_label.loc_new_york.href
  }
}
```

After copying the HCL to a local `.tf` file, you can run it with

```sh
$ terraform init
$ terraform plan -out example-plan
# Answer the prompts to configure the connection to your PCE
var.pce_api_key
  Illumio PCE API key username

  Enter a value: api-xxx
...
$ terraform apply example-plan
```

Want to see more detailed examples? Check out the [GitHub repository](https://github.com/illumio/terraform-provider-illumio-core/tree/main/examples) for usage examples for each resource, as well as more detailed end-to-end policy workflows.

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `api_secret` (String, Sensitive) Secret of API Key. This can also be set by environment variable `ILLUMIO_API_KEY_SECRET`
- `api_username` (String) Username of API Key. This can also be set by environment variable `ILLUMIO_API_KEY_USERNAME`
- `pce_host` (String) Host URL of Illumio PCE. This can also be set by environment variable `ILLUMIO_PCE_HOST`

### Optional

- `backoff_time` (Number) Backoff Time (in seconds) on getting 429 (Too Many Requests). Default value: 10. Note: A default rate limit of 125 requests/min is already in place. A jitter of 1-5 seconds will be added to backoff time to randomize backoff.
- `ca_file` (String) The path to CA certificate file (PEM). In case, certificate is based on legacy CN instead of ASN, set env. variable `GODEBUG=x509ignoreCN=0`. This can also be set by environment variable `ILLUMIO_CA_FILE`
- `console_host` (String) URL of the tenant's Illumio Console, e.g. `https://my-tenant.illumio.ai`. Required only for the `illumio-core_console_*` resources and data sources, which manage users and permissions through the Console REST API (`/api/public/v3`). The Console is tenant specific and authenticates with the same `api_username` and `api_secret` as the PCE. This can also be set by environment variable `ILLUMIO_CONSOLE_HOST`
- `insecure` (String) Allow insecure TLS. Only `yes` will mark it insecure. This can also be set by environment variable `ILLUMIO_ALLOW_INSECURE_TLS`
- `max_retries` (Number) Maximum retries for an API request. Default value: 3
- `org_id` (Number) ID of the Organization. Can also be set by environment variable `ILLUMIO_PCE_ORG_ID`. Default value: 1
- `proxy_creds` (String) Proxy credential in format `username:password`. This can also be set by environment variable `ILLUMIO_PROXY_CREDENTIALS`
- `proxy_url` (String) Proxy Server URL with port number. This can also be set by environment variable `ILLUMIO_PROXY_URL`
- `request_timeout` (Number) Timeout for HTTP requests. Default value: 30
- `write_href_file` (Boolean, Deprecated) Whether to record provisionable object HREFs to hrefs.csv for the external `provision` binary. Set to false when using the `illumio-core_provisioning` resource, otherwise the file accumulates entries that are never consumed. Default value: true

## Limitations

### APIs

Not all PCE APIs are implemented as provider resources/data sources.

Some API schema may differ from the associated resource/data source schema.

### Provisioning

Currently, terraform does not support post-processing of resources. As such, in order to accommodate the draft versioning of policy objects in the PCE, a separate binary is provided to provision changes made by Terraform actions as a batch.

-> The provisioning binary is provided with each [release](https://github.com/illumio/terraform-provider-illumio-core/releases). If there are issues with the provisioning binary, file an issue on the [provider GitHub repository](https://github.com/illumio/terraform-provider-illumio-core/issues) or reach out directly to the [Illumio App Integrations team](mailto:app-integrations@illumio.com).

To build from source, clone the provider repo and build the `provision` binary:

```sh
$ git clone https://github.com/illumio/terraform-provider-illumio-core
$ cd terraform-provider-illumio-core/cmd/provision
$ go build -o provision  # provision.exe for windows
```

Move the `provision` binary to a directory in your PATH or your Terraform working directory.

To use the provision command, the following environment variables must be set: `ILLUMIO_API_KEY_SECRET`, `ILLUMIO_API_KEY_USERNAME`, `ILLUMIO_PCE_HOST`, and optionally `ILLUMIO_PCE_ORG_ID` if using an organization other than the default (1).

The `provision` command can now be run after a Terraform operation to move created and updated policy objects from `draft` to `active` state:

```bash
$ terraform apply && provision
```

`provision` exits non-zero if it cannot provision everything it was asked to. It fails without contacting the PCE if `hrefs.csv` contains any line it cannot parse, and it leaves the file in place on failure so the run can be retried after the problem is fixed. Objects with no pending change are reported at `[INFO]` and skipped, which is expected when an object was already provisioned or was created and deleted in the same apply.

### Managing Object Dependencies

Many objects in the PCE depend on or are referenced by other objects. These dependencies, coupled with the current approach to provisioning, can lead to situations with hanging objects when running apply or destory operations.

There are two approaches if you want to destroy an object referenced by a versioned resource. You can either unlink or delete the object.

For example, consider the following HCL defining a Label `env_dev` referenced by a Label Group `env_preprod`:

```hcl
resource "illumio-core_label" "env_dev" {
  key     = "env"
  value   = "E-DEV"
}

resource "illumio-core_label_group" "env_preprod" {
  key           = "env"
  name          = "E-LG-PREPROD"
  description   = "Label group for pre-production environments"

  labels {
    href = illumio-core_label.env_dev.href
  }
}
```

The dependency here is explicitly defined; the `env_preprod` Label Group must be removed in order to remove the `env_dev` Label. Let's look at unlinking the object first:

```hcl
resource "illumio-core_label" "env_dev" {
  key     = "env"
  value   = "E-DEV"
}

resource "illumio-core_label_group" "env_preprod" {
  key           = "env"
  name          = "E-LG-PREPROD"
  description   = "Label group for pre-production environments"
}
```

Updating the Label Group will now remove the link between the two objects. Once we run `terraform apply` and provision this change, the dependency no longer exists and the `env_dev` label can be removed as normal.

```hcl
resource "illumio-core_label_group" "env_lg" {
  key           = "env"
  name          = "Dev Group"
  description   = "Label group for dev environments"
}
```

Now we can run `terraform apply` again to remove the `env_dev` Label object.

If we want to delete both objects, the same example can be removed with two calls to `terraform destroy`:

```sh
$ terraform destroy
# The first call to destroy will stage the deletion of
# the Label Group in draft mode. The change must then
# be provisioned to remove it completely.
$ provision
# Now, another call to `terraform destroy` will remove the
# Label object as well.
$ terraform destroy
```

Some examples of objects with dependent relationships include, but are not limited to

- Labels within Label Groups
- Labels and Label Groups defined in a Rule Set scope
- Services referenced by a Virtual Service, Rule, or Enforcement Boundary
