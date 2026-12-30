package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/openfmr/openfmr-apps/kit/release"
	"github.com/openfmr/openfmr-apps/kit/setups"
)

// Release is one version of OpenFMR that clinics may have.
type Release struct {
	Version string
	// Check says what this version doesn't accept in a setup. It is empty if a clinic with this
	// version can use it.
	Check func(ctx context.Context, kind string, setup json.RawMessage) ([]string, error)
}

// Releases are this version, and the clinic programs in a folder. Each is named by its version, such
// as "0.1.0", and is asked itself, so a claim is tested with what clinics really run.
func Releases(folder string) ([]Release, error) {
	list := []Release{{release.Version, func(_ context.Context, kind string, setup json.RawMessage) ([]string, error) {
		_, wrong := setups.Share(kind, setup)
		names := []string{}
		for _, f := range wrong {
			names = append(names, f.Name)
		}
		return names, nil
	}}}
	if folder != "" {
		files, err := os.ReadDir(folder)
		if err != nil {
			return nil, errors.New("the folder with the earlier versions can't be read")
		}
		for _, f := range files {
			if release.Valid(f.Name()) && f.Name() != release.Version {
				program, err := filepath.Abs(filepath.Join(folder, f.Name()))
				if err != nil {
					return nil, err
				}
				list = append(list, Release{f.Name(), asks(program)})
			}
		}
	}
	slices.SortFunc(list, func(a, b Release) int { return release.Compare(a.Version, b.Version) })
	return list, nil
}

// asks runs "clinic check KIND" with a setup. That needs no engine, and gets none of our settings.
func asks(program string) func(context.Context, string, json.RawMessage) ([]string, error) {
	return func(ctx context.Context, kind string, setup json.RawMessage) ([]string, error) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		run := exec.CommandContext(ctx, program, "check", kind)
		run.Env, run.Stdin = []string{}, bytes.NewReader(setup)
		out, err := run.Output()
		if err != nil {
			return nil, errors.New("an earlier version could not be asked")
		}
		var answer struct{ Wrong []string }
		if json.Unmarshal(out, &answer) != nil || answer.Wrong == nil {
			return nil, errors.New("an earlier version answered with something else")
		}
		return answer.Wrong, nil
	}
}

// Tested says how a setup did with one version of OpenFMR.
type Tested struct {
	Version string   `json:"version"`
	Wrong   []string `json:"wrong"`
}

// test tries a setup with every version from one to another. ok is false if one of them can't use it,
// or if there are no such versions.
func (s *Shop) test(ctx context.Context, kind string, setup json.RawMessage, from, to string) (results []Tested, ok bool, err error) {
	known := func(v string) bool {
		return slices.ContainsFunc(s.Releases, func(r Release) bool { return r.Version == v })
	}
	if !known(from) || !known(to) || release.Compare(from, to) > 0 {
		return []Tested{}, false, nil
	}
	ok = true
	for _, r := range s.Releases {
		if !release.Within(r.Version, from, to) {
			continue
		}
		wrong, err := r.Check(ctx, kind, setup)
		if err != nil {
			return nil, false, err
		}
		results = append(results, Tested{r.Version, wrong})
		ok = ok && len(wrong) == 0
	}
	return results, ok, nil
}

func (s *Shop) versionsOffered() []string {
	list := []string{}
	for _, r := range s.Releases {
		list = append(list, r.Version)
	}
	return list
}
