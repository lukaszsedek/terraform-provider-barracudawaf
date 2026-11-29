---
page_title: "Extra service IPs and the LAN NIC (Azure)"
subcategory: "Guides"
description: |-
  Add service IP addresses with Multi-IP, and what the second (LAN) NIC is for.
---

# Extra service IPs and the LAN NIC (Azure)

A new WAF has one usable service address, the system IP on the WAN interface. The WAF refuses a service on any other IP:

```text
Service can be configured only on System IP Address. To configure Service on other IP Address,
please enable Multi IP Feature.
```

## What the second NIC is for

Barracuda's documentation describes the second (LAN) NIC as the path to the backend servers. A new service IP that the WAF
allocates in Azure is added to the **WAN** interface of the instance, and the WAF checks a service IP against that
subnet. Putting a service on an address of the LAN subnet was refused by the WAF (see below), and the web interface gave the
same errors. So plan on this layout:

- **Service IPs** are addresses in the WAN subnet (the system IP plus extra IPs you add with Multi-IP).
- **The LAN NIC** carries traffic to your backend servers. Configure its address with `barracudawaf_system_lan_configuration`.

## Adding an extra service IP

Enabling Multi-IP lets the WAF manage IP addresses in Azure, so it needs credentials. Without them it fails with
`Value required for both Resource Group and Subscription ID`, then `Value Required for Client Id`.

Two ways to authenticate:

- **Service principal** (`login_choice = "Service Principal"` with `client_id`, `tenant_id` and `secret_key`). The secret ends
  up in Terraform state, so pass it through a sensitive variable and keep the state encrypted.
- **Managed identity** (`login_choice = "Azure Managed Identity"`). No secret in Terraform. The WAF still asks for the
  identity's client ID, also for a system-assigned identity (`az ad sp show --id <principalId> --query appId`).

Either identity needs a role that can change network interfaces on the resource group, such as *Network Contributor*.

```terraform
resource "barracudawaf_system_azure_configuration" "this" {
  azure_cloud_type           = "Azure Public Cloud"
  login_choice               = "Azure Managed Identity"
  subscription_id            = var.azure_subscription_id
  resource_group             = var.azure_resource_group
  managed_identity_client_id = var.azure_identity_client_id
}

resource "barracudawaf_system_multi_ip" "this" {
  enable_multi_ip = "Yes"
  depends_on      = [barracudawaf_system_azure_configuration.this]
}

resource "barracudawaf_service" "extra" {
  name            = "web-extra-ip"
  type            = "HTTP"
  ip_address      = "172.16.0.5" # a free address in the WAN subnet
  port            = 80
  address_version = "IPv4"
  cloud_ip_select = "Enter IP Address"
  depends_on      = [barracudawaf_system_multi_ip.this]
}
```

## What was and was not verified

Checked against a real WAF (firmware 12.3.0.012):

- the refusal for any non-system IP while Multi-IP is off,
- the Azure credential requirements above, and that Multi-IP then switches on,
- that a service on a LAN-subnet address is refused with "Private static IP address does not belong to the range of subnet on
  Microsoft Azure", and that a custom vsite or a virtual interface on `LAN` did not change that.

Not verified: creating a service on an extra WAN-subnet IP after Multi-IP is on. Barracuda's pages do not describe services
on the LAN interface at all, so treat that as unsupported on Azure until you have evidence otherwise.

## Things to know

- **Changing the LAN address can take over a minute** on the device. The provider waits up to 180 seconds by default; raise it
  with the `timeout` provider argument if needed.
- **Settings groups are not undone on destroy.** `barracudawaf_system_lan_configuration`, `..._azure_configuration` and
  `..._multi_ip` only leave Terraform state; the device keeps them.
