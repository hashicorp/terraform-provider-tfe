// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"

	slug "github.com/hashicorp/go-slug"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ datasource.DataSource = &dataSourceTFESlug{}

func NewSlugDataSource() datasource.DataSource {
	return &dataSourceTFESlug{}
}

// dataSourceTFESlug does not call the API, so it does not implement
// datasource.DataSourceWithConfigure.
type dataSourceTFESlug struct{}

type modelTFESlug struct {
	ID         types.String `tfsdk:"id"`
	SourcePath types.String `tfsdk:"source_path"`
}

// Metadata implements datasource.DataSource
func (d *dataSourceTFESlug) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_slug"
}

// Schema implements datasource.DataSource
func (d *dataSourceTFESlug) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Represents configuration files on a local filesystem intended to be uploaded to HCP Terraform or Terraform Enterprise, in lieu of those files being sourced from a configured VCS provider." +
			"\n\nA unique checksum is generated for the specific local directory, which allows resources such as `tfe_policy_set` to track the files and upload a new gzip compressed tar file containing configuration files (a Terraform \"slug\") when those files change.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The SHA256 checksum of the files at `source_path`. Do not rely on this value.",
				Computed:    true,
			},
			"source_path": schema.StringAttribute{
				Description: "The path to the directory where the files are located.",
				Required:    true,
			},
		},
	}
}

// Read implements datasource.DataSource
func (d *dataSourceTFESlug) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data modelTFESlug
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	sourcePath := data.SourcePath.ValueString()

	tflog.Debug(ctx, "Hashing the source path files", map[string]any{"source_path": sourcePath})
	chksum, err := hashPolicies(sourcePath)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error reading Slug",
			fmt.Sprintf("Error generating the checksum for the source path files: %s", err),
		)
		return
	}
	data.ID = types.StringValue(chksum)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func hashPolicies(path string) (string, error) {
	body := bytes.NewBuffer(nil)
	file, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !file.Mode().IsDir() {
		return "", fmt.Errorf("the path is not a directory")
	}

	_, err = slug.Pack(path, body, true)
	if err != nil {
		return "", err
	}

	hash := sha256.New()
	hash.Write(body.Bytes())
	chksum := hex.EncodeToString(hash.Sum(nil))

	return chksum, nil
}
