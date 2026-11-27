// SPDX-FileCopyrightText: Copyright (c) 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package jsonpointer

import (
	"testing"

	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

func nestedArrayDoc() map[string]any {
	return map[string]any{"arr": []any{map[string]any{"x": 0}, map[string]any{"x": 1}}}
}

func TestArrayIndex_RejectsNonCanonical(t *testing.T) {
	t.Parallel()

	for _, token := range []string{"00", "01", "001", "+0", "+1", "-0", "-1"} {
		t.Run(token, func(t *testing.T) {
			p, err := New("/" + token)
			require.NoError(t, err)
			nested, err := New("/arr/" + token + "/x")
			require.NoError(t, err)

			t.Run("Get", func(t *testing.T) {
				_, _, err := p.Get([]any{"zero", "one"})
				require.ErrorIs(t, err, ErrPointer)

				_, _, err = nested.Get(nestedArrayDoc())
				require.ErrorIs(t, err, ErrPointer)

				_, _, err = GetForToken([]any{"zero", "one"}, token)
				require.ErrorIs(t, err, ErrPointer)
			})

			t.Run("Set", func(t *testing.T) {
				doc := []any{"zero", "one"}
				_, err := p.Set(doc, "changed")
				require.ErrorIs(t, err, ErrPointer)

				_, err = SetForToken(doc, token, "changed")
				require.ErrorIs(t, err, ErrPointer)
				assert.Equal(t, []any{"zero", "one"}, doc)

				nestedDoc := nestedArrayDoc()
				_, err = nested.Set(nestedDoc, 42)
				require.ErrorIs(t, err, ErrPointer)
				assert.Equal(t, nestedArrayDoc(), nestedDoc)
			})

			t.Run("Offset", func(t *testing.T) {
				_, err := p.Offset(`["zero","one"]`)
				require.ErrorIs(t, err, ErrPointer)
			})

			t.Run("object key with the same name", func(t *testing.T) {
				doc := map[string]any{token: "value"}
				v, _, err := p.Get(doc)
				require.NoError(t, err)
				assert.Equal(t, "value", v)

				_, err = p.Set(doc, "changed")
				require.NoError(t, err)
				assert.Equal(t, "changed", doc[token])

				_, err = p.Offset(`{"` + token + `":"value"}`)
				require.NoError(t, err)
			})
		})
	}
}

func TestArrayIndex_Canonical(t *testing.T) {
	t.Parallel()

	const jsonDoc = `[0,1,2,3,4,5,6,7,8,9,10]`
	for _, tc := range []struct {
		token  string
		index  int
		offset int64
	}{
		{token: "0", index: 0, offset: 1},
		{token: "1", index: 1, offset: 3},
		{token: "10", index: 10, offset: 21},
	} {
		t.Run(tc.token, func(t *testing.T) {
			p, err := New("/" + tc.token)
			require.NoError(t, err)

			doc := make([]any, 11)
			for i := range doc {
				doc[i] = i
			}

			v, _, err := p.Get(doc)
			require.NoError(t, err)
			assert.Equal(t, tc.index, v)

			_, err = p.Set(doc, "changed")
			require.NoError(t, err)
			assert.Equal(t, "changed", doc[tc.index])

			offset, err := p.Offset(jsonDoc)
			require.NoError(t, err)
			assert.EqualT(t, tc.offset, offset)
		})
	}

	t.Run("terminal dash still appends on Set", func(t *testing.T) {
		p, err := New("/-")
		require.NoError(t, err)

		doc := []any{"zero"}
		_, err = p.Set(&doc, "one")
		require.NoError(t, err)
		assert.Equal(t, []any{"zero", "one"}, doc)
	})
}
