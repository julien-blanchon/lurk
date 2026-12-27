package cmd

import (
	"errors"
	"fmt"
	"testing"

	"github.com/julien-blanchon/lurk/internal/discord"
	"github.com/julien-blanchon/lurk/internal/token"
)

func TestClassify(t *testing.T) {
	ran := func(err error) error { return runError{err} }
	for name, tc := range map[string]struct {
		err  error
		code int
	}{
		"cobra error":   {errors.New(`unknown command "post"`), exitUsage},
		"bad flag":      {ran(usagef("bad")), exitUsage},
		"no token":      {ran(token.ErrNotSignedIn), exitAuth},
		"unauthorized":  {ran(&discord.APIError{Status: 401}), exitAuth},
		"no access":     {ran(&discord.APIError{Status: 403}), exitNotFound},
		"ambiguous":     {ran(&discord.NotFoundError{Kind: "server", Ref: "a"}), exitNotFound},
		"rate limited":  {ran(fmt.Errorf("%w (asked to wait 1m)", discord.ErrRateLimited)), exitRateLimited},
		"server error":  {ran(&discord.APIError{Status: 500}), exitError},
		"network error": {ran(errors.New("dial tcp")), exitError},
	} {
		if _, code := classify(tc.err); code != tc.code {
			t.Errorf("%s: exit code %d, want %d", name, code, tc.code)
		}
	}
}
