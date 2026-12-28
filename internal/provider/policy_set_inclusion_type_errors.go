// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tfe "github.com/hashicorp/go-tfe"
	tfev2 "github.com/hashicorp/go-tfe/v2"
)

// isPolicySetScopeError reports whether err is a 422 about attaching to a
// policy set whose scope disallows the relationship.
// shortcut: go-tfe v1 has no 422 sentinel, so v1 errors are matched on the Atlas
// text "This policy set is ...", replace once go-tfe exposes one.
func isPolicySetScopeError(err error) bool {
	return err != nil && (errors.Is(err, tfev2.ErrUnprocessableEntity) || strings.Contains(err.Error(), "This policy set is "))
}

// policySetInclusionTypeHint wraps err with the policy set's stored inclusion type.
func policySetInclusionTypeHint(err error, inclusionType string) error {
	return fmt.Errorf("%w\n\nThe policy set's inclusion_type is %q. Set inclusion_type on tfe_policy_set to a type that allows this relationship.", err, inclusionType)
}

// withPolicySetInclusionTypeHint adds the inclusion type hint to a relationship
// 422. Any other error, and sets without a stored type, are returned unchanged.
func withPolicySetInclusionTypeHint(ctx context.Context, client *tfe.Client, policySetID string, err error) error {
	if !isPolicySetScopeError(err) {
		return err
	}
	ps, readErr := client.PolicySets.Read(ctx, policySetID)
	if readErr != nil || ps == nil || ps.InclusionType == nil {
		return err
	}
	return policySetInclusionTypeHint(err, *ps.InclusionType)
}
