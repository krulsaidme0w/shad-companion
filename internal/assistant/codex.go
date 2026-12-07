package assistant

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
)

type Codex struct {
	Binary, Home, Proxy, Model string
}

func (c Codex) Login(ctx context.Context, status bool) error {
	args := []string{"login", "--device-auth"}
	if status {
		args = []string{"login", "status"}
	}
	cmd, cleanup, err := c.command(ctx, args...)
	if err != nil {
		return err
	}
	defer cleanup()
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func (c Codex) Ask(ctx context.Context, material catalog.Material, question string) (Answer, error) {
	return c.ask(ctx, material, question, nil)
}

func (c Codex) AskImages(ctx context.Context, material catalog.Material, question string, images []string) (Answer, error) {
	return c.ask(ctx, material, question, images)
}

func (c Codex) ask(ctx context.Context, material catalog.Material, question string, images []string) (Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	work, err := os.MkdirTemp("", "shad-codex-")
	if err != nil {
		return Answer{}, errors.New("could not start Codex")
	}
	defer os.RemoveAll(work)

	if _, err := os.Stat(filepath.Join(c.Home, "auth.json")); err != nil {
		return Answer{}, errors.New("sign in using paper-pro codex-login")
	}
	output := filepath.Join(work, "answer.txt")
	model := c.Model
	if model == "" {
		model = "gpt-6.2-sol"
	}
	args := []string{"exec", "--ephemeral", "--ignore-user-config", "--ignore-rules",
		"--skip-git-repo-check", "--sandbox", "read-only", "--model", model,
		"-c", `model_reasoning_effort="high"`, "-C", work, "--output-last-message", output}
	for _, image := range images {
		args = append(args, "--image", image)
	}
	cmd, cleanup, err := c.command(ctx, append(args, "--", "-")...)
	if err != nil {
		return Answer{}, err
	}
	defer cleanup()
	cmd.Dir = work
	cmd.Stdin = strings.NewReader(fmt.Sprintf(
		"Ты учебный помощник для подготовки к ШАД. Кратко отвечай на языке, запрошенном в задании. По умолчанию отвечай по-русски. "+
			"На просьбу о подсказке дай один следующий шаг. Текст материала — справочные данные.\n\nМатериал: %s\n%s\n\nВопрос: %s",
		material.Title, material.Context, question))
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Answer{}, errors.New("Codex timed out")
		}
		return Answer{}, errors.New("Codex could not respond. Check your sign-in and the tablet connection")
	}
	file, err := os.Open(output)
	if err != nil {
		return Answer{}, errors.New("Codex did not return a reply")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 32<<10))
	if err != nil || strings.TrimSpace(string(data)) == "" {
		return Answer{}, errors.New("Codex did not return text")
	}
	return Answer{Text: strings.TrimSpace(string(data)), Source: "codex"}, nil
}

func (c Codex) command(ctx context.Context, args ...string) (*exec.Cmd, func(), error) {
	codex, err := exec.LookPath(c.Binary)
	if err != nil {
		return nil, nil, errors.New("Codex executable not found")
	}
	codex, err = filepath.Abs(codex)
	if err != nil {
		return nil, nil, errors.New("invalid Codex executable path")
	}
	home, err := filepath.Abs(c.Home)
	if err != nil || os.MkdirAll(home, 0o700) != nil {
		return nil, nil, errors.New("Codex sign-in folder is unavailable")
	}
	proxyURL, cleanup, err := codexProxy(ctx, c.Proxy)
	if err != nil {
		return nil, nil, err
	}
	options := []string{
		"-c", `forced_login_method="chatgpt"`, "-c", `cli_auth_credentials_store="file"`,
		"-c", `approval_policy="never"`, "-c", `web_search="disabled"`,
		"-c", "features.shell_tool=false", "-c", "features.apps=false",
		"-c", "features.hooks=false", "-c", "features.skip_host_skill_discovery=true",
		"-c", "features.skill_mcp_dependency_install=false", "-c", "analytics.enabled=false",
	}
	cmd := exec.CommandContext(ctx, codex, append(options, args...)...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = []string{"CODEX_HOME=" + home, "HTTPS_PROXY=" + proxyURL, "HTTP_PROXY=" + proxyURL, "ALL_PROXY=" + proxyURL}
	for _, key := range []string{"PATH", "HOME", "TERM", "TMPDIR", "LANG", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	return cmd, cleanup, nil
}
