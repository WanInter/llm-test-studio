package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/894x/llm-test-studio/internal/application/catalog"
	"github.com/894x/llm-test-studio/internal/credentials"
)

func macBundleExecutableDirectory(t *testing.T) string {
	t.Helper()
	directory := filepath.Join(t.TempDir(), "llm-test-studio.app", "Contents", "MacOS")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	return directory
}

func writeCatalogFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAuthoredCatalogDirectoryStaysNextToPlainExecutable(t *testing.T) {
	executableDirectory, configurationDirectory := t.TempDir(), t.TempDir()
	writeCatalogFile(t, filepath.Join(executableDirectory, "data", "channels.json"), "[]")

	directory, err := authoredCatalogDirectory(executableDirectory, configurationDirectory)
	if err != nil || directory != filepath.Join(executableDirectory, "data") {
		t.Fatalf("authoredCatalogDirectory() = %q, %v", directory, err)
	}
	if entries, err := os.ReadDir(configurationDirectory); err != nil || len(entries) != 0 {
		t.Fatalf("configuration directory entries = %v, %v", entries, err)
	}
}

func TestAuthoredCatalogDirectoryCopiesBundleCatalogsOnce(t *testing.T) {
	executableDirectory, configurationDirectory := macBundleExecutableDirectory(t), t.TempDir()
	legacyChannels := filepath.Join(executableDirectory, "data", "channels.json")
	writeCatalogFile(t, legacyChannels, `["legacy"]`)
	writeCatalogFile(t, filepath.Join(executableDirectory, "data", "plans", "p.json"), `{"plan":1}`)
	current := filepath.Join(configurationDirectory, "data")
	writeCatalogFile(t, filepath.Join(current+".migrating", "channels.json"), "interrupted")

	directory, err := authoredCatalogDirectory(executableDirectory, configurationDirectory)
	if err != nil || directory != current {
		t.Fatalf("authoredCatalogDirectory() = %q, %v", directory, err)
	}
	for name, want := range map[string]string{"channels.json": `["legacy"]`, filepath.Join("plans", "p.json"): `{"plan":1}`} {
		if raw, err := os.ReadFile(filepath.Join(current, name)); err != nil || string(raw) != want {
			t.Fatalf("migrated %s = %q, %v", name, raw, err)
		}
	}
	if raw, err := os.ReadFile(legacyChannels); err != nil || string(raw) != `["legacy"]` {
		t.Fatalf("bundle catalog after migration = %q, %v", raw, err)
	}
	if _, err := os.Lstat(current + ".migrating"); !os.IsNotExist(err) {
		t.Fatalf("staging directory remained: %v", err)
	}

	writeCatalogFile(t, filepath.Join(current, "channels.json"), `["edited"]`)
	if _, err := authoredCatalogDirectory(executableDirectory, configurationDirectory); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(current, "channels.json")); err != nil || string(raw) != `["edited"]` {
		t.Fatalf("catalog after repeat open = %q, %v", raw, err)
	}
}

func TestAuthoredCatalogDirectoryUsesConfigurationWithoutBundleCatalogs(t *testing.T) {
	executableDirectory, configurationDirectory := macBundleExecutableDirectory(t), t.TempDir()

	directory, err := authoredCatalogDirectory(executableDirectory, configurationDirectory)
	if err != nil || directory != filepath.Join(configurationDirectory, "data") {
		t.Fatalf("authoredCatalogDirectory() = %q, %v", directory, err)
	}
	if _, err := os.Lstat(directory); !os.IsNotExist(err) {
		t.Fatalf("catalog directory created without content: %v", err)
	}
}

func TestAuthoredCatalogDirectoryRejectsUnsupportedBundleEntryWithoutPublishing(t *testing.T) {
	executableDirectory, configurationDirectory := macBundleExecutableDirectory(t), t.TempDir()
	legacyChannels := filepath.Join(executableDirectory, "data", "channels.json")
	writeCatalogFile(t, legacyChannels, `["legacy"]`)
	if err := os.Symlink(legacyChannels, filepath.Join(executableDirectory, "data", "link.json")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if _, err := authoredCatalogDirectory(executableDirectory, configurationDirectory); err == nil {
		t.Fatal("authoredCatalogDirectory() error = nil")
	}
	if _, err := os.Lstat(filepath.Join(configurationDirectory, "data")); !os.IsNotExist(err) {
		t.Fatalf("partial catalog was published: %v", err)
	}
	if raw, err := os.ReadFile(legacyChannels); err != nil || string(raw) != `["legacy"]` {
		t.Fatalf("bundle catalog after rejection = %q, %v", raw, err)
	}
}

func TestProductionChannelsSurviveMacBundleReplacement(t *testing.T) {
	ctx := context.Background()
	configurationRoot := t.TempDir()
	credentialStore := credentials.NewMemoryStore()
	open := func(executableDirectory string) (deps interface{ Close() error }, channels []catalog.ChannelSummary) {
		t.Helper()
		dependencies, err := NewInitializer(Options{
			UserConfigDir: func() (string, error) { return configurationRoot, nil },
			AppVersion:    "desktop-test", CaseBundle: fstest.MapFS{}, SuiteBundle: fstest.MapFS{},
			ExecutablePath:  func() (string, error) { return filepath.Join(executableDirectory, "llm-test-studio"), nil },
			CredentialStore: credentialStore,
		})(ctx)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := dependencies.Catalog.Snapshot(ctx, catalog.ScopeAll)
		if err != nil {
			_ = dependencies.Close()
			t.Fatal(err)
		}
		return closer(dependencies.Close), snapshot.Channels
	}

	// A release that predates the relocation wrote catalogs into the bundle.
	plainDirectory := t.TempDir()
	dependencies, err := NewInitializer(Options{
		UserConfigDir: func() (string, error) { return t.TempDir(), nil },
		AppVersion:    "desktop-test", CaseBundle: fstest.MapFS{}, SuiteBundle: fstest.MapFS{},
		ExecutablePath:  func() (string, error) { return filepath.Join(plainDirectory, "llm-test-studio"), nil },
		CredentialStore: credentialStore,
	})(ctx)
	if err != nil {
		t.Fatal(err)
	}
	created, err := dependencies.CatalogCommands.CreateChannel(ctx, catalog.CreateChannelCommand{
		Name: "bundle channel", BaseURL: "https://api.example.test/v1", APIKey: "bundle-secret", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := dependencies.Close(); err != nil {
		t.Fatal(err)
	}
	bundleDirectory := macBundleExecutableDirectory(t)
	if err := os.CopyFS(filepath.Join(bundleDirectory, "data"), os.DirFS(filepath.Join(plainDirectory, "data"))); err != nil {
		t.Fatal(err)
	}

	for _, stage := range []string{"first open after relocation", "after bundle replacement"} {
		deps, channels := open(bundleDirectory)
		if len(channels) != 1 || channels[0].ID != created.ID || !channels[0].CredentialConfigured {
			t.Fatalf("%s: channels = %#v", stage, channels)
		}
		if err := deps.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(bundleDirectory, "data")); err != nil {
			t.Fatal(err)
		}
	}
}

type closer func() error

func (c closer) Close() error { return c() }
