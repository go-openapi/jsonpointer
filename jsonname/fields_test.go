// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package jsonname

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

type ConflictBase struct {
	X int `json:"x"`
}

type (
	ConflictLeft  struct{ ConflictBase }
	ConflictRight struct{ ConflictBase }
)

func TestNameProviderConflicts(t *testing.T) {
	t.Run("should pick the shallowest field, regardless of the declaration order", func(t *testing.T) {
		type embeddedFirst struct {
			ConflictBase

			Y int `json:"x"`
		}
		type embeddedLast struct {
			Y            int `json:"x"`
			ConflictBase     //nolint:embeddedstructfieldcheck // the declaration order is the point of this test
		}

		for _, subject := range []any{embeddedFirst{}, embeddedLast{}} {
			nm, ok := NewNameProvider().GetGoName(subject, "x")
			assert.TrueT(t, ok)
			assert.EqualT(t, "Y", nm)
		}
	})

	t.Run("should drop the fields of a type embedded twice at the same depth", func(t *testing.T) {
		type diamond struct {
			ConflictLeft
			ConflictRight //nolint:govet // structtag: the duplicate json name is deliberate

			Z int `json:"z"`
		}

		assert.Equal(t, []string{"z"}, NewNameProvider().GetJSONNames(diamond{}))
	})

	t.Run("should pick the explicit json name at equal depth", func(t *testing.T) {
		type document struct {
			A int `json:"B"`          //nolint:tagliatelle // the name must match the go name of the next field
			B int `json:",omitempty"` //nolint:tagliatelle // an empty name is the point of this test
		}

		nm, ok := NewNameProvider().GetGoName(document{}, "B")
		assert.TrueT(t, ok)
		assert.EqualT(t, "A", nm)
	})

	t.Run("GetJSONName should return the shallowest field, then the first one declared", func(t *testing.T) {
		type Sibling struct {
			X int `json:"sibling"`
		}
		type siblings struct {
			ConflictBase
			Sibling
		}
		type shadowed struct {
			ConflictBase

			X int `json:"outer"`
		}

		nm, ok := NewNameProvider().GetJSONName(siblings{}, "X")
		assert.TrueT(t, ok)
		assert.EqualT(t, "x", nm)

		nm, ok = NewNameProvider().GetJSONName(shadowed{}, "X")
		assert.TrueT(t, ok)
		assert.EqualT(t, "outer", nm)
	})
}

// TestProvidersAgreeWithJSON compares both providers with encoding/json on random struct types.
//
// The types embed each other, by value or through a pointer, and few names are available: most types hold conflicts.
func TestProvidersAgreeWithJSON(t *testing.T) {
	const documents = 500

	t.Run("NameProvider, with tagged fields only", func(t *testing.T) {
		// an embedded struct is never tagged: NameProvider ignores this tag and encoding/json does not
		gen := newTypeGenerator([]string{`json:"x"`, `json:"y"`, `json:"X"`, `json:",omitempty"`, `json:"-"`}, []string{""})
		for range documents {
			assertAgreesWithJSON(t, NewNameProvider(), gen.document())
		}
	})

	t.Run("GoNameProvider", func(t *testing.T) {
		gen := newTypeGenerator(
			[]string{"", "", `json:"x"`, `json:"y"`, `json:"X"`, `json:",omitempty"`, `json:"-"`, `json:"-,"`},
			[]string{"", "", "", "", `json:"x"`, `json:"-"`, `json:",omitempty"`},
		)
		for range documents {
			assertAgreesWithJSON(t, NewGoNameProvider(), gen.document())
		}
	})
}

// testedProvider is implemented by both providers.
type testedProvider interface {
	providerIface

	GetJSONNames(subject any) []string
}

func assertAgreesWithJSON(t *testing.T, provider testedProvider, document reflect.Value) {
	t.Helper()

	buf, err := json.Marshal(document.Interface())
	require.NoError(t, err)
	var expected map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(buf, &expected))

	tpe := document.Type()
	names := provider.GetJSONNames(document.Interface())
	require.Len(t, names, len(expected), "json: %s, names: %v, type: %v", buf, names, tpe)

	for name, expectedValue := range expected {
		index, ok := provider.GetFieldIndexForType(tpe, name)
		require.True(t, ok, "expected name %q for type %v", name, tpe)

		value, err := json.Marshal(document.FieldByIndex(index).Interface())
		require.NoError(t, err)
		require.JSONEq(t, string(expectedValue), string(value), "wrong field for name %q in type %v", name, tpe)

		goName, ok := provider.GetGoNameForType(tpe, name)
		require.True(t, ok)
		require.Equal(t, tpe.FieldByIndex(index).Name, goName)
	}
}

// typeGenerator builds random struct types. The seed is fixed, so that a failure is reproducible.
type typeGenerator struct {
	rnd       *rand.Rand
	fieldTags []string
	embedTags []string
	value     int64
}

func newTypeGenerator(fieldTags, embedTags []string) *typeGenerator {
	return &typeGenerator{
		rnd:       rand.New(rand.NewPCG(1, 2)), //nolint:gosec // no need for a secure generator in tests
		fieldTags: fieldTags,
		embedTags: embedTags,
	}
}

// document returns a struct with embedded pointers allocated, and a distinct value in every int field.
func (g *typeGenerator) document() reflect.Value {
	const (
		types        = 5
		embedPercent = 60
		fieldPercent = 45
	)

	built := make([]reflect.Type, 0, types)
	for range types {
		var fields []reflect.StructField
		for i, embedded := range built {
			if g.rnd.IntN(100) >= embedPercent {
				continue
			}
			if g.rnd.IntN(2) == 0 {
				embedded = reflect.PointerTo(embedded)
			}
			fields = append(fields, reflect.StructField{
				Name: fmt.Sprintf("E%d", i), Type: embedded, Anonymous: true, Tag: g.pick(g.embedTags),
			})
		}
		for _, name := range []string{"X", "Y", "Z"} {
			if g.rnd.IntN(100) < fieldPercent {
				fields = append(fields, reflect.StructField{
					Name: name, Type: reflect.TypeFor[int](), Tag: g.pick(g.fieldTags),
				})
			}
		}
		g.rnd.Shuffle(len(fields), func(i, j int) { fields[i], fields[j] = fields[j], fields[i] })
		built = append(built, reflect.StructOf(fields))
	}

	document := reflect.New(built[len(built)-1]).Elem()
	g.fill(document)

	return document
}

func (g *typeGenerator) pick(tags []string) reflect.StructTag {
	return reflect.StructTag(tags[g.rnd.IntN(len(tags))])
}

func (g *typeGenerator) fill(value reflect.Value) {
	for _, field := range value.Fields() {
		if field.Kind() == reflect.Pointer {
			field.Set(reflect.New(field.Type().Elem()))
			field = field.Elem()
		}
		if field.Kind() == reflect.Struct {
			g.fill(field)

			continue
		}
		g.value++
		field.SetInt(g.value)
	}
}
