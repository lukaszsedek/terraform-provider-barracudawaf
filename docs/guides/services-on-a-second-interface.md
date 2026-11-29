---
page_title: "Services on a second network interface (Azure)"
subcategory: "Guides"
description: |-
  Give the WAF's second NIC an IP address and put a service on it.
---

# Services on a second network interface (Azure)

A new WAF has one usable address, the system IP on the WAN interface. The WAF refuses a service on any other IP:

```text
Service can be configured only on System IP Address. To configure Service on other IP Address,
please enable Multi IP Feature.
```

To put a service on the second (LAN) NIC you therefore need, in this order:

1. the NIC's address configured on the WAF (`barracudawaf_system_lan_configuration`),
2. the WAF allowed to manage addresses in Azure (`barracudawaf_system_azure_configuration`),
3. Multi-IP switched on (`barracudawaf_system_multi_ip`),
4. a service with `cloud_ip_select = "Enter IP Address"`.

## Prerequisites in Azure

When Multi-IP is enabled the WAF talks to Azure to manage the NIC's IP configurations, so it needs credentials.
Enabling it without them fails with `Value required for both Resource Group and Subscription ID`.

Two ways to authenticate:

- **Service principal** (`login_choice = "Service Principal"` with `client_id`, `tenant_id` and `secret_key`). Create it with a
  role that can change network interfaces on the WAF's resource group, for example *Network Contributor*. The secret ends up
  in Terraform state, so pass it through a sensitive variable (`TF_VAR_...`) and keep the state encrypted.
- **Managed identity** (`login_choice = "Azure Managed Identity"`). No secret ends up in Terraform. Enable a
  system-assigned identity on the WAF VM and grant it the same role.

## Example

```terraform
resource "barracudawaf_system_lan_configuration" "lan" {
  ip_address                  = "172.16.1.4" # the second NIC's private IP from Azure
  mask                        = "255.255.255.0"
  allow_administration_access = "No"         # keep management on WAN
}

resource "barracudawaf_system_azure_configuration" "this" {
  azure_cloud_type = "Azure Public Cloud"
  login_choice     = "Service Principal"
  subscription_id  = var.azure_subscription_id
  resource_group   = var.azure_resource_group
  tenant_id        = var.azure_tenant_id
  client_id        = var.azure_client_id
  secret_key       = var.azure_client_secret # sensitive variable
}

resource "barracudawaf_system_multi_ip" "this" {
  enable_multi_ip = "Yes"
  depends_on      = [barracudawaf_system_azure_configuration.this, barracudawaf_system_lan_configuration.lan]
}

resource "barracudawaf_service" "lan" {
  name            = "lan-web"
  type            = "HTTP"
  ip_address      = "172.16.1.4"
  port            = 80
  address_version = "IPv4"
  cloud_ip_select = "Enter IP Address"
  depends_on      = [barracudawaf_system_multi_ip.this]
}
```

## Things to know

- **Changing the LAN address can take over a minute** on the device. The provider waits up to 180 seconds by default; raise
  it with the `timeout` provider argument if needed.
- **Settings groups are not undone on destroy.** `barracudawaf_system_lan_configuration`, `..._azure_configuration` and
  `..._multi_ip` only leave Terraform state; the device keeps them. Turn Multi-IP off in the web interface if you need to.
- **Vsites.** A custom vsite (`barracudawaf_vsite`) on the LAN interface was refused as a service's `vsite` while Multi-IP
  was off. Whether it is accepted once Multi-IP is on has not been verified yet.
- **Verification status.** The LAN address, the refusal messages above and the Multi-IP credential requirement were
  checked against a real WAF (firmware 12.3.0.012). Creating the service after Multi-IP is enabled was covered only by
  the mock-WAF tests.
