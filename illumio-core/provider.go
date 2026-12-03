// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"sync"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/illumio/terraform-provider-illumio-core/client"
	"github.com/illumio/terraform-provider-illumio-core/models"
	"golang.org/x/time/rate"
)

const (
	pceHostKey       = "pce_host"
	consoleHostKey   = "console_host"
	apiUsernameKey   = "api_username"
	apiSecretKey     = "api_secret"
	timeoutKey       = "request_timeout"
	backoffTimeKey   = "backoff_time"
	maxRetriesKey    = "max_retries"
	proxyURLKey      = "proxy_url"
	proxyCredsKey    = "proxy_creds"
	orgIDKey         = "org_id"
	insecureKey      = "insecure"
	caFileKey        = "ca_file"
	writeHrefFileKey = "write_href_file"

	hrefFilename = "hrefs.csv"

	defaultOrgID = 1
)

var (
	// lock to handle write to href
	fileMutex sync.Mutex
)

// Provider - Illumio Segmentation Provider
func Provider() *schema.Provider {
	return &schema.Provider{
		Schema: map[string]*schema.Schema{
			pceHostKey: {
				Type:        schema.TypeString,
				Required:    true,
				DefaultFunc: schema.EnvDefaultFunc("ILLUMIO_PCE_HOST", nil),
				Description: "Host URL of Illumio PCE. This can also be set by environment variable `ILLUMIO_PCE_HOST`",
			},
			consoleHostKey: {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("ILLUMIO_CONSOLE_HOST", nil),
				Description: "URL of the tenant's Illumio Console, e.g. `https://my-tenant.illumio.ai`. " +
					"Required only for the `illumio-core_console_*` resources and data sources, which manage " +
					"users and permissions through the Console REST API (`/api/public/v3`). The Console is " +
					"tenant specific and authenticates with the same `api_username` and `api_secret` as the PCE. " +
					"This can also be set by environment variable `ILLUMIO_CONSOLE_HOST`",
			},
			apiUsernameKey: {
				Type:        schema.TypeString,
				Required:    true,
				DefaultFunc: schema.EnvDefaultFunc("ILLUMIO_API_KEY_USERNAME", nil),
				Description: "Username of API Key. This can also be set by environment variable `ILLUMIO_API_KEY_USERNAME`",
			},
			apiSecretKey: {
				Type:        schema.TypeString,
				Required:    true,
				Sensitive:   true,
				DefaultFunc: schema.EnvDefaultFunc("ILLUMIO_API_KEY_SECRET", nil),
				Description: "Secret of API Key. This can also be set by environment variable `ILLUMIO_API_KEY_SECRET`",
			},
			insecureKey: {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("ILLUMIO_ALLOW_INSECURE_TLS", nil),
				Description: "Allow insecure TLS. Only `yes` will mark it insecure. This can also be set by environment variable `ILLUMIO_ALLOW_INSECURE_TLS`",
			},
			caFileKey: {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("ILLUMIO_CA_FILE", nil),
				Description: "The path to CA certificate file (PEM). In case, certificate is based on legacy CN instead of ASN, set env. variable `GODEBUG=x509ignoreCN=0`. This can also be set by environment variable `ILLUMIO_CA_FILE`",
			},
			orgIDKey: {
				Type:     schema.TypeInt,
				Optional: true,
				DefaultFunc: func() (interface{}, error) {
					if orgID, err := strconv.Atoi(os.Getenv("ILLUMIO_PCE_ORG_ID")); err == nil {
						return orgID, nil
					}
					return defaultOrgID, nil
				},
				Description: "ID of the Organization. Can also be set by environment variable `ILLUMIO_PCE_ORG_ID`. Default value: 1",
			},
			timeoutKey: {
				Type:        schema.TypeInt,
				Optional:    true,
				Default:     30,
				Description: "Timeout for HTTP requests. Default value: 30",
			},
			backoffTimeKey: {
				Type:     schema.TypeInt,
				Optional: true,
				Default:  10,
				Description: "Backoff Time (in seconds) on getting 429 (Too Many Requests). " +
					"Default value: 10. Note: A default rate limit of 125 requests/min is already in place. " +
					"A jitter of 1-5 seconds will be added to backoff time to randomize backoff.",
			},
			maxRetriesKey: {
				Type:        schema.TypeInt,
				Optional:    true,
				Default:     3,
				Description: "Maximum retries for an API request. Default value: 3",
			},
			proxyURLKey: {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("ILLUMIO_PROXY_URL", nil),
				Description: "Proxy Server URL with port number. This can also be set by environment variable `ILLUMIO_PROXY_URL`",
			},
			writeHrefFileKey: {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  true,
				Deprecated: "The hrefs.csv file and the provision binary are deprecated in favour of the " +
					"illumio-core_provisioning resource, and will be removed in a future major version.",
				Description: "Whether to record provisionable object HREFs to hrefs.csv for the external `provision` " +
					"binary. Set to false when using the `illumio-core_provisioning` resource, otherwise the file " +
					"accumulates entries that are never consumed. Default value: true",
			},
			proxyCredsKey: {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("ILLUMIO_PROXY_CREDENTIALS", nil),
				Description: "Proxy credential in format `username:password`. This can also be set by environment variable `ILLUMIO_PROXY_CREDENTIALS`",
			},
		},
		ResourcesMap: map[string]*schema.Resource{
			"illumio-core_firewall_settings":                  resourceIllumioFirewallSettings(),
			"illumio-core_ip_list":                            resourceIllumioIPList(),
			"illumio-core_label_type":                         resourceIllumioLabelType(),
			"illumio-core_label_group":                        resourceIllumioLabelGroup(),
			"illumio-core_label":                              resourceIllumioLabel(),
			"illumio-core_pairing_keys":                       resourceIllumioPairingKeys(),
			"illumio-core_pairing_profile":                    resourceIllumioPairingProfile(),
			"illumio-core_security_rule":                      resourceIllumioSecurityRule(),
			"illumio-core_deny_rule":                          resourceIllumioDenyRule(),
			"illumio-core_rule_set":                           resourceIllumioRuleSet(),
			"illumio-core_unmanaged_workload":                 resourceIllumioUnmanagedWorkload(),
			"illumio-core_managed_workload":                   resourceIllumioManagedWorkload(),
			"illumio-core_service":                            resourceIllumioService(),
			"illumio-core_syslog_destination":                 resourceIllumioSyslogDestination(),
			"illumio-core_virtual_service":                    resourceIllumioVirtualService(),
			"illumio-core_container_cluster":                  resourceIllumioContainerCluster(),
			"illumio-core_container_cluster_workload_profile": resourceIllumioContainerClusterWorkloadProfile(),
			"illumio-core_ven":                                resourceIllumioVEN(),
			"illumio-core_vulnerability_report":               resourceIllumioVulnerabilityReport(),
			"illumio-core_vulnerabilities":                    resourceIllumioVulnerabilities(),
			"illumio-core_traffic_collector_settings":         resourceIllumioTrafficCollectorSettings(),
			"illumio-core_workload_settings":                  resourceIllumioWorkloadSettings(),
			"illumio-core_organization_settings":              resourceIllumioOrganizationSettings(),
			"illumio-core_service_binding":                    resourceIllumioServiceBinding(),
			"illumio-core_enforcement_boundary":               resourceIllumioEnforcementBoundary(),
			"illumio-core_provisioning":                       resourceIllumioProvisioning(),
			"illumio-core_console_user":                       resourceIllumioConsoleUser(),
			"illumio-core_console_external_group":             resourceIllumioConsoleExternalGroup(),
			"illumio-core_console_service_account":            resourceIllumioConsoleServiceAccount(),
		},
		DataSourcesMap: map[string]*schema.Resource{
			"illumio-core_firewall_settings":                   datasourceIllumioFirewallSettings(),
			"illumio-core_ip_list":                             datasourceIllumioIPList(),
			"illumio-core_ip_lists":                            datasourceIllumioIPLists(),
			"illumio-core_label_type":                          datasourceIllumioLabelType(),
			"illumio-core_label_types":                         datasourceIllumioLabelTypes(),
			"illumio-core_label_group":                         datasourceIllumioLabelGroup(),
			"illumio-core_label_groups":                        datasourceIllumioLabelGroups(),
			"illumio-core_label":                               datasourceIllumioLabel(),
			"illumio-core_labels":                              datasourceIllumioLabels(),
			"illumio-core_pairing_profile":                     datasourceIllumioPairingProfile(),
			"illumio-core_pairing_profiles":                    datasourceIllumioPairingProfiles(),
			"illumio-core_security_rule":                       datasourceIllumioSecurityRule(),
			"illumio-core_security_rules":                      datasourceIllumioSecurityRules(),
			"illumio-core_deny_rule":                           datasourceIllumioDenyRule(),
			"illumio-core_deny_rules":                          datasourceIllumioDenyRules(),
			"illumio-core_rule_set":                            datasourceIllumioRuleSet(),
			"illumio-core_rule_sets":                           datasourceIllumioRuleSets(),
			"illumio-core_workload":                            datasourceIllumioWorkload(),
			"illumio-core_workloads":                           datasourceIllumioWorkloads(),
			"illumio-core_service":                             datasourceIllumioService(),
			"illumio-core_services":                            datasourceIllumioServices(),
			"illumio-core_syslog_destination":                  datasourceIllumioSyslogDestination(),
			"illumio-core_syslog_destinations":                 datasourceIllumioSyslogDestinations(),
			"illumio-core_virtual_service":                     datasourceIllumioVirtualService(),
			"illumio-core_virtual_services":                    datasourceIllumioVirtualServices(),
			"illumio-core_container_cluster":                   datasourceIllumioContainerCluster(),
			"illumio-core_container_clusters":                  datasourceIllumioContainerClusters(),
			"illumio-core_container_cluster_workload_profile":  datasourceIllumioContainerClusterWorkloadProfile(),
			"illumio-core_container_cluster_workload_profiles": datasourceIllumioContainerClusterWorkloadProfiles(),
			"illumio-core_workload_interfaces":                 datasourceIllumioWorkloadInterfaces(),
			"illumio-core_ven":                                 datasourceIllumioVEN(),
			"illumio-core_vens":                                datasourceIllumioVENs(),
			"illumio-core_vulnerability_report":                datasourceIllumioVulnerabilityReport(),
			"illumio-core_vulnerability_reports":               datasourceIllumioVulnerabilityReports(),
			"illumio-core_vulnerability":                       datasourceIllumioVulnerability(),
			"illumio-core_vulnerabilities":                     datasourceIllumioVulnerabilities(),
			"illumio-core_traffic_collector_settings":          datasourceIllumioTrafficCollectorSettings(),
			"illumio-core_traffic_collector_settings_list":     datasourceIllumioTrafficCollectorSettingsList(),
			"illumio-core_workload_settings":                   datasourceIllumioWorkloadSettings(),
			"illumio-core_organization_settings":               datasourceIllumioOrganizationSettings(),
			"illumio-core_service_binding":                     datasourceIllumioServiceBinding(),
			"illumio-core_service_bindings":                    datasourceIllumioServiceBindings(),
			"illumio-core_enforcement_boundary":                datasourceIllumioEnforcementBoundary(),
			"illumio-core_enforcement_boundaries":              datasourceIllumioEnforcementBoundaries(),
			"illumio-core_container_cluster_service_backends":  datasourceIllumioContainerClusterServiceBackends(),
			"illumio-core_console_user":                        datasourceIllumioConsoleUser(),
			"illumio-core_console_users":                       datasourceIllumioConsoleUsers(),
			"illumio-core_console_roles":                       datasourceIllumioConsoleRoles(),
		},
		ConfigureContextFunc: providerConfigure,
	}
}

func providerConfigure(ctx context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if diagnostics = validateInput(d); diagnostics.HasError() {
		return nil, diagnostics
	}
	insecure := false
	if d.Get(insecureKey).(string) == "yes" {
		insecure = true
	}
	illumioV2Client, err := client.NewV2(
		d.Get(pceHostKey).(string),
		d.Get(orgIDKey).(int),
		d.Get(apiUsernameKey).(string),
		d.Get(apiSecretKey).(string),
		d.Get(timeoutKey).(int),
		rate.NewLimiter(rate.Limit(float64(125)/float64(60)), 1), // limits API calls 125/min
		d.Get(backoffTimeKey).(int),
		d.Get(maxRetriesKey).(int),
		insecure,
		d.Get(caFileKey).(string),
		d.Get(proxyURLKey).(string),
		d.Get(proxyCredsKey).(string),
	)
	if err != nil {
		diagnostics = append(diagnostics, diag.Diagnostic{
			Severity: diag.Error,
			Summary:  "Unable to create illumio client",
			Detail:   fmt.Sprintf("Unable to create illumio client. Error - %v", err),
		})
		return nil, diagnostics
	}
	providerConfig := Config{
		IllumioClient: illumioV2Client,
		HrefFilename:  hrefFilename,
		WriteHrefFile: d.Get(writeHrefFileKey).(bool),
	}

	// The Console is optional: most configurations only manage PCE policy.
	// It shares credentials and connection settings with the PCE client, and
	// differs only in host and API prefix.
	if consoleHost := d.Get(consoleHostKey).(string); consoleHost != "" {
		consoleClient, err := client.NewConsole(
			consoleHost,
			d.Get(apiUsernameKey).(string),
			d.Get(apiSecretKey).(string),
			d.Get(timeoutKey).(int),
			rate.NewLimiter(rate.Limit(float64(125)/float64(60)), 1),
			d.Get(backoffTimeKey).(int),
			d.Get(maxRetriesKey).(int),
			insecure,
			d.Get(caFileKey).(string),
			d.Get(proxyURLKey).(string),
			d.Get(proxyCredsKey).(string),
		)
		if err != nil {
			return nil, append(diagnostics, diag.Diagnostic{
				Severity: diag.Error,
				Summary:  "Unable to create Illumio Console client",
				Detail:   fmt.Sprintf("console_host %q is not usable. Error - %v", consoleHost, err),
			})
		}
		providerConfig.ConsoleClient = consoleClient
	}

	return providerConfig, diagnostics
}

func validateInput(d *schema.ResourceData) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	hostURL := d.Get(pceHostKey).(string)
	if hostURL == "" {
		diagnostics = append(diagnostics, diag.Diagnostic{
			Severity: diag.Error,
			Summary:  "PCE Host URL is required",
			Detail:   "PCE Host URL must be set for illumio provider",
		})
	}
	apiUsername := d.Get(apiUsernameKey).(string)
	if apiUsername == "" {
		diagnostics = append(diagnostics, diag.Diagnostic{
			Severity: diag.Error,
			Summary:  "API Key Username is required",
			Detail:   "API Key Username must be set for illumio provider",
		})
	}
	apiKeySecret := d.Get(apiSecretKey).(string)
	if apiKeySecret == "" {
		diagnostics = append(diagnostics, diag.Diagnostic{
			Severity: diag.Error,
			Summary:  "API Key Secret is required",
			Detail:   "API Key Secret must be set for illumio provider",
		})
	}
	orgID := d.Get(orgIDKey).(int)
	if orgID == 0 {
		diagnostics = append(diagnostics, diag.Diagnostic{
			Severity: diag.Error,
			Summary:  "Org ID is required",
			Detail:   "Org ID must be set for illumio provider",
		})
	}
	return diagnostics
}

// Config Configuration for provider
type Config struct {
	IllumioClient *client.V2
	// ConsoleClient talks to the Illumio Console REST API, which manages the
	// tenant's users and permissions. It is nil unless console_host is set.
	ConsoleClient *client.V2
	HrefFilename  string
	// WriteHrefFile controls whether policy mutations are recorded to
	// hrefs.csv for the deprecated provision binary. Users of the
	// illumio-core_provisioning resource turn this off so the file does not
	// accumulate entries nothing ever consumes.
	WriteHrefFile bool
}

// StoreHref - Writes href to hrefs.csv file for provisioning of resource
func (c Config) StoreHref(resourceType, href string) {
	if !c.WriteHrefFile {
		return
	}

	fileMutex.Lock()
	defer fileMutex.Unlock()

	fp, err := os.OpenFile(c.HrefFilename, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		// Previously a panic, which crashed the provider mid-apply on a
		// full disk or a read-only directory. The href file only feeds the
		// deprecated provision binary, so losing an entry must not take the
		// whole run down - but it must be loud, because a missing entry means
		// an object silently never gets provisioned.
		log.Printf("[ERROR] could not open %s to record %s for provisioning: %v", c.HrefFilename, href, err)
		return
	}
	// The handle was never closed, leaking a descriptor on every policy
	// mutation.
	defer fp.Close()

	if _, err := fp.WriteString(fmt.Sprintf("%s,%s\n", resourceType, href)); err != nil {
		log.Printf("[ERROR] could not record %s in %s for provisioning: %v", href, c.HrefFilename, err)
	}
}

// ProvisionAResource - Provision a single resource
func (c Config) ProvisionAResource(resourceType, href string) error {
	log.Printf("ProvisionAResource - %s", href)
	cs := models.NewSecurityPolicyChangeSubset()
	if err := cs.AppendHref(resourceType, href); err != nil {
		return err
	}
	secPolicy := &models.SecurityPolicy{
		UpdateDesc:   "Provisioned by Terraform",
		ChangeSubset: cs,
	}
	_, _, err := c.IllumioClient.Create(fmt.Sprintf("/orgs/%d/sec_policy", c.IllumioClient.OrgID), secPolicy)
	return err
}
