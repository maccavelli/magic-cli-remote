package gobble

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/maccavelli/magic-cli-remote/internal/config"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/provider/acpagent"
)

// Section is providers.gobble (MADR 0179 D11): the shared ACP keys and
// nothing of gobble's own. gobble reads its own settings as the service
// account; the daemon passes it no --set and no GOBBLE_* variable (D1).
type Section struct {
	config.ACPProviderConfig `mapstructure:",squash"`

	// ignoredTimeout is the permission_timeout_seconds the operator set, which
	// gobble does not honour: Validate reads it as 0 and keeps it for the
	// warning New writes (MADR 0257 AR5).
	ignoredTimeout int
}

// timeoutRecord names the record that decides gobble's prompts wait for ever.
const timeoutRecord = "0257-MADR-prompt-cards-for-gobbles-live-prompt-queue.md"

// defaultSection is providers.gobble holding its defaults.
func defaultSection() *Section {
	return &Section{ACPProviderConfig: config.ACPProviderConfig{AgentCommon: config.AgentCommon{
		Enabled:       true,
		Bin:           binName,
		AlwaysApprove: false,
		// gobble's prompts wait until they are answered (MADR 0257 D18, AR5).
		PermissionTimeoutSeconds: 0,
		// Off (MADR 0089 D5): the first session pays the cold start.
		Prewarm:                false,
		TurnStallNoticeSeconds: 120,
	}}}
}

// Validate checks providers.gobble. auth_method_id, when set, must be one of
// gobble's agent auth methods, the ids acpext.AuthProviders names (D4).
//
// permission_timeout_seconds is accepted and read as 0, whatever its value: a
// gobble prompt waits until it is answered (MADR 0257 AR5). A value that was
// set is kept for New's one warning.
func (s *Section) Validate() error {
	if s.PermissionTimeoutSeconds != 0 {
		s.ignoredTimeout = s.PermissionTimeoutSeconds
		s.PermissionTimeoutSeconds = 0
	}
	if err := s.ValidateAgent(string(provider.IDGobble)); err != nil {
		return err
	}
	if err := config.ValidateACPProvider(string(provider.IDGobble), s.ACPProviderConfig); err != nil {
		return err
	}
	if id := s.AuthMethodID; id != "" {
		ids := safeAuthMethodIDs()
		if !slices.Contains(ids, id) {
			return fmt.Errorf("providers.gobble.auth_method_id must be empty or one of %s, got %q",
				strings.Join(ids, ", "), id)
		}
	}
	return nil
}

// providerConfig maps the section onto the provider's config.
func (s *Section) providerConfig() acpagent.Config {
	return acpagent.ConfigFrom(s.ACPProviderConfig)
}

// Descriptor is gobble's registration (D11). No Floor: gobble's supported
// minimum is stated, not enforced (D5, A2). No Credentials: gobble's store is
// written by gobble's own CLI, outside the credential coordinator (D3). P4
// lists it in registered.Descriptors.
func Descriptor() provider.Descriptor {
	return provider.Descriptor{
		ID:      provider.IDGobble,
		Name:    string(provider.IDGobble),
		Section: func() config.ProviderSection { return defaultSection() },
		New: func(b provider.Build) provider.Provider {
			sec, ok := b.Section.(*Section)
			if !ok {
				panic(fmt.Sprintf("interface conversion: config.ProviderSection is %T, not %T", b.Section, (*Section)(nil)))
			}
			cfg := sec.providerConfig()
			cfg.SavedCatalogs = b.SavedCatalogs
			if sec.ignoredTimeout != 0 && b.Log != nil {
				b.Log.Warn("providers.gobble.permission_timeout_seconds is ignored: a gobble prompt waits until it is answered; remove the key",
					slog.String("key", "providers.gobble.permission_timeout_seconds"),
					slog.Int("value", sec.ignoredTimeout), slog.String("record", timeoutRecord))
			}
			return New(cfg, b.Log)
		},
	}
}
