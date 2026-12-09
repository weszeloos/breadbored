package identity_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	bbidentity "github.com/weszeloos/breadbored/internal/identity"
	crestodianauth "github.com/weszeloos/crestodian/pkg/api/auth"
	crestodianmocks "github.com/weszeloos/crestodian/pkg/api/client/mocks"
	principaldto "github.com/weszeloos/crestodian/pkg/api/principal/dto"
	"github.com/weszeloos/spork/pkg/identity"
)

func TestResolve_OfflineFallback(t *testing.T) {
	t.Parallel()

	ctx, p, err := bbidentity.Resolve(context.Background(), bbidentity.Config{})
	require.NoError(t, err)
	assert.True(t, p.IsZero())
	assert.Equal(t, "primary.save", bbidentity.ScopedKey(ctx, "primary.save"))
}

func TestResolveWithClient_SimSessionAndScopedKeys(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		cfg          bbidentity.Config
		setupMock    func(m *crestodianmocks.MockPrincipalClient)
		wantTenantID string
		wantSlotKey  string
		expectErr    bool
	}{
		{
			name: "oidc login auto-provisions sim personal tenant and scopes save slot",
			cfg: bbidentity.Config{
				Issuer:      "https://idp.example.com",
				Subject:     "oidc|player-7",
				DisplayName: "Bench Engineer",
			},
			setupMock: func(m *crestodianmocks.MockPrincipalClient) {
				m.EXPECT().
					ResolveOIDC(mock.Anything, principaldto.ResolveOIDCRequest{
						Issuer:                "https://idp.example.com",
						Subject:               "oidc|player-7",
						DisplayName:           "Bench Engineer",
						Realm:                 crestodianauth.RealmSim,
						AutoProvisionPersonal: true,
					}).
					Return(principaldto.PrincipalDTO{
						Subject:    "acc-7",
						AccountID:  "acc-7",
						TenantID:   "ten-sim-7",
						Realm:      crestodianauth.RealmSim,
						TenantKind: "PERSONAL",
						Roles:      []string{"owner"},
					}, nil).
					Once()
			},
			wantTenantID: "ten-sim-7",
			wantSlotKey:  "tenants/ten-sim-7/primary.save",
		},
		{
			name: "api key resolves sim tenant and scopes save slot",
			cfg:  bbidentity.Config{APIKey: "crst_sim_key"},
			setupMock: func(m *crestodianmocks.MockPrincipalClient) {
				m.EXPECT().
					ResolveAPIKey(mock.Anything, principaldto.ResolveAPIKeyRequest{
						RawKey: "crst_sim_key",
						Realm:  crestodianauth.RealmSim,
					}).
					Return(principaldto.PrincipalDTO{
						Subject:  "apikey:k-sim",
						TenantID: "ten-sim-studio",
						Realm:    crestodianauth.RealmSim,
						Scopes:   []string{"sim:play"},
					}, nil).
					Once()
			},
			wantTenantID: "ten-sim-studio",
			wantSlotKey:  "tenants/ten-sim-studio/primary.save",
		},
		{
			name:      "missing credentials returns unauthenticated error",
			cfg:       bbidentity.Config{},
			expectErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mockPrincipals := crestodianmocks.NewMockPrincipalClient(t)
			if tc.setupMock != nil {
				tc.setupMock(mockPrincipals)
			}

			enrichedCtx, p, err := bbidentity.ResolveWithClient(context.Background(), mockPrincipals, tc.cfg)
			if tc.expectErr {
				assert.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.wantTenantID, p.TenantID)
			assert.Equal(t, tc.wantTenantID, identity.TenantIDFromContext(enrichedCtx))
			assert.Equal(t, tc.wantSlotKey, bbidentity.ScopedKey(enrichedCtx, "primary.save"))
		})
	}
}
