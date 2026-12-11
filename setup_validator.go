package podcasts

import (
	"context"
	"errors"
	"strings"

	sdk "github.com/beamfall/plugin-sdk"
)

// podcastsLibraryTypeID is the podcasts Library type the setup validator checks.
const podcastsLibraryTypeID = "podcasts"

// The Podcast Index setup fields and their server-scope credential refs.
const (
	podcastIndexKeyField    = "podcast-index-key"
	podcastIndexSecretField = "podcast-index-secret" // #nosec G101 -- a field name, not a credential.
)

// SetupValidator checks a podcasts Library's optional Podcast Index key and
// secret before core stores them. It implements sdk.LibrarySetupValidator.
// Core passes secret values here; they go only into the signed request and
// never into a refusal, log or error.
type SetupValidator struct {
	doer   Doer
	policy *piPolicy
}

// NewSetupValidator returns a validator that makes its one signed call
// through doer, the caller's SSRF-gated fetcher, inside the process-wide
// Podcast Index request budget.
func NewSetupValidator(doer Doer) *SetupValidator {
	return &SetupValidator{doer: doer, policy: processPolicy}
}

// ValidateLibrarySetup implements sdk.LibrarySetupValidator. Neither
// credential refuses nothing and sends nothing: the Library is created and
// search uses iTunes alone. One without the other refuses the missing field
// as required. Both make one signed byterm call, and a key Podcast Index
// rejects refuses podcast-index-key as rejected. A failure that says nothing
// about the key (network, 429, 5xx, a spent budget) refuses nothing.
func (v *SetupValidator) ValidateLibrarySetup(ctx context.Context, typeID string, input sdk.LibrarySetupInput) []sdk.LibrarySetupRefusal {
	if typeID != podcastsLibraryTypeID || v.doer == nil {
		return nil
	}
	key := setupValue(input, podcastIndexKeyField)
	secret := setupValue(input, podcastIndexSecretField)
	switch {
	case key == "" && secret == "":
		return nil
	case key == "":
		return refuseField(podcastIndexKeyField, sdk.SetupRefusalRequired)
	case secret == "":
		return refuseField(podcastIndexSecretField, sdk.SetupRefusalRequired)
	}
	client := NewClient(key, secret, v.doer)
	client.policy = v.policy
	if err := client.Verify(ctx); errors.Is(err, ErrCredentialsRejected) {
		return refuseField(podcastIndexKeyField, sdk.SetupRefusalRejected)
	}
	return nil
}

func setupValue(input sdk.LibrarySetupInput, name string) string {
	value, _ := input.Value(name)
	return strings.TrimSpace(value.Value)
}

func refuseField(field, code string) []sdk.LibrarySetupRefusal {
	return []sdk.LibrarySetupRefusal{{Field: field, Index: -1, Code: code}}
}
