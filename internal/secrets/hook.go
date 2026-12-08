package secrets

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/runner"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// Hook hands a tool's declared secrets to its job: file secrets as 0600 files
// in the job's work dir, value secrets as environment variables. Their
// contents are added to the log masks.
type Hook struct {
	Secrets *Service
	Logger  *slog.Logger
}

var _ runner.Hook = (*Hook)(nil)

// Prepare implements runner.Hook.
func (h *Hook) Prepare(ctx context.Context, e *runner.Exec) error {
	specs := e.Tool.Manifest.Secrets
	if len(specs) == 0 {
		return nil
	}
	dir := filepath.Join(e.WorkDir, "secrets")
	for _, spec := range specs {
		meta, val, err := h.Secrets.Value(ctx, spec.Name)
		switch {
		case errors.Is(err, ErrNotFound):
			if spec.Required {
				return fmt.Errorf("secret %q is not set: add it on the Secrets page", spec.Name)
			}
			continue
		case err != nil:
			return fmt.Errorf("secret %q: %w", spec.Name, err)
		}
		if meta.Type != spec.Type {
			return fmt.Errorf("secret %q is stored as %s, but %s expects a %s secret", spec.Name, meta.Type, e.Tool.Slug, spec.Type)
		}
		e.Masks = append(e.Masks, masksFor(meta.Type, val)...)
		envName := tools.EnvName("CT_SECRET_", spec.Name)
		if meta.Type == TypeValue {
			e.Env = append(e.Env, envName+"="+string(val))
		} else {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return err
			}
			path := filepath.Join(dir, spec.Name)
			if err := os.WriteFile(path, val, 0o600); err != nil {
				return fmt.Errorf("write secret %q: %w", spec.Name, err)
			}
			e.Env = append(e.Env, envName+"="+path)
		}
		note := ""
		if meta.ExpiresAt != nil {
			switch meta.Status(time.Now()) {
			case "expired":
				note = fmt.Sprintf(" (%s EXPIRED on %s)", meta.LoginCookie, meta.ExpiresAt.Format("2006-01-02"))
			case "expiring":
				note = fmt.Sprintf(" (%s expires on %s)", meta.LoginCookie, meta.ExpiresAt.Format("2006-01-02"))
			}
		}
		e.Log("using secret %s, updated %s%s", spec.Name, meta.UpdatedAt.Local().Format("2006-01-02 15:04"), note)
		if err := h.Secrets.Touch(ctx, spec.Name, e.Job.ID); err != nil && h.Logger != nil {
			h.Logger.Warn("record secret use", "secret", spec.Name, "err", err)
		}
	}
	return nil
}

// Finish implements runner.Hook: secret files are removed as soon as the job
// ends (the whole work dir goes too, this just doesn't wait for it).
func (h *Hook) Finish(_ context.Context, e *runner.Exec, _ runner.Result) {
	_ = os.RemoveAll(filepath.Join(e.WorkDir, "secrets"))
}
