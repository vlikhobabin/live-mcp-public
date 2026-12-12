package artifacts

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"testing"
)

var generatedNamePattern = regexp.MustCompile(`^dcs-[0-9a-f]{32}\.xlsx$`)

func syntheticXLSX() []byte {
	// A small but meaningful OOXML-shaped payload; the persistence layer only
	// verifies bytes and never interprets the workbook.
	return []byte("PK\x03\x04synthetic-xlsx-payload")
}

func wrappedBase64(data []byte) string {
	encoded := base64.StdEncoding.EncodeToString(data)
	lines := make([]string, 0, len(encoded)/76+1)
	for index := 0; index < len(encoded); index += 76 {
		end := index + 76
		if end > len(encoded) {
			end = len(encoded)
		}
		lines = append(lines, encoded[index:end])
	}
	result := ""
	for index, line := range lines {
		if index > 0 {
			result += "\r\n"
		}
		result += line
	}
	return result
}

func artifactFor(data []byte) map[string]any {
	digest := sha256.Sum256(data)
	return map[string]any{
		"format":         "xlsx",
		"fileName":       "../../escape.xlsx",
		"sizeBytes":      len(data),
		"sha256":         base64.StdEncoding.EncodeToString(digest[:]),
		"sha256Encoding": "base64",
		"contentBase64":  wrappedBase64(data),
	}
}

func renderEnvelope(artifacts ...any) map[string]any {
	return map[string]any{
		"success":      true,
		"service":      "ai-data-read",
		"mode":         "dcs-render",
		"renderStatus": "passed",
		"artifacts":    artifacts,
		"diagnostics":  []any{},
	}
}

func requestedOutput() map[string]any {
	return map[string]any{
		"format":    "json",
		"artifacts": []any{"xlsx"},
	}
}

func diagnosticsOf(t *testing.T, payload map[string]any) []any {
	t.Helper()
	diagnostics, ok := payload["diagnostics"].([]any)
	if !ok {
		t.Fatalf("diagnostics = %T", payload["diagnostics"])
	}
	return diagnostics
}

func lastDiagnosticCode(t *testing.T, payload map[string]any) string {
	t.Helper()
	diagnostics := diagnosticsOf(t, payload)
	if len(diagnostics) == 0 {
		t.Fatal("no diagnostics were produced")
	}
	last, ok := diagnostics[len(diagnostics)-1].(map[string]any)
	if !ok {
		t.Fatalf("last diagnostic = %T", diagnostics[len(diagnostics)-1])
	}
	code, _ := last["code"].(string)
	return code
}

func assertNoCacheRoot(t *testing.T, cacheRoot string) {
	t.Helper()
	if _, err := os.Stat(cacheRoot); !os.IsNotExist(err) {
		t.Fatalf("cache root exists after a refused artifact: %v", err)
	}
}

func TestPersistPublishesVerifiedXLSX(t *testing.T) {
	data := syntheticXLSX()
	cacheRoot := filepath.Join(t.TempDir(), "cache")
	payload := renderEnvelope(artifactFor(data))

	result := PersistRenderArtifacts(payload, requestedOutput(), cacheRoot)

	if result["success"] != true {
		t.Fatalf("success = %v", result["success"])
	}
	if len(diagnosticsOf(t, result)) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diagnosticsOf(t, result))
	}
	artifacts := result["artifacts"].([]any)
	if len(artifacts) != 1 {
		t.Fatalf("artifacts = %v", artifacts)
	}
	descriptor := artifacts[0].(map[string]any)
	localPath, _ := descriptor["localPath"].(string)
	if !filepath.IsAbs(localPath) {
		t.Fatalf("localPath is not absolute: %q", localPath)
	}
	artifactDir := filepath.Join(cacheRoot, ArtifactDirName)
	if filepath.Dir(localPath) != artifactDir {
		t.Fatalf("localPath = %q, want inside %q", localPath, artifactDir)
	}
	name := filepath.Base(localPath)
	if !generatedNamePattern.MatchString(name) {
		t.Fatalf("generated name = %q", name)
	}
	if descriptor["fileName"] != name {
		t.Fatalf("fileName = %v, want %q", descriptor["fileName"], name)
	}
	if descriptor["format"] != "xlsx" || descriptor["contentOmitted"] != true {
		t.Fatalf("descriptor = %v", descriptor)
	}
	if descriptor["sizeBytes"] != len(data) {
		t.Fatalf("sizeBytes = %v", descriptor["sizeBytes"])
	}
	digest := sha256.Sum256(data)
	if descriptor["sha256"] != base64.StdEncoding.EncodeToString(digest[:]) ||
		descriptor["sha256Encoding"] != "base64" {
		t.Fatalf("digest metadata = %v", descriptor)
	}
	written, err := os.ReadFile(localPath)
	if err != nil {
		t.Fatalf("read published artifact: %v", err)
	}
	if !bytes.Equal(written, data) {
		t.Fatal("published artifact bytes differ from the verified payload")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(localPath)
		if err != nil {
			t.Fatalf("stat published artifact: %v", err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("published mode = %o, want 600", mode)
		}
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	if bytes.Contains(encoded, []byte("contentBase64")) {
		t.Fatal("contentBase64 survived into the MCP result")
	}
	// The service envelope is copied, not mutated.
	original := payload["artifacts"].([]any)[0].(map[string]any)
	if _, ok := original["contentBase64"]; !ok {
		t.Fatal("original service envelope was mutated")
	}
}

func TestPersistRefusesCorruptMetadataBeforeIO(t *testing.T) {
	data := syntheticXLSX()

	corruptDigest := artifactFor(data)
	corruptDigest["sha256"] = base64.StdEncoding.EncodeToString(make([]byte, 32))
	cacheRoot := filepath.Join(t.TempDir(), "cache")
	result := PersistRenderArtifacts(
		renderEnvelope(corruptDigest),
		requestedOutput(),
		cacheRoot,
	)
	if code := lastDiagnosticCode(t, result); code != "artifact_digest_mismatch" {
		t.Fatalf("digest diagnostic = %q", code)
	}
	assertPlaceholder(t, result)
	assertNoCacheRoot(t, cacheRoot)

	wrongSize := artifactFor(data)
	wrongSize["sizeBytes"] = len(data) + 1
	cacheRoot = filepath.Join(t.TempDir(), "cache")
	result = PersistRenderArtifacts(
		renderEnvelope(wrongSize),
		requestedOutput(),
		cacheRoot,
	)
	if code := lastDiagnosticCode(t, result); code != "artifact_size_mismatch" {
		t.Fatalf("size diagnostic = %q", code)
	}
	assertPlaceholder(t, result)
	assertNoCacheRoot(t, cacheRoot)

	invalidBase64 := artifactFor(data)
	invalidBase64["contentBase64"] = "not-base64!"
	cacheRoot = filepath.Join(t.TempDir(), "cache")
	result = PersistRenderArtifacts(
		renderEnvelope(invalidBase64),
		requestedOutput(),
		cacheRoot,
	)
	if code := lastDiagnosticCode(t, result); code != "artifact_metadata_invalid" {
		t.Fatalf("base64 diagnostic = %q", code)
	}
	assertPlaceholder(t, result)
	assertNoCacheRoot(t, cacheRoot)
}

func assertPlaceholder(t *testing.T, payload map[string]any) {
	t.Helper()
	if payload["success"] != true {
		t.Fatal("a successful service envelope must stay successful")
	}
	artifacts := payload["artifacts"].([]any)
	if len(artifacts) != 1 {
		t.Fatalf("artifacts = %v", artifacts)
	}
	descriptor := artifacts[0].(map[string]any)
	want := map[string]any{"format": "xlsx", "contentOmitted": true}
	if len(descriptor) != len(want) ||
		descriptor["format"] != "xlsx" ||
		descriptor["contentOmitted"] != true {
		t.Fatalf("placeholder = %v", descriptor)
	}
	if _, ok := descriptor["localPath"]; ok {
		t.Fatal("refused artifact was reported as saved")
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	if bytes.Contains(encoded, []byte("contentBase64")) {
		t.Fatal("contentBase64 survived a refused artifact")
	}
}

func TestPersistNeverWritesUnrequestedArtifact(t *testing.T) {
	data := syntheticXLSX()
	cacheRoot := filepath.Join(t.TempDir(), "cache")
	result := PersistRenderArtifacts(
		renderEnvelope(artifactFor(data)),
		nil,
		cacheRoot,
	)
	artifacts := result["artifacts"].([]any)
	descriptor := artifacts[0].(map[string]any)
	if len(descriptor) != 2 ||
		descriptor["format"] != "xlsx" ||
		descriptor["contentOmitted"] != true {
		t.Fatalf("unrequested artifact descriptor = %v", descriptor)
	}
	assertNoCacheRoot(t, cacheRoot)

	other := map[string]any{"format": "pdf", "fileName": "x.pdf"}
	result = PersistRenderArtifacts(
		renderEnvelope(other),
		requestedOutput(),
		cacheRoot,
	)
	diagnostics := diagnosticsOf(t, result)
	if len(diagnostics) != 1 ||
		diagnostics[0].(map[string]any)["code"] != "artifact_missing" {
		t.Fatalf("missing diagnostic = %v", diagnostics)
	}
	if published := result["artifacts"].([]any)[0].(map[string]any); published["format"] != "pdf" ||
		published["contentOmitted"] != true || len(published) != 2 {
		t.Fatalf("other artifact descriptor = %v", published)
	}
	assertNoCacheRoot(t, cacheRoot)
}

func TestPersistKeepsServiceErrorEnvelopeUnchanged(t *testing.T) {
	cacheRoot := filepath.Join(t.TempDir(), "cache")
	serviceError := map[string]any{
		"success": false,
		"service": "ai-data-read",
		"code":    "request_invalid",
		"message": "bad request",
		"details": map[string]any{"field": "x"},
	}
	result := PersistRenderArtifacts(serviceError, requestedOutput(), cacheRoot)
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	expected, err := json.Marshal(serviceError)
	if err != nil {
		t.Fatalf("marshal expected: %v", err)
	}
	if !bytes.Equal(encoded, expected) {
		t.Fatalf("service error envelope changed: %s", encoded)
	}
	assertNoCacheRoot(t, cacheRoot)
}

func TestPersistRefusesSymlinkedArtifactDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("junction confinement is exercised by the shared stdio scenario")
	}
	data := syntheticXLSX()
	workdir := t.TempDir()
	cacheRoot := filepath.Join(workdir, "cache")
	sibling := filepath.Join(workdir, "sibling")
	if err := os.Mkdir(cacheRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(sibling, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinelPath := filepath.Join(sibling, "sentinel.bin")
	if err := os.WriteFile(sentinelPath, []byte("sentinel"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sibling, filepath.Join(cacheRoot, ArtifactDirName)); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	result := PersistRenderArtifacts(
		renderEnvelope(artifactFor(data)),
		requestedOutput(),
		cacheRoot,
	)
	if code := lastDiagnosticCode(t, result); code != "artifact_write_failed" {
		t.Fatalf("diagnostic = %q", code)
	}
	assertPlaceholder(t, result)
	entries, err := os.ReadDir(sibling)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	if len(names) != 1 || names[0] != "sentinel.bin" {
		t.Fatalf("sibling directory gained entries: %v", names)
	}
	if content, err := os.ReadFile(sentinelPath); err != nil || string(content) != "sentinel" {
		t.Fatalf("sentinel changed: %q err=%v", content, err)
	}
	info, err := os.Lstat(filepath.Join(cacheRoot, ArtifactDirName))
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("artifact directory entry was replaced: %v err=%v", info, err)
	}
}

func TestPersistRefusesSymlinkThatStaysInsideCacheRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("junction confinement is exercised by the shared stdio scenario")
	}
	// os.Root would correctly follow an in-root symlink; the published
	// guarantee is stricter, so the artifact directory itself must always be
	// a real directory and no write may land behind a link.
	data := syntheticXLSX()
	cacheRoot := filepath.Join(t.TempDir(), "cache")
	realDirectory := filepath.Join(cacheRoot, "real-artifacts")
	if err := os.MkdirAll(realDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinelPath := filepath.Join(realDirectory, "sentinel.bin")
	if err := os.WriteFile(sentinelPath, []byte("sentinel"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(
		realDirectory,
		filepath.Join(cacheRoot, ArtifactDirName),
	); err != nil {
		t.Fatalf("create in-root symlink: %v", err)
	}
	result := PersistRenderArtifacts(
		renderEnvelope(artifactFor(data)),
		requestedOutput(),
		cacheRoot,
	)
	if code := lastDiagnosticCode(t, result); code != "artifact_write_failed" {
		t.Fatalf("diagnostic = %q", code)
	}
	assertPlaceholder(t, result)
	entries, err := os.ReadDir(realDirectory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "sentinel.bin" {
		t.Fatalf("in-root link target gained entries: %v", entries)
	}
	if content, err := os.ReadFile(sentinelPath); err != nil || string(content) != "sentinel" {
		t.Fatalf("sentinel changed: %q err=%v", content, err)
	}
}

func TestPersistRefusesWritableArtifactDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX ownership/mode guard is not meaningful on Windows")
	}
	data := syntheticXLSX()
	cacheRoot := filepath.Join(t.TempDir(), "cache")
	artifactDir := filepath.Join(cacheRoot, ArtifactDirName)
	if err := os.MkdirAll(artifactDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(artifactDir, 0o777); err != nil {
		t.Fatal(err)
	}
	result := PersistRenderArtifacts(
		renderEnvelope(artifactFor(data)),
		requestedOutput(),
		cacheRoot,
	)
	if code := lastDiagnosticCode(t, result); code != "artifact_write_failed" {
		t.Fatalf("diagnostic = %q", code)
	}
	assertPlaceholder(t, result)
	entries, err := os.ReadDir(artifactDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("writable artifact directory gained entries: %v", entries)
	}
}

func TestGeneratedNameCollisionNeverOverwrites(t *testing.T) {
	data := syntheticXLSX()
	cacheRoot := filepath.Join(t.TempDir(), "cache")
	artifactDir := filepath.Join(cacheRoot, ArtifactDirName)
	if err := os.MkdirAll(artifactDir, 0o700); err != nil {
		t.Fatal(err)
	}
	existingPath := filepath.Join(artifactDir, "dcs-deadbeefdeadbeefdeadbeefdeadbeef.xlsx")
	if err := os.WriteFile(existingPath, []byte("pre-existing artifact"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := writeGeneratedXLSXAs(
		data,
		cacheRoot,
		"dcs-deadbeefdeadbeefdeadbeefdeadbeef.xlsx",
	); err == nil {
		t.Fatal("exclusive create unexpectedly overwrote an existing file")
	}
	content, err := os.ReadFile(existingPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "pre-existing artifact" {
		t.Fatalf("pre-existing artifact changed: %q", content)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(existingPath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("pre-existing mode changed: %o", info.Mode().Perm())
		}
	}
}

func TestPersistAppendsArtifactMissingAndKeepsServerDiagnostics(t *testing.T) {
	cacheRoot := filepath.Join(t.TempDir(), "cache")
	payload := map[string]any{
		"success":     true,
		"service":     "ai-data-read",
		"artifacts":   []any{},
		"diagnostics": []any{map[string]any{"code": "server_note"}, "ignored"},
	}
	result := PersistRenderArtifacts(payload, requestedOutput(), cacheRoot)
	diagnostics := diagnosticsOf(t, result)
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostics = %v", diagnostics)
	}
	if diagnostics[0].(map[string]any)["code"] != "server_note" {
		t.Fatalf("server diagnostic was not preserved: %v", diagnostics[0])
	}
	if diagnostics[1].(map[string]any)["code"] != "artifact_missing" {
		t.Fatalf("missing diagnostic was not appended: %v", diagnostics[1])
	}
	if artifacts := result["artifacts"].([]any); len(artifacts) != 0 {
		t.Fatalf("artifacts = %v", artifacts)
	}
	assertNoCacheRoot(t, cacheRoot)
}

func TestPersistRefusesSymlinkedCacheRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("junction cache-root confinement is exercised by the shared stdio scenario")
	}
	data := syntheticXLSX()
	workdir := t.TempDir()
	target := filepath.Join(workdir, "sibling")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinelPath := filepath.Join(target, "sentinel.bin")
	if err := os.WriteFile(sentinelPath, []byte("sentinel"), 0o600); err != nil {
		t.Fatal(err)
	}
	cacheRoot := filepath.Join(workdir, "cache")
	if err := os.Symlink(target, cacheRoot); err != nil {
		t.Fatalf("create cache-root symlink: %v", err)
	}

	result := PersistRenderArtifacts(
		renderEnvelope(artifactFor(data)),
		requestedOutput(),
		cacheRoot,
	)
	if code := lastDiagnosticCode(t, result); code != "artifact_write_failed" {
		t.Fatalf("diagnostic = %q", code)
	}
	assertPlaceholder(t, result)
	entries, err := os.ReadDir(target)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "sentinel.bin" {
		t.Fatalf("cache-root link target gained entries: %v", entries)
	}
	if content, err := os.ReadFile(sentinelPath); err != nil || string(content) != "sentinel" {
		t.Fatalf("sentinel changed: %q err=%v", content, err)
	}
	if info, err := os.Lstat(cacheRoot); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("cache-root symlink was replaced: %v err=%v", info, err)
	}
}

func TestPersistAllowsLinkedCacheRootParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX relocated-home symlink fixture")
	}
	// A deliberately relocated HOME/.cache is trusted configuration. Python
	// follows parent aliases and only refuses a link in the final CACHE_ROOT
	// component; the Go implementation must keep that compatibility.
	data := syntheticXLSX()
	workdir := t.TempDir()
	realHome := filepath.Join(workdir, "real-home")
	if err := os.Mkdir(realHome, 0o700); err != nil {
		t.Fatal(err)
	}
	homeLink := filepath.Join(workdir, "home")
	if err := os.Symlink(realHome, homeLink); err != nil {
		t.Fatalf("create relocated-home symlink: %v", err)
	}
	cacheRoot := filepath.Join(homeLink, ".cache", "live-mcp-for-1c")

	result := PersistRenderArtifacts(
		renderEnvelope(artifactFor(data)),
		requestedOutput(),
		cacheRoot,
	)
	if diagnostics := diagnosticsOf(t, result); len(diagnostics) != 0 {
		t.Fatalf("linked parent was rejected: %v", diagnostics)
	}
	artifacts := result["artifacts"].([]any)
	descriptor := artifacts[0].(map[string]any)
	localPath, _ := descriptor["localPath"].(string)
	if localPath == "" {
		t.Fatal("linked-parent artifact was not published")
	}
	artifactDir := filepath.Join(cacheRoot, ArtifactDirName)
	if filepath.Dir(localPath) != artifactDir {
		t.Fatalf("localPath = %q, want inside %q", localPath, artifactDir)
	}
	written, err := os.ReadFile(localPath)
	if err != nil {
		t.Fatalf("read linked-parent artifact: %v", err)
	}
	if !bytes.Equal(written, data) {
		t.Fatal("linked-parent artifact bytes differ")
	}
	realArtifactDir := filepath.Join(
		realHome, ".cache", "live-mcp-for-1c", ArtifactDirName,
	)
	linkedInfo, err := os.Stat(artifactDir)
	if err != nil {
		t.Fatal(err)
	}
	realInfo, err := os.Stat(realArtifactDir)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(linkedInfo, realInfo) {
		t.Fatal("artifact directory did not resolve through the trusted parent alias")
	}
	leafInfo, err := os.Lstat(cacheRoot)
	if err != nil || leafInfo.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("CACHE_ROOT leaf was replaced by a link: %v err=%v", leafInfo, err)
	}
}

func TestPersistRejectsDigestWithWhitespace(t *testing.T) {
	data := syntheticXLSX()
	validDigest := base64.StdEncoding.EncodeToString(sha256Bytes(data))
	for _, test := range []struct {
		name   string
		digest string
	}{
		{"crlf", validDigest[:10] + "\r\n" + validDigest[10:]},
		{"lf", validDigest[:10] + "\n" + validDigest[10:]},
		{"space", validDigest[:10] + " " + validDigest[10:]},
	} {
		t.Run(test.name, func(t *testing.T) {
			cacheRoot := filepath.Join(t.TempDir(), "cache")
			artifact := artifactFor(data)
			artifact["sha256"] = test.digest
			result := PersistRenderArtifacts(
				renderEnvelope(artifact),
				requestedOutput(),
				cacheRoot,
			)
			if code := lastDiagnosticCode(t, result); code != "artifact_metadata_invalid" {
				t.Fatalf("diagnostic = %q, want artifact_metadata_invalid", code)
			}
			assertPlaceholder(t, result)
			assertNoCacheRoot(t, cacheRoot)
		})
	}
}

func sha256Bytes(data []byte) []byte {
	digest := sha256.Sum256(data)
	return digest[:]
}

func TestCleanupOwnedArtifactUsesOpenIdentity(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX unlink-while-open identity semantics")
	}
	cacheRoot := filepath.Join(t.TempDir(), "cache")
	if err := os.MkdirAll(cacheRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(cacheRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	child, _, err := openOrCreateDirectory(root, ArtifactDirName)
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close()

	// Happy path: the created entry is removed while its descriptor stays
	// open, which pins the inode and keeps the identity check meaningful.
	created, err := child.OpenFile(
		"dcs-test.xlsx",
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		artifactFileMode,
	)
	if err != nil {
		t.Fatal(err)
	}
	createdInfo, err := created.Stat()
	if err != nil {
		t.Fatal(err)
	}
	cleanupOwnedArtifact(child, "dcs-test.xlsx", createdInfo)
	if _, err := child.Lstat("dcs-test.xlsx"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("owned entry was not removed: %v", err)
	}
	if _, err := created.Stat(); err != nil {
		t.Fatalf("open descriptor lost after owned removal: %v", err)
	}
	_ = created.Close()

	// Replacement safety: an entry created after our inode was unlinked must
	// never be removed by stale metadata.
	replaced, err := child.OpenFile(
		"dcs-test.xlsx",
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		artifactFileMode,
	)
	if err != nil {
		t.Fatal(err)
	}
	replacedInfo, err := replaced.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Remove("dcs-test.xlsx"); err != nil {
		t.Fatalf("unlink open file: %v", err)
	}
	foreign, err := child.OpenFile(
		"dcs-test.xlsx",
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		artifactFileMode,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := foreign.Write([]byte("foreign")); err != nil {
		t.Fatal(err)
	}
	_ = foreign.Close()
	cleanupOwnedArtifact(child, "dcs-test.xlsx", replacedInfo)
	content, err := child.ReadFile("dcs-test.xlsx")
	if err != nil {
		t.Fatalf("replacement entry was removed: %v", err)
	}
	if string(content) != "foreign" {
		t.Fatalf("foreign entry changed: %q", content)
	}
	_ = replaced.Close()
}

func TestOpenCacheRootHandlesVolumeRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX volume-root fixture")
	}
	root, rootPath, err := openCacheRoot(string(filepath.Separator))
	if err != nil {
		t.Fatalf("open volume root: %v", err)
	}
	defer root.Close()
	if err := verifyRootPath(rootPath, root); err != nil {
		t.Fatalf("verify volume root: %v", err)
	}
}

func TestPersistPreservesSymlinkedParentDotDotSemantics(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX symlink + .. resolution fixture")
	}
	data := syntheticXLSX()
	separator := string(filepath.Separator)
	setup := func(t *testing.T) (string, string) {
		workdir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(workdir, "a"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(workdir, "b", "inner"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(
			filepath.Join(workdir, "b", "inner"),
			filepath.Join(workdir, "a", "alias"),
		); err != nil {
			t.Fatalf("create alias symlink: %v", err)
		}
		// Deliberately raw: a filepath.Join would clean "alias/.." and change
		// the resolved directory. The kernel resolves a/alias -> b/inner, then
		// ".." -> b, so the real parent is b/new-parent (missing at first),
		// not a/new-parent.
		rawCacheRoot := workdir + separator + "a" + separator + "alias" +
			separator + ".." + separator + "new-parent" + separator + "cache"
		return workdir, rawCacheRoot
	}

	t.Run("publishes_under_resolved_parent", func(t *testing.T) {
		workdir, rawCacheRoot := setup(t)
		result := PersistRenderArtifacts(
			renderEnvelope(artifactFor(data)),
			requestedOutput(),
			rawCacheRoot,
		)
		if diagnostics := diagnosticsOf(t, result); len(diagnostics) != 0 {
			t.Fatalf("raw .. path was rejected: %v", diagnostics)
		}
		descriptor := result["artifacts"].([]any)[0].(map[string]any)
		localPath, _ := descriptor["localPath"].(string)
		if localPath == "" {
			t.Fatal("artifact was not published")
		}
		written, err := os.ReadFile(localPath)
		if err != nil {
			t.Fatalf("read published artifact through raw path: %v", err)
		}
		if !bytes.Equal(written, data) {
			t.Fatal("published bytes differ")
		}
		name := descriptor["fileName"].(string)
		expectedFile := filepath.Join(
			workdir, "b", "new-parent", "cache", ArtifactDirName, name,
		)
		linkedInfo, err := os.Stat(localPath)
		if err != nil {
			t.Fatalf("stat localPath: %v", err)
		}
		expectedInfo, err := os.Stat(expectedFile)
		if err != nil {
			t.Fatalf("resolved parent did not receive the artifact: %v", err)
		}
		if !os.SameFile(linkedInfo, expectedInfo) {
			t.Fatal("localPath does not resolve to the real b/cache artifact")
		}
		for _, cleanedParent := range []string{
			filepath.Join(workdir, "a", "new-parent"),
			filepath.Join(workdir, "a", "cache"),
		} {
			if _, err := os.Lstat(cleanedParent); !os.IsNotExist(err) {
				t.Fatalf(
					"artifact was silently written under cleaned alias parent %s: %v",
					cleanedParent,
					err,
				)
			}
		}
	})

	t.Run("refuses_leaf_link_after_dotdot", func(t *testing.T) {
		workdir, rawCacheRoot := setup(t)
		outside := filepath.Join(workdir, "outside")
		if err := os.Mkdir(outside, 0o700); err != nil {
			t.Fatal(err)
		}
		sentinel := filepath.Join(outside, "sentinel.bin")
		if err := os.WriteFile(sentinel, []byte("sentinel"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(
			filepath.Join(workdir, "b", "new-parent"), 0o700,
		); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(
			outside,
			filepath.Join(workdir, "b", "new-parent", "cache"),
		); err != nil {
			t.Fatalf("create leaf symlink: %v", err)
		}
		result := PersistRenderArtifacts(
			renderEnvelope(artifactFor(data)),
			requestedOutput(),
			rawCacheRoot,
		)
		if code := lastDiagnosticCode(t, result); code != "artifact_write_failed" {
			t.Fatalf("diagnostic = %q", code)
		}
		assertPlaceholder(t, result)
		if content, err := os.ReadFile(sentinel); err != nil || string(content) != "sentinel" {
			t.Fatalf("outside sentinel changed: %q err=%v", content, err)
		}
		entries, err := os.ReadDir(outside)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "sentinel.bin" {
			t.Fatalf("outside directory gained entries: %v", entries)
		}
		for _, cleanedParent := range []string{
			filepath.Join(workdir, "a", "new-parent"),
			filepath.Join(workdir, "a", "cache"),
		} {
			if _, err := os.Lstat(cleanedParent); !os.IsNotExist(err) {
				t.Fatalf(
					"leaf link was silently bypassed under cleaned alias parent %s: %v",
					cleanedParent,
					err,
				)
			}
		}
	})
}
