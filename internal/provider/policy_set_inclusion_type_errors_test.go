// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tfe "github.com/hashicorp/go-tfe"
	tfev2 "github.com/hashicorp/go-tfe/v2"
)

func TestIsPolicySetScopeError(t *testing.T) {
	cases := map[string]struct {
		err  error
		want bool
	}{
		"v1 scope text": {errors.New("This policy set is scoped to all workspaces and cannot be directly attached to workspaces"), true},
		"v2 422 scope":  {fmt.Errorf("wrapped: %w", &tfev2.APIError{StatusCode: 422, Message: "Unprocessable Entity", Details: []string{"This policy set is scoped to all Stacks and cannot be directly attached to Stacks"}}), true},
		"v2 422 other":  {&tfev2.APIError{StatusCode: 422, Message: "Unprocessable Entity", Details: []string{"Name has already been taken"}}, false},
		"v1 not found":  {tfe.ErrResourceNotFound, false},
		"v2 not found":  {tfev2.ErrNotFound, false},
		"nil":           {nil, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := isPolicySetScopeError(tc.err); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPolicySetInclusionTypeHint(t *testing.T) {
	orig := errors.New("This policy set is scoped to all workspaces")
	got := policySetInclusionTypeHint(orig, "explicit")
	if !errors.Is(got, orig) {
		t.Fatal("errors.Is lost the original error")
	}
	for _, want := range []string{orig.Error(), `inclusion_type is "explicit"`} {
		if !strings.Contains(got.Error(), want) {
			t.Fatalf("%q missing %q", got, want)
		}
	}
}

func TestWithPolicySetInclusionTypeHint_passthrough(t *testing.T) {
	// A nil client would panic if a non-422 error triggered a policy set read.
	for _, err := range []error{nil, tfe.ErrResourceNotFound, errors.New("dial tcp: connection refused")} {
		if got := withPolicySetInclusionTypeHint(context.Background(), nil, "polset-1", err); got != err {
			t.Fatalf("got %v, want %v", got, err)
		}
	}
}
