// Package identity wires breadbored sessions to crestodian in the "sim" realm
// while preserving zero-dependency offline play when CRESTODIAN_URL is unset.
package identity

import (
	"context"
	"os"
	"strings"

	crestodianauth "github.com/weszeloos/crestodian/pkg/api/auth"
	crestodianclient "github.com/weszeloos/crestodian/pkg/api/client"
	principaldto "github.com/weszeloos/crestodian/pkg/api/principal/dto"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/identity"
)

// Config captures optional crestodian connection and caller credentials for a sim session.
type Config struct {
	CrestodianURL string
	APIKey        string `log:"-"`
	Issuer        string
	Subject       string
	Email         string `log:"mask"`
	DisplayName   string
}

// ConfigFromEnv loads optional crestodian sim session settings from environment variables.
func ConfigFromEnv() Config {
	return Config{
		CrestodianURL: strings.TrimSpace(os.Getenv("CRESTODIAN_URL")),
		APIKey:        strings.TrimSpace(os.Getenv("CRESTODIAN_API_KEY")),
		Issuer:        strings.TrimSpace(os.Getenv("CRESTODIAN_OIDC_ISSUER")),
		Subject:       strings.TrimSpace(os.Getenv("CRESTODIAN_OIDC_SUBJECT")),
		Email:         strings.TrimSpace(os.Getenv("CRESTODIAN_OIDC_EMAIL")),
		DisplayName:   strings.TrimSpace(os.Getenv("CRESTODIAN_DISPLAY_NAME")),
	}
}

// Resolve resolves a crestodian "sim" realm Principal when cfg.CrestodianURL is configured.
// When CrestodianURL is empty, Resolve operates in offline local mode and returns ctx unchanged.
func Resolve(ctx context.Context, cfg Config) (context.Context, identity.Principal, error) {
	if strings.TrimSpace(cfg.CrestodianURL) == "" {
		return ctx, identity.Principal{}, nil
	}

	c, err := crestodianclient.New(cfg.CrestodianURL)
	if err != nil {
		return ctx, identity.Principal{}, errors.New(err, errors.Undefined, "initializing crestodian client")
	}

	return ResolveWithClient(ctx, c.Principals(), cfg)
}

// ResolveWithClient resolves a sim-realm Principal using the provided PrincipalClient.
func ResolveWithClient(
	ctx context.Context,
	principals crestodianclient.PrincipalClient,
	cfg Config,
) (context.Context, identity.Principal, error) {
	var oidcReq *principaldto.ResolveOIDCRequest

	if strings.TrimSpace(cfg.APIKey) == "" && strings.TrimSpace(cfg.Issuer) != "" && strings.TrimSpace(cfg.Subject) != "" {
		oidcReq = &principaldto.ResolveOIDCRequest{
			Issuer:      cfg.Issuer,
			Subject:     cfg.Subject,
			Email:       cfg.Email,
			DisplayName: cfg.DisplayName,
		}
	}

	p, enrichedCtx, err := crestodianauth.ResolveSimSession(ctx, principals, cfg.APIKey, oidcReq)
	if err != nil {
		return ctx, identity.Principal{}, errors.New(err, errors.Undefined, "resolving sim session via crestodian")
	}

	return enrichedCtx, p, nil
}

// ScopedKey partitions a save or settings key under the active tenant when a Principal is present in ctx.
// In offline local mode (no TenantID in ctx), it returns baseKey unchanged.
func ScopedKey(ctx context.Context, baseKey string) string {
	tenantID := strings.TrimSpace(identity.TenantIDFromContext(ctx))
	if tenantID == "" {
		return baseKey
	}

	return "tenants/" + tenantID + "/" + baseKey
}
