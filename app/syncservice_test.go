package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncPushPullSharedRepo(t *testing.T) {
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	if out, err := exec.Command("git", "init", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}

	pathsA := testPaths(t)
	storeA, err := OpenStore(pathsA.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer storeA.Close()
	cid, _ := storeA.CreateCollection("Demo")
	fid, _ := storeA.CreateFolder(cid, "", "Nested")
	rid, _ := storeA.CreateRequest(cid, fid, "Ping")
	_ = storeA.SaveRequest(Request{ID: rid, Name: "Ping", Method: "GET", URL: "https://example.com/ping"})
	_ = storeA.SaveEnvironments(EnvState{Version: 1, ActiveEnvironmentID: "e1", Environments: []Environment{{
		ID: "e1", Name: "Local", Variables: []EnvVariable{{Key: "host", Value: "localhost"}},
	}}})

	prefsA := filepath.Join(t.TempDir(), "sync.json")
	if err := SaveSyncPrefs(prefsA, SyncPrefs{RepoURL: remote, Branch: "main"}); err != nil {
		t.Fatal(err)
	}
	svcA := NewSyncService(storeA, pathsA, prefsA)
	keyText, err := svcA.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	out := svcA.Run(context.Background(), "push")
	if !out.OK {
		t.Fatalf("push = %#v", out)
	}
	work := SyncWorkTree(prefsA)
	collDir := filepath.Join(work, "api-z", "collections", cid)
	structure, err := os.ReadFile(filepath.Join(collDir, "collection.json"))
	if err != nil {
		t.Fatalf("structure file: %v", err)
	}
	if !strings.Contains(string(structure), rid) || !strings.Contains(string(structure), "Ping") {
		t.Fatalf("structure missing request ref: %s", structure)
	}
	settings, err := os.ReadFile(filepath.Join(collDir, "settings.enc"))
	if err != nil || strings.Contains(string(settings), "https://example.com") {
		t.Fatalf("settings should be encrypted: %v %q", err, settings)
	}
	reqPath := filepath.Join(collDir, "requests", rid+".enc")
	firstCipher, err := os.ReadFile(reqPath)
	if err != nil {
		t.Fatalf("request file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(work, "README.md")); !os.IsNotExist(err) {
		t.Fatalf("sync created a root README: %v", err)
	}
	if _, err := os.Stat(filepath.Join(work, "api-z", "key.kcv")); err != nil {
		t.Fatalf("kcv: %v", err)
	}

	// A no-op push must reuse ciphertext rather than rewrite entity files.
	out = svcA.Run(context.Background(), "push")
	if !out.OK {
		t.Fatalf("second push = %#v", out)
	}
	secondCipher, err := os.ReadFile(reqPath)
	if err != nil || string(firstCipher) != string(secondCipher) {
		t.Fatalf("unchanged request ciphertext was rewritten")
	}

	pathsB := testPaths(t)
	storeB, err := OpenStore(pathsB.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer storeB.Close()
	prefsB := filepath.Join(t.TempDir(), "sync.json")
	if err := SaveSyncPrefs(prefsB, SyncPrefs{RepoURL: remote, Branch: "main"}); err != nil {
		t.Fatal(err)
	}
	svcB := NewSyncService(storeB, pathsB, prefsB)
	if err := svcB.ImportKey(keyText); err != nil {
		t.Fatal(err)
	}
	out = svcB.Run(context.Background(), "pull")
	if !out.OK {
		t.Fatalf("pull = %#v", out)
	}
	tree, err := storeB.LoadTree()
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Collections) != 1 || tree.Collections[0].ID != cid || len(tree.Requests) != 1 || tree.Requests[0].ID != rid {
		t.Fatalf("imported tree = %#v", tree)
	}
	env, _ := storeB.LoadEnvironments()
	if len(env.Environments) != 1 || env.Environments[0].Name != "Local" {
		t.Fatalf("imported env = %#v", env)
	}

	// Pull again keeps local-only data and does not duplicate rows.
	extra, _ := storeB.CreateCollection("LocalOnly")
	out = svcB.Run(context.Background(), "pull")
	if !out.OK {
		t.Fatalf("second pull = %#v", out)
	}
	tree, _ = storeB.LoadTree()
	if len(tree.Collections) != 2 {
		t.Fatalf("collections after pull = %#v", tree.Collections)
	}
	if _, ok := tree.Collection(extra); !ok {
		t.Fatal("local-only collection removed")
	}
	var names []string
	for _, c := range tree.Collections {
		names = append(names, c.Name)
	}
	if !strings.Contains(strings.Join(names, ","), "Demo") {
		t.Fatalf("remote collection missing: %v", names)
	}
}

func TestSyncMultipartAttachments(t *testing.T) {
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	if out, err := exec.Command("git", "init", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	file := filepath.Join(root, "payload.txt")
	if err := os.WriteFile(file, []byte("secret-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	pathsA := testPaths(t)
	storeA, err := OpenStore(pathsA.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer storeA.Close()
	cid, _ := storeA.CreateCollection("Upload")
	rid, _ := storeA.CreateRequest(cid, "", "Upload")
	_ = storeA.SaveRequest(Request{ID: rid, Name: "Upload", Method: "POST", URL: "https://example.com/upload",
		HeadersText: "Content-Type: multipart/form-data", BodyText: "file: @" + file})

	prefsA := filepath.Join(t.TempDir(), "sync.json")
	_ = SaveSyncPrefs(prefsA, SyncPrefs{RepoURL: remote, Branch: "main"})
	svcA := NewSyncService(storeA, pathsA, prefsA)
	keyText, _ := svcA.GenerateKey()
	if out := svcA.Run(context.Background(), "push"); !out.OK {
		t.Fatalf("push = %#v", out)
	}
	work := SyncWorkTree(prefsA)
	entries, err := os.ReadDir(filepath.Join(work, "api-z", "attachments"))
	if err != nil || len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), ".enc") {
		t.Fatalf("attachment entries = %v, %v", entries, err)
	}
	raw, _ := os.ReadFile(filepath.Join(work, "api-z", "attachments", entries[0].Name()))
	if strings.Contains(string(raw), "secret-bytes") {
		t.Fatal("attachment stored in plaintext")
	}

	pathsB := testPaths(t)
	storeB, err := OpenStore(pathsB.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer storeB.Close()
	prefsB := filepath.Join(t.TempDir(), "sync.json")
	_ = SaveSyncPrefs(prefsB, SyncPrefs{RepoURL: remote, Branch: "main"})
	svcB := NewSyncService(storeB, pathsB, prefsB)
	if err := svcB.ImportKey(keyText); err != nil {
		t.Fatal(err)
	}
	if out := svcB.Run(context.Background(), "pull"); !out.OK {
		t.Fatalf("pull = %#v", out)
	}
	tree, _ := storeB.LoadTree()
	if len(tree.Requests) != 1 {
		t.Fatalf("requests = %#v", tree.Requests)
	}
	body := tree.Requests[0].BodyText
	if !strings.Contains(body, pathsB.Attachments) {
		t.Fatalf("body not rewritten to local attachment: %q", body)
	}
	local := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.SplitN(body, ":", 2)[1]), "@"))
	data, err := os.ReadFile(local)
	if err != nil || string(data) != "secret-bytes" {
		t.Fatalf("local attachment = %q, %v", data, err)
	}
}

func TestSyncSnippets(t *testing.T) {
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	if out, err := exec.Command("git", "init", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	pathsA := testPaths(t)
	dirA := SnippetsDir(pathsA.ConfigDir)
	if err := SaveSnippets(dirA, []Snippet{{
		ID: "s1", Name: "WS auth", Payload: `{"token":"secret"}`, Tags: []string{"ws"},
		UpdatedAt: 1,
	}}); err != nil {
		t.Fatal(err)
	}
	storeA, err := OpenStore(pathsA.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer storeA.Close()
	prefsA := filepath.Join(t.TempDir(), "sync.json")
	_ = SaveSyncPrefs(prefsA, SyncPrefs{RepoURL: remote, Branch: "main"})
	svcA := NewSyncService(storeA, pathsA, prefsA)
	keyText, err := svcA.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	if out := svcA.Run(context.Background(), "push"); !out.OK {
		t.Fatalf("push = %#v", out)
	}
	work := SyncWorkTree(prefsA)
	if _, err := os.Stat(filepath.Join(work, "api-z", "snippets", "index.json")); err != nil {
		t.Fatalf("snippet index: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(work, "api-z", "snippets", "s1.enc"))
	if err != nil || strings.Contains(string(raw), "secret") {
		t.Fatalf("snippet cipher = %q, %v", raw, err)
	}
	localFiles, _ := os.ReadDir(dirA)
	var jsonFiles int
	for _, entry := range localFiles {
		if strings.HasSuffix(entry.Name(), ".json") {
			jsonFiles++
		}
	}
	if jsonFiles != 2 {
		t.Fatalf("local snippet files = %d", jsonFiles)
	}

	pathsB := testPaths(t)
	storeB, err := OpenStore(pathsB.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer storeB.Close()
	prefsB := filepath.Join(t.TempDir(), "sync.json")
	_ = SaveSyncPrefs(prefsB, SyncPrefs{RepoURL: remote, Branch: "main"})
	svcB := NewSyncService(storeB, pathsB, prefsB)
	if err := svcB.ImportKey(keyText); err != nil {
		t.Fatal(err)
	}
	if out := svcB.Run(context.Background(), "pull"); !out.OK {
		t.Fatalf("pull = %#v", out)
	}
	got, err := LoadSnippets(SnippetsDir(pathsB.ConfigDir))
	if err != nil || len(got) != 1 || got[0].Name != "WS auth" || got[0].Payload != `{"token":"secret"}` {
		t.Fatalf("pulled snippets = %#v, %v", got, err)
	}
	got[0].Payload = `{"token":"new"}`
	got[0].UpdatedAt = 10
	if _, err := storeB.CreateCollection("B"); err != nil {
		t.Fatal(err)
	}
	if err := SaveSnippets(SnippetsDir(pathsB.ConfigDir), got); err != nil {
		t.Fatal(err)
	}
	if out := svcB.Run(context.Background(), "push"); !out.OK {
		t.Fatalf("push B = %#v", out)
	}
	if out := svcA.Run(context.Background(), "pull"); !out.OK {
		t.Fatalf("pull A = %#v", out)
	}
	got, err = LoadSnippets(SnippetsDir(pathsA.ConfigDir))
	if err != nil || len(got) != 1 || got[0].Payload != `{"token":"new"}` {
		t.Fatalf("merged snippets = %#v, %v", got, err)
	}
}
