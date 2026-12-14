package gcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/auth"
	"cloud.google.com/go/auth/credentials"
	"golang.org/x/oauth2"
	"google.golang.org/api/option"
)

const cloudPlatformScope = "https://www.googleapis.com/auth/cloud-platform"

// googleFindDefaultCredentials is split from findDefaultCredentials so the
// real ADC lookup stays one line away from the test seam, mirroring the
// SDK behaviour.
var googleFindDefaultCredentials = func(ctx context.Context) (*auth.Credentials, error) {
	return credentials.DetectDefault(&credentials.DetectOptions{Scopes: []string{cloudPlatformScope}})
}

var (
	// findDefaultCredentials is the ADC probe seam; tests replace it.
	findDefaultCredentials = func(ctx context.Context) (defaultCredentials, error) {
		creds, err := googleFindDefaultCredentials(ctx)
		if err != nil {
			return defaultCredentials{}, err
		}
		quotaProject, _ := creds.QuotaProjectID(ctx)
		return defaultCredentials{quotaProject: quotaProject}, nil
	}
	// runGcloudConfigHelper is the gcloud CLI seam; tests replace it.
	runGcloudConfigHelper = func() (*gcloudToken, error) {
		out, err := exec.Command("gcloud", "config", "config-helper",
			"--format=json(account,credential.access_token,credential.token_expiry)").Output()
		if err != nil {
			message := err.Error()
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				message = strings.TrimSpace(string(exitErr.Stderr))
			}
			return nil, fmt.Errorf("gcloud config config-helper: %v: %s", err, message)
		}
		var tok gcloudToken
		if err := json.Unmarshal(out, &tok); err != nil {
			return nil, fmt.Errorf("gcloud config config-helper: parse output: %w", err)
		}
		if tok.Credential.AccessToken == "" {
			return nil, errors.New("gcloud config config-helper: empty access token; run `gcloud auth login`")
		}
		return &tok, nil
	}
)

// defaultCredentials is the part of auth.Credentials ClientOptions needs.
type defaultCredentials struct {
	quotaProject string
}

// gcloudToken mirrors the JSON `gcloud config config-helper
// --format=json(account,credential.access_token,credential.token_expiry)`
// prints: account at the top level, token fields nested under "credential".
type gcloudToken struct {
	Account    string           `json:"account"`
	Credential gcloudCredential `json:"credential"`
}

type gcloudCredential struct {
	AccessToken string    `json:"access_token"`
	TokenExpiry time.Time `json:"token_expiry"`
}

// oauthToken turns the helper output into an oauth2 token. gcloud reports
// RFC3339 expiry; a zero or past expiry leaves the token short-lived so the
// reuse source asks again soon.
func (t *gcloudToken) oauthToken() *oauth2.Token {
	return &oauth2.Token{
		AccessToken: t.Credential.AccessToken,
		Expiry:      t.Credential.TokenExpiry,
	}
}

// gcloudCLIAuthError reports that neither ADC nor the gcloud CLI provided
// credentials, naming both causes and the concrete fix.
type gcloudCLIAuthError struct {
	adcErr    error
	gcloudErr error
}

func (e *gcloudCLIAuthError) Error() string {
	return fmt.Sprintf(
		"credentials: could not find default credentials (%v) and the gcloud CLI fallback failed (%v); "+
			"run `gcloud auth application-default login` for Application Default Credentials, "+
			"or `gcloud auth login` to authenticate the gcloud CLI",
		e.adcErr, e.gcloudErr)
}

func (e *gcloudCLIAuthError) Unwrap() []error {
	return []error{e.adcErr, e.gcloudErr}
}

// gcloudTokenSource is an oauth2.TokenSource that shells out to
// `gcloud config config-helper` for a fresh user token every call. The
// oauth2.ReuseTokenSource layer in resolveAuth keeps a valid token cached,
// so this only runs when the cached token is missing or expired.
type gcloudTokenSource struct{}

func (gcloudTokenSource) Token() (*oauth2.Token, error) {
	tok, err := runGcloudConfigHelper()
	if err != nil {
		return nil, err
	}
	return tok.oauthToken(), nil
}

// resolvedAuth is the outcome of one auth resolution: either ADC was found
// (tokenSource nil, the SDK handles auth as before) or the gcloud CLI user
// credentials back the clients through tokenSource.
type resolvedAuth struct {
	tokenSource  oauth2.TokenSource
	quotaProject string
}

// resolveAuth tries ADC first, then falls back to the gcloud CLI user
// credentials. A fallback failure surfaces both causes and the fix instead
// of hiding the ADC error.
func resolveAuth(ctx context.Context) (resolvedAuth, error) {
	creds, adcErr := findDefaultCredentials(ctx)
	if adcErr == nil {
		return resolvedAuth{quotaProject: creds.quotaProject}, nil
	}

	// The gcloud CLI fallback only answers the ADC-not-found condition.
	// Any other ADC failure means credentials ARE configured but unusable
	// (bad GOOGLE_APPLICATION_CREDENTIALS file, broken adc.json); falling
	// back would silently switch identity to the personal gcloud user.
	if !isNotFoundDefaultCredentials(adcErr) {
		return resolvedAuth{}, fmt.Errorf(
			"credentials: %w (gcloud CLI fallback not used because Application Default Credentials are configured but unusable; fix or unset GOOGLE_APPLICATION_CREDENTIALS)", adcErr)
	}

	tok, gcloudErr := runGcloudConfigHelper()
	if gcloudErr != nil {
		return resolvedAuth{}, &gcloudCLIAuthError{adcErr: adcErr, gcloudErr: gcloudErr}
	}

	auth := resolvedAuth{
		tokenSource: oauth2.ReuseTokenSource(tok.oauthToken(), gcloudTokenSource{}),
	}
	// User tokens carry no quota project of their own; keep the
	// x-goog-user-project behaviour GOOGLE_QUOTA_PROJECT already gives ADC.
	if quotaProject := os.Getenv("GOOGLE_QUOTA_PROJECT"); quotaProject != "" {
		auth.quotaProject = quotaProject
	}
	return auth, nil
}

// isNotFoundDefaultCredentials reports whether err is the ADC loader's
// "could not find default credentials" condition, the only case where the
// gcloud CLI fallback is expected to help.
func isNotFoundDefaultCredentials(err error) bool {
	return err != nil && strings.Contains(err.Error(), "could not find default credentials")
}

var (
	resolveAuthOnce sync.Once
	resolveAuthVal  resolvedAuth
	resolveAuthErr  error
)

// resetAuthCache is used by tests to exercise fresh resolutions.
func resetAuthCache() {
	resolveAuthOnce = sync.Once{}
	resolveAuthVal = resolvedAuth{}
	resolveAuthErr = nil
}

// ClientOptions returns the options every GCP client in this package is
// constructed with. ADC wins when present (workload identity, service
// accounts, `gcloud auth application-default login`), otherwise it falls
// back to the gcloud CLI user credentials via `gcloud config config-helper`.
// The resolution runs once per process, so a TUI refresh with many fetches
// shells out at most once; token refresh itself keeps working through
// oauth2.ReuseTokenSource.
func ClientOptions(ctx context.Context) ([]option.ClientOption, error) {
	resolveAuthOnce.Do(func() {
		resolveAuthVal, resolveAuthErr = resolveAuth(ctx)
	})
	if resolveAuthErr != nil {
		return nil, resolveAuthErr
	}
	var opts []option.ClientOption
	if resolveAuthVal.tokenSource != nil {
		opts = append(opts, option.WithTokenSource(resolveAuthVal.tokenSource))
	}
	if resolveAuthVal.quotaProject != "" {
		opts = append(opts, option.WithQuotaProject(resolveAuthVal.quotaProject))
	}
	return opts, nil
}
