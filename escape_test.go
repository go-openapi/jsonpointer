// SPDX-FileCopyrightText: Copyright (c) 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package jsonpointer

import (
	"errors"
	"testing"

	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// RFC 6901 section 3: a reference token may only contain "~" as part of the
// escape sequences "~0" (for "~") and "~1" (for "/"). Any other use of "~"
// makes the pointer invalid, rather than addressing a key that literally
// contains the sequence.
func TestNewRejectsInvalidEscape(t *testing.T) {
	t.Parallel()

	for _, in := range []string{`/~2`, `/a~`, `/~`, `/a~x`, `/foo/~2bar`} {
		t.Run(in, func(t *testing.T) {
			t.Parallel()

			_, err := New(in)
			require.Error(t, err)
			assert.TrueT(t, errors.Is(err, ErrPointer))
		})
	}
}

func TestNewAcceptsValidEscapes(t *testing.T) {
	t.Parallel()

	doc := map[string]any{
		"~":   "tilde",
		"/":   "slash",
		"~1":  "tilde-one",
		"~2":  "tilde-two",
		"a~b": "a-tilde-b",
	}

	for in, want := range map[string]string{
		`/~0`:   "tilde",
		`/~1`:   "slash",
		`/~01`:  "tilde-one",
		`/~02`:  "tilde-two",
		`/a~0b`: "a-tilde-b",
	} {
		t.Run(in, func(t *testing.T) {
			t.Parallel()

			p, err := New(in)
			require.NoError(t, err)

			got, _, err := p.Get(doc)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}
