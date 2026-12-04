// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"log"
	"strings"

	tfe "github.com/hashicorp/go-tfe"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var registryModuleIdentityAttributes = []string{
	"id",
	"hostname",
	"organization",
	"registry_name",
	"namespace",
	"name",
	"module_provider",
}

func registryModuleIdentityTypeV0() tftypes.Type {
	attributeTypes := make(map[string]tftypes.Type, len(registryModuleIdentityAttributes))
	for _, attribute := range registryModuleIdentityAttributes {
		attributeTypes[attribute] = tftypes.String
	}
	return tftypes.Object{AttributeTypes: attributeTypes}
}

// The SDK skips its identity change check in Read when the prior identity has
// only null attributes, so clearing a broken identity lets Read rebuild it from
// the API. Upgraders get no API client to compute the values themselves.
func upgradeRegistryModuleIdentityV0(_ context.Context, rawIdentity map[string]interface{}, _ interface{}) (map[string]interface{}, error) {
	if rawIdentity == nil || !registryModuleIdentityV0IsBroken(rawIdentity) {
		return rawIdentity, nil
	}

	log.Printf("[DEBUG] Clearing registry module identity %v so that Read rebuilds it from the API", rawIdentity)

	upgraded := make(map[string]interface{}, len(registryModuleIdentityAttributes))
	for _, attribute := range registryModuleIdentityAttributes {
		upgraded[attribute] = nil
	}
	return upgraded, nil
}

func registryModuleIdentityV0IsBroken(rawIdentity map[string]interface{}) bool {
	stringValue := func(attribute string) (string, bool) {
		value, ok := rawIdentity[attribute].(string)
		return value, ok
	}

	allNull := true
	for _, attribute := range registryModuleIdentityAttributes {
		if rawIdentity[attribute] != nil {
			allNull = false
			break
		}
	}
	if allNull {
		return false
	}

	for _, attribute := range []string{"id", "organization", "registry_name", "namespace", "name", "module_provider"} {
		if value, ok := stringValue(attribute); !ok || value == "" {
			return true
		}
	}

	// The API returns organization names, and so private module namespaces, in
	// lowercase. Public module namespaces can hold uppercase characters.
	if organization, _ := stringValue("organization"); organization != strings.ToLower(organization) {
		return true
	}
	if registryName, _ := stringValue("registry_name"); registryName == string(tfe.PrivateRegistry) {
		if namespace, _ := stringValue("namespace"); namespace != strings.ToLower(namespace) {
			return true
		}
	}

	return false
}
