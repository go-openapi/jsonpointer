// SPDX-FileCopyrightText: Copyright (c) 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package jsonpointer

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/go-openapi/jsonpointer/jsonname"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

type FieldIndexInner struct {
	A int `json:"a"`
}

type FieldIndexBase struct {
	X  int             `json:"x"`
	In FieldIndexInner `json:"in"`
}

// fieldIndexShadow declares the same go names as FieldIndexBase, under other json names.
type fieldIndexShadow struct {
	FieldIndexBase

	X  int             `json:"outerX"`
	In FieldIndexInner `json:"outerIn"`
}

func newFieldIndexShadow() *fieldIndexShadow {
	return &fieldIndexShadow{
		FieldIndexBase: FieldIndexBase{X: 1, In: FieldIndexInner{A: 2}},
		X:              3,
		In:             FieldIndexInner{A: 4},
	}
}

// FieldIndexSibling declares X at the same depth as FieldIndexBase, when both are embedded.
type FieldIndexSibling struct {
	X int `json:"siblingX"`
}

type fieldIndexSiblings struct {
	FieldIndexBase
	FieldIndexSibling
}

type (
	FieldIndexLeft  struct{ FieldIndexNested }
	FieldIndexRight struct{ FieldIndexNested }

	// FieldIndexNested is embedded twice in fieldIndexNestedDiamond: encoding/json keeps the fields promoted by
	// FieldIndexSibling and marshals them from FieldIndexLeft.
	FieldIndexNested struct{ FieldIndexSibling }

	fieldIndexNestedDiamond struct {
		FieldIndexLeft
		FieldIndexRight //nolint:govet // structtag: the duplicate json name is deliberate
	}
)

func TestFieldIndex(t *testing.T) {
	for name, provider := range map[string]NameProvider{
		"NameProvider":   jsonname.NewNameProvider(),
		"GoNameProvider": jsonname.NewGoNameProvider(),
	} {
		t.Run(name, func(t *testing.T) {
			t.Run("with a go name shadowed by the outer struct", func(t *testing.T) {
				for _, pointer := range []string{"/x", "/outerX", "/in/a", "/outerIn/a"} {
					assertAgreesWithJSON(t, newFieldIndexShadow(), pointer, provider)
				}
			})

			t.Run("with a go name declared twice at the same depth", func(t *testing.T) {
				for _, pointer := range []string{"/x", "/siblingX"} {
					doc := &fieldIndexSiblings{
						FieldIndexBase:    FieldIndexBase{X: 1, In: FieldIndexInner{A: 2}},
						FieldIndexSibling: FieldIndexSibling{X: 3},
					}
					assertAgreesWithJSON(t, doc, pointer, provider)
				}
			})
		})
	}

	t.Run("with a nested diamond", func(t *testing.T) {
		doc := &fieldIndexNestedDiamond{}
		doc.FieldIndexLeft.X = 1
		doc.FieldIndexRight.X = 2

		assertAgreesWithJSON(t, doc, "/siblingX", jsonname.NewGoNameProvider())
	})
}

// assertAgreesWithJSON checks that Get returns the value marshaled by encoding/json at this pointer, and that Set
// changes this value and nothing else.
func assertAgreesWithJSON(t *testing.T, doc any, pointer string, provider NameProvider) {
	t.Helper()

	const newValue = 99
	p, err := New(pointer)
	require.NoError(t, err)

	asJSON := toJSONDocument(t, doc)
	expected, _, err := p.Get(asJSON)
	require.NoError(t, err)

	value, _, err := p.Get(doc, WithNameProvider(provider))
	require.NoError(t, err, "pointer %s", pointer)
	assert.EqualValues(t, expected, value, "pointer %s", pointer)

	_, err = p.Set(doc, newValue, WithNameProvider(provider))
	require.NoError(t, err, "pointer %s", pointer)
	_, err = p.Set(asJSON, float64(newValue))
	require.NoError(t, err)
	assert.Equal(t, asJSON, toJSONDocument(t, doc), "pointer %s", pointer)
}

func toJSONDocument(t *testing.T, doc any) map[string]any {
	t.Helper()

	buf, err := json.Marshal(doc)
	require.NoError(t, err)

	var asJSON map[string]any
	require.NoError(t, json.Unmarshal(buf, &asJSON))

	return asJSON
}

// overridingProvider inherits GetFieldIndexForType and overrides GetGoNameForType only.
type overridingProvider struct {
	*jsonname.GoNameProvider

	goNames map[string]string
}

func (p overridingProvider) GetGoNameForType(_ reflect.Type, name string) (string, bool) {
	nm, ok := p.goNames[name]

	return nm, ok
}

// fixedIndexProvider returns the same index path for every name.
type fixedIndexProvider struct {
	NameProvider

	index []int
}

func (p fixedIndexProvider) GetFieldIndexForType(_ reflect.Type, _ string) ([]int, bool) {
	return p.index, true
}

func TestCustomFieldIndexProvider(t *testing.T) {
	type document struct {
		FieldIndexBase

		Y int `json:"y"`
	}
	doc := document{FieldIndexBase: FieldIndexBase{X: 1, In: FieldIndexInner{A: 2}}, Y: 3}

	t.Run("should apply an overridden GetGoNameForType", func(t *testing.T) {
		provider := overridingProvider{
			GoNameProvider: jsonname.NewGoNameProvider(),
			goNames:        map[string]string{"x": "Y", "alias": "X"},
		}

		value, _, err := GetForToken(doc, "x", WithNameProvider(provider))
		require.NoError(t, err)
		assert.Equal(t, 3, value)

		value, _, err = GetForToken(doc, "alias", WithNameProvider(provider))
		require.NoError(t, err)
		assert.Equal(t, 1, value)

		_, _, err = GetForToken(doc, "y", WithNameProvider(provider))
		require.ErrorIs(t, err, ErrPointer)
	})

	t.Run("should fall back to the go name on an invalid index path", func(t *testing.T) {
		for _, index := range [][]int{nil, {-1}, {2}, {0, 5}, {1, 0}, {0, 0, 0}} {
			provider := fixedIndexProvider{NameProvider: jsonname.NewNameProvider(), index: index}

			value, _, err := GetForToken(doc, "x", WithNameProvider(provider))
			require.NoError(t, err, "index %v", index)
			assert.Equal(t, 1, value, "index %v", index)
		}
	})
}

func BenchmarkGetStructField(b *testing.B) {
	doc := newFieldIndexShadow()

	for name, provider := range map[string]NameProvider{
		"NameProvider":   jsonname.NewNameProvider(),
		"GoNameProvider": jsonname.NewGoNameProvider(),
	} {
		for _, token := range []string{"x", "outerX"} {
			b.Run(name+"/"+token, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, _, err := GetForToken(doc, token, WithNameProvider(provider)); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
