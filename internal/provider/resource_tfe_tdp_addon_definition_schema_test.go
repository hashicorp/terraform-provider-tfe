// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestTDPAddonDefinitionSchema(t *testing.T) {
	ctx := context.Background()
	var addonDef resource.Resource
	for _, constructor := range (&frameworkProvider{}).Resources(ctx) {
		candidate := constructor()
		var metadata resource.MetadataResponse
		candidate.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "tfe"}, &metadata)
		if metadata.TypeName == "tfe_tdp_addon_definition" {
			require.Nil(t, addonDef, "duplicate add-on definition registration")
			addonDef = candidate
		}
	}
	require.NotNil(t, addonDef)

	var response resource.SchemaResponse
	addonDef.Schema(ctx, resource.SchemaRequest{}, &response)
	require.False(t, response.Diagnostics.HasError())
	require.Empty(t, response.Schema.ValidateImplementation(ctx))

	attributes := response.Schema.Attributes
	for _, name := range []string{"name", "summary", "module_source", "module_id"} {
		require.True(t, attributes[name].IsRequired(), name)
	}
	for _, name := range []string{"description", "organization", "readme_template", "variable_options"} {
		require.True(t, attributes[name].IsOptional(), name)
	}
	for _, name := range []string{"id", "organization", "created_at", "updated_at"} {
		require.True(t, attributes[name].IsComputed(), name)
	}

	variables := attributes["variable_options"].(schema.SetNestedAttribute).NestedObject.Attributes
	require.Equal(t, types.StringType, variables["options"].(schema.ListAttribute).ElementType)

	var defaultValue defaults.BoolResponse
	variables["user_editable"].(schema.BoolAttribute).Default.DefaultBool(ctx, defaults.BoolRequest{}, &defaultValue)
	require.Equal(t, types.BoolValue(false), defaultValue.PlanValue)

	checkValue := func(attribute schema.StringAttribute, value string, valid bool) {
		t.Helper()
		var result validator.StringResponse
		for _, check := range attribute.Validators {
			check.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue(value)}, &result)
		}
		require.Equal(t, valid, !result.Diagnostics.HasError(), "value %q", value)
	}

	for name, limit := range map[string]int{"name": 50, "summary": 64, "description": 512, "module_source": 256} {
		value := strings.Repeat("a", limit)
		checkValue(attributes[name].(schema.StringAttribute), value, true)
		checkValue(attributes[name].(schema.StringAttribute), value+"a", false)
	}
	checkValue(attributes["name"].(schema.StringAttribute), "", false)
	checkValue(attributes["name"].(schema.StringAttribute), "valid_name-1", true)
	checkValue(attributes["name"].(schema.StringAttribute), "invalid name", false)

	variableName := variables["variable_name"].(schema.StringAttribute)
	checkValue(variableName, "instance_type", true)
	for _, prefix := range []string{"developer_portal_", "waypoint_"} {
		for _, suffix := range []string{"application", "add_on_definition", "add_on"} {
			checkValue(variableName, prefix+suffix, false)
		}
	}
}

func TestTDPAddonDefinitionSchemaConfigure(t *testing.T) {
	addonDef := NewTDPAddonDefinitionResource().(*resourceTFETDPAddonDefinition)
	var response resource.ConfigureResponse
	configure := func(data any) {
		addonDef.Configure(context.Background(), resource.ConfigureRequest{ProviderData: data}, &response)
	}
	configure(nil)
	require.Empty(t, response.Diagnostics)

	client := ConfiguredClient{Hostname: "example.test"}
	configure(client)
	require.Empty(t, response.Diagnostics)
	require.Equal(t, client, addonDef.config)

	configure("invalid")
	require.True(t, response.Diagnostics.HasError())
}
