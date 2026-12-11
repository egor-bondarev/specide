//go:build integration

package gitservice_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/wait"
	"golang.org/x/crypto/ssh"

	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/testutil"
)

const giteaUser, giteaPassword = "specide", "specide-test-password"

// gitea starts a Gitea container with one repository "specs" (main with a
// README) and returns its SSH URL and a production runner whose key Gitea
// trusts, with the container's host key as the only known host.
func gitea(t *testing.T) (string, gitservice.Runner) {
	t.Helper()
	ctx := context.Background()
	c, err := testcontainers.Run(ctx, "gitea/gitea:1.24",
		testcontainers.WithExposedPorts("3000/tcp", "22/tcp"),
		testcontainers.WithEnv(map[string]string{"GITEA__security__INSTALL_LOCK": "true"}),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/api/healthz").WithPort("3000/tcp").WithStartupTimeout(2*time.Minute)),
	)
	testcontainers.CleanupContainer(t, c)
	require.NoError(t, err)

	code, out, err := c.Exec(ctx, []string{"gitea", "admin", "user", "create", "--admin",
		"--username", giteaUser, "--password", giteaPassword, "--email", "specide@example.com",
		"--must-change-password=false"}, tcexec.WithUser("git"), tcexec.Multiplexed())
	require.NoError(t, err)
	msg, _ := io.ReadAll(out)
	require.Zero(t, code, string(msg))

	host, err := c.Host(ctx)
	require.NoError(t, err)
	httpPort, err := c.MappedPort(ctx, "3000/tcp")
	require.NoError(t, err)
	sshPort, err := c.MappedPort(ctx, "22/tcp")
	require.NoError(t, err)
	api := fmt.Sprintf("http://%s:%s/api/v1", host, httpPort.Port())

	home := t.TempDir()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	block, err := ssh.MarshalPrivateKey(priv, "")
	require.NoError(t, err)
	keyPath := filepath.Join(home, "id_ed25519")
	require.NoError(t, os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600))
	sshPub, err := ssh.NewPublicKey(pub)
	require.NoError(t, err)

	giteaPost(t, api+"/user/keys", map[string]any{"title": "specide", "key": string(ssh.MarshalAuthorizedKey(sshPub))})
	giteaPost(t, api+"/user/repos", map[string]any{"name": "specs", "auto_init": true, "default_branch": "main"})
	for _, name := range []string{"a", "b"} {
		content := base64.StdEncoding.EncodeToString([]byte("# " + strings.ToUpper(name) + "\n"))
		giteaPost(t, api+"/repos/"+giteaUser+"/specs/contents/specs/"+name+".md", map[string]any{"content": content, "message": "Add " + name})
	}

	keys, err := exec.Command("ssh-keyscan", "-p", sshPort.Port(), host).Output()
	require.NoError(t, err)
	require.NotEmpty(t, keys, "ssh-keyscan found no host keys")
	knownHosts := filepath.Join(home, "known_hosts")
	require.NoError(t, os.WriteFile(knownHosts, keys, 0o600))

	// ssh reads ~/.ssh from the passwd entry, not $HOME, so the test's
	// known_hosts is added to the production SSH command instead.
	r := gitservice.NewRunner(keyPath)
	r.Env = append(r.Env, testutil.Runner().Env...)
	for i, kv := range r.Env {
		if strings.HasPrefix(kv, "GIT_SSH_COMMAND=") {
			r.Env[i] = kv + " -o UserKnownHostsFile=" + knownHosts
		}
	}
	return fmt.Sprintf("ssh://git@%s:%s/%s/specs.git", host, sshPort.Port(), giteaUser), r
}

func giteaPost(t *testing.T, url string, body any) {
	t.Helper()
	data, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	require.NoError(t, err)
	req.SetBasicAuth(giteaUser, giteaPassword)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	msg, _ := io.ReadAll(resp.Body)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(msg))
}

// The two-editors scenario over SSH against a real Git server.
func TestGitea_TwoEditorsOnOneBranch(t *testing.T) {
	ctx := context.Background()
	url, runner := gitea(t)
	data := t.TempDir()
	mirror, err := gitservice.OpenMirror(ctx, runner, filepath.Join(data, "mirror.git"), url)
	require.NoError(t, err)
	clones := gitservice.NewClones(mirror, filepath.Join(data, "users"), url)

	commitAs(t, clones, alice, anna, "specs/a.md", "# A\n\nAnna.\n")
	commitAs(t, clones, bob, boris, "specs/b.md", "# B\n\nBoris.\n")
	_, err = clones.Push(ctx, alice)
	require.NoError(t, err)

	_, err = clones.Push(ctx, bob)
	require.ErrorIs(t, err, gitservice.ErrPushRejected)

	fetched, err := clones.Fetch(ctx, bob)
	require.NoError(t, err)
	require.Equal(t, 1, fetched.Ahead)
	require.Equal(t, 1, fetched.Behind)
	_, err = clones.Pull(ctx, bob)
	require.NoError(t, err)
	st, err := clones.Push(ctx, bob)
	require.NoError(t, err)
	require.Zero(t, st.Ahead)

	require.NoError(t, mirror.Sync(ctx))
	mirrorDir := filepath.Join(data, "mirror.git")
	require.Equal(t, "Change specs/b.md\nChange specs/a.md",
		testutil.Git(t, mirrorDir, "log", "-2", "--format=%s", "main"))
	require.Equal(t, "0", testutil.Git(t, mirrorDir, "rev-list", "--merges", "--count", "main"), "history stays linear")
	f, err := mirror.ReadFile(ctx, "main", "specs/b.md")
	require.NoError(t, err)
	require.Equal(t, "# B\n\nBoris.\n", f.Content)
}
