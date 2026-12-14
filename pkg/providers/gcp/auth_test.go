package gcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func resetAuthSeams(t *testing.T) {
	t.Helper()
	resetAuthCache()
	origFind := findDefaultCredentials
	origRun := runGcloudConfigHelper
	findDefaultCredentials = func(context.Context) (defaultCredentials, error) {
		return defaultCredentials{}, errors.New("unexpected ADC probe")
	}
	runGcloudConfigHelper = func() (*gcloudToken, error) {
		return nil, errors.New("unexpected gcloud call")
	}
	t.Cleanup(func() {
		findDefaultCredentials = origFind
		runGcloudConfigHelper = origRun
	})
}

func adcNotFoundErr() error {
	return errors.New("credentials: could not find default credentials. See https://cloud.google.com/docs/authentication/external/set-up-adc for more information")
}

// validToken is far enough in the future that ReuseTokenSource never
// re-invokes gcloud while the test holds it.
func validToken() *gcloudToken {
	return &gcloudToken{
		Account: "user@example.com",
		Credential: gcloudCredential{
			AccessToken: "tok-1",
			TokenExpiry: time.Now().Add(1 * time.Hour),
		},
	}
}

func TestResolveAuth(t *testing.T) {
	tests := []struct {
		name        string
		adc         func(context.Context) (defaultCredentials, error)
		gcloud      func() (*gcloudToken, error)
		wantErr     bool
		errContains []string
		check       func(t *testing.T, auth resolvedAuth)
	}{
		{
			name: "adc present uses sdk auth and no token source",
			adc: func(context.Context) (defaultCredentials, error) {
				return defaultCredentials{}, nil
			},
			check: func(t *testing.T, auth resolvedAuth) {
				if auth.tokenSource != nil {
					t.Fatalf("ADC present: got token source, want the SDK to handle auth")
				}
			},
		},
		{
			name: "adc missing gcloud works yields working token source",
			adc: func(context.Context) (defaultCredentials, error) {
				return defaultCredentials{}, adcNotFoundErr()
			},
			gcloud: func() (*gcloudToken, error) {
				return validToken(), nil
			},
			check: func(t *testing.T, auth resolvedAuth) {
				if auth.tokenSource == nil {
					t.Fatalf("ADC missing: got no token source, want gcloud CLI fallback")
				}
				tok, err := auth.tokenSource.Token()
				if err != nil {
					t.Fatalf("Token() error: %v", err)
				}
				if tok.AccessToken != "tok-1" {
					t.Fatalf("Token() = %q, want tok-1", tok.AccessToken)
				}
			},
		},
		{
			name: "adc missing gcloud failing errors with both causes and fix",
			adc: func(context.Context) (defaultCredentials, error) {
				return defaultCredentials{}, adcNotFoundErr()
			},
			gcloud: func() (*gcloudToken, error) {
				return nil, errors.New("gcloud config config-helper: exec: gcloud: executable file not found in $PATH")
			},
			wantErr: true,
			errContains: []string{
				"could not find default credentials",
				"executable file not found",
				"gcloud auth application-default login",
				"gcloud auth login",
			},
		},
		{
			name: "adc unusable never falls back to gcloud",
			adc: func(context.Context) (defaultCredentials, error) {
				return defaultCredentials{}, errors.New("credentials: weird ADC failure")
			},
			gcloud: func() (*gcloudToken, error) {
				return validToken(), nil
			},
			wantErr: true,
			errContains: []string{
				"weird ADC failure",
				"gcloud CLI fallback not used",
				"GOOGLE_APPLICATION_CREDENTIALS",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetAuthSeams(t)
			findDefaultCredentials = tt.adc
			if tt.gcloud != nil {
				runGcloudConfigHelper = tt.gcloud
			}

			auth, err := resolveAuth(context.Background())
			if tt.wantErr {
				if err == nil {
					t.Fatalf("resolveAuth() = %+v, want error", auth)
				}
				for _, want := range tt.errContains {
					if !strings.Contains(err.Error(), want) {
						t.Fatalf("resolveAuth() error %q missing %q", err.Error(), want)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveAuth() error: %v", err)
			}
			if tt.check != nil {
				tt.check(t, auth)
			}
		})
	}
}

func TestClientOptionsMemoized(t *testing.T) {
	resetAuthSeams(t)
	adcCalls := 0
	findDefaultCredentials = func(context.Context) (defaultCredentials, error) {
		adcCalls++
		return defaultCredentials{}, adcNotFoundErr()
	}
	gcloudCalls := 0
	runGcloudConfigHelper = func() (*gcloudToken, error) {
		gcloudCalls++
		return validToken(), nil
	}

	for i := 0; i < 3; i++ {
		if _, err := ClientOptions(context.Background()); err != nil {
			t.Fatalf("ClientOptions() call %d error: %v", i, err)
		}
	}
	if adcCalls != 1 {
		t.Fatalf("ADC probed %d times, want 1", adcCalls)
	}
	if gcloudCalls != 1 {
		t.Fatalf("gcloud invoked %d times during resolution, want 1", gcloudCalls)
	}
}

func TestTokenReusedWhileValid(t *testing.T) {
	resetAuthSeams(t)
	findDefaultCredentials = func(context.Context) (defaultCredentials, error) {
		return defaultCredentials{}, adcNotFoundErr()
	}
	gcloudCalls := 0
	runGcloudConfigHelper = func() (*gcloudToken, error) {
		gcloudCalls++
		return validToken(), nil
	}

	auth, err := resolveAuth(context.Background())
	if err != nil {
		t.Fatalf("resolveAuth() error: %v", err)
	}
	for i := 0; i < 3; i++ {
		tok, err := auth.tokenSource.Token()
		if err != nil {
			t.Fatalf("Token() error: %v", err)
		}
		if tok.AccessToken != "tok-1" {
			t.Fatalf("Token() = %q, want tok-1", tok.AccessToken)
		}
	}
	if gcloudCalls != 1 {
		t.Fatalf("gcloud invoked %d times while token valid, want 1", gcloudCalls)
	}
}

func TestTokenRefreshedWhenExpired(t *testing.T) {
	resetAuthSeams(t)
	findDefaultCredentials = func(context.Context) (defaultCredentials, error) {
		return defaultCredentials{}, adcNotFoundErr()
	}
	expired := &gcloudToken{Credential: gcloudCredential{AccessToken: "stale", TokenExpiry: time.Now().Add(-1 * time.Minute)}}
	fresh := &gcloudToken{Credential: gcloudCredential{AccessToken: "fresh", TokenExpiry: time.Now().Add(1 * time.Hour)}}
	state := 0
	runGcloudConfigHelper = func() (*gcloudToken, error) {
		state++
		if state == 1 {
			return expired, nil
		}
		return fresh, nil
	}

	auth, err := resolveAuth(context.Background())
	if err != nil {
		t.Fatalf("resolveAuth() error: %v", err)
	}
	tok, err := auth.tokenSource.Token()
	if err != nil {
		t.Fatalf("Token() error: %v", err)
	}
	if tok.AccessToken != "fresh" {
		t.Fatalf("Token() = %q, want fresh after expiry", tok.AccessToken)
	}
}

func TestGcloudTokenParsing(t *testing.T) {
	// The JSON keys must match `gcloud config config-helper
	// --format=json(account,credential.access_token,credential.token_expiry)`.
	// Shape matches the real `gcloud config config-helper` output: account
	// at the top level, token fields nested under "credential".
	out := `{
		"account": "user@example.com",
		"credential": {
			"access_token": "ya29abc",
			"token_expiry": "2026-12-12T20:00:00Z"
		}
	}`
	var tok gcloudToken
	if err := json.Unmarshal([]byte(out), &tok); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if tok.Account != "user@example.com" || tok.Credential.AccessToken != "ya29abc" {
		t.Fatalf("gcloudToken = %+v", tok)
	}
	if tok.Credential.TokenExpiry.IsZero() {
		t.Fatalf("TokenExpiry not parsed")
	}
}

func TestListGcloudProjectsReportsAuthFailure(t *testing.T) {
	resetAuthSeams(t)
	findDefaultCredentials = func(context.Context) (defaultCredentials, error) {
		return defaultCredentials{}, adcNotFoundErr()
	}
	runGcloudConfigHelper = func() (*gcloudToken, error) {
		return nil, errors.New("gcloud config config-helper: exec: gcloud: executable file not found in $PATH")
	}

	_, err := ListGcloudProjects()
	if err == nil {
		t.Fatalf("ListGcloudProjects() = nil error, want auth failure")
	}
	var authErr *gcloudCLIAuthError
	if !errors.As(err, &authErr) {
		t.Fatalf("ListGcloudProjects() error does not wrap gcloudCLIAuthError: %v", err)
	}
	if !strings.Contains(err.Error(), "gcloud auth application-default login") {
		t.Fatalf("ListGcloudProjects() error missing ADC fix hint: %v", err)
	}
}

func TestTokenRefreshedWhenExpiredCallsGcloudTwice(t *testing.T) {
	resetAuthSeams(t)
	findDefaultCredentials = func(context.Context) (defaultCredentials, error) {
		return defaultCredentials{}, adcNotFoundErr()
	}
	expired := &gcloudToken{Credential: gcloudCredential{AccessToken: "stale", TokenExpiry: time.Now().Add(-1 * time.Minute)}}
	fresh := &gcloudToken{Credential: gcloudCredential{AccessToken: "fresh", TokenExpiry: time.Now().Add(1 * time.Hour)}}
	calls := 0
	runGcloudConfigHelper = func() (*gcloudToken, error) {
		calls++
		if calls == 1 {
			return expired, nil
		}
		return fresh, nil
	}

	auth, err := resolveAuth(context.Background())
	if err != nil {
		t.Fatalf("resolveAuth() error: %v", err)
	}
	tok, err := auth.tokenSource.Token()
	if err != nil {
		t.Fatalf("Token() error: %v", err)
	}
	if tok.AccessToken != "fresh" {
		t.Fatalf("Token() = %q, want fresh after expiry", tok.AccessToken)
	}
	if calls != 2 {
		t.Fatalf("gcloud invoked %d times (resolve + refresh), want 2", calls)
	}
}

func TestClientOptionsQuotaProjectFromEnv(t *testing.T) {
	resetAuthSeams(t)
	t.Setenv("GOOGLE_QUOTA_PROJECT", "quota-proj-1")
	findDefaultCredentials = func(context.Context) (defaultCredentials, error) {
		return defaultCredentials{}, adcNotFoundErr()
	}
	runGcloudConfigHelper = func() (*gcloudToken, error) {
		return validToken(), nil
	}

	opts, err := ClientOptions(context.Background())
	if err != nil {
		t.Fatalf("ClientOptions() error: %v", err)
	}
	if len(opts) != 2 {
		t.Fatalf("ClientOptions() returned %d options, want 2 (token source + quota project)", len(opts))
	}
}

func TestNoFallbackWhenADCUnusable(t *testing.T) {
	resetAuthSeams(t)
	findDefaultCredentials = func(context.Context) (defaultCredentials, error) {
		return defaultCredentials{}, errors.New("credentials: failed to read credentials from file /tmp/garbage.json")
	}
	gcloudCalls := 0
	runGcloudConfigHelper = func() (*gcloudToken, error) {
		gcloudCalls++
		return validToken(), nil
	}

	opts, err := ClientOptions(context.Background())
	if err == nil {
		t.Fatalf("ClientOptions() = %v, want error for unusable ADC", opts)
	}
	if !strings.Contains(err.Error(), "/tmp/garbage.json") {
		t.Fatalf("ClientOptions() error %q missing the ADC problem", err.Error())
	}
	if !strings.Contains(err.Error(), "GOOGLE_APPLICATION_CREDENTIALS") {
		t.Fatalf("ClientOptions() error %q missing the fix hint", err.Error())
	}
	if gcloudCalls != 0 {
		t.Fatalf("gcloud seam invoked %d times, want 0 (no fallback on unusable ADC)", gcloudCalls)
	}
}
