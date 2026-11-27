// Terraform provider for the Barracuda Web Application Firewall.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/provider"
)

// version is set by GoReleaser.
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run with support for debuggers such as delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/lukaszsedek/barracudawaf",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
