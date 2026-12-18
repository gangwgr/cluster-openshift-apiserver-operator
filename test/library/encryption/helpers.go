package encryption

import (
	"os"
	"testing"

	configv1 "github.com/openshift/api/config/v1"
)

// supportedEncryptionProviders are the ENCRYPTION_PROVIDER values used by the
// encryption and encryption-rotation e2e scenarios (see Makefile ENCRYPTION_PROVIDERS).
var supportedEncryptionProviders = map[configv1.EncryptionType]struct{}{
	configv1.EncryptionTypeAESCBC: {},
	configv1.EncryptionTypeAESGCM: {},
}

// EncryptionTypeFromEnv returns the encryption type from ENCRYPTION_PROVIDER
// (set by Makefile or OTE/CI). This is the single configuration path for e2e
// encryption provider selection.
func EncryptionTypeFromEnv(t testing.TB) configv1.EncryptionType {
	t.Helper()
	env := os.Getenv("ENCRYPTION_PROVIDER")
	if env == "" {
		t.Fatal("ENCRYPTION_PROVIDER env var is required (e.g. aescbc, aesgcm)")
	}
	encType := configv1.EncryptionType(env)
	if _, ok := supportedEncryptionProviders[encType]; !ok {
		t.Fatalf("unsupported ENCRYPTION_PROVIDER %q; supported: aescbc, aesgcm", env)
	}
	return encType
}
