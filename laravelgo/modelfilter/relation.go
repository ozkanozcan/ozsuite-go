package modelfilter

import (
	core "github.com/ozkanozcan/ozsuite-go/modelfilter"
	"go.laravel.com/model"
)

// RelationSpec says how one relation of a model is filtered: which input keys it
// takes, the filter of the related model and the local constraints. It
// combines $relations, related() and {relation}Setup() of the PHP package.
// R is the related model.
type RelationSpec[R any] struct {
	keys   [][2]string
	filter *Filter[R]
	setup  func(*model.Builder[R]) *model.Builder[R]
	locals []func(*Input) func(*model.Builder[R]) *model.Builder[R]
}

// NewRelationSpec returns a spec with no keys, no related filter and no local
// constraints.
func NewRelationSpec[R any]() *RelationSpec[R] { return &RelationSpec[R]{} }

// Key sends the input key inputKey to the related filter as name (the
// ['client_name' => 'name'] alias form).
func (s *RelationSpec[R]) Key(inputKey, name string) *RelationSpec[R] {
	s.keys = append(s.keys, [2]string{inputKey, name})
	return s
}

// Keys sends these input keys to the related filter under their own names.
func (s *RelationSpec[R]) Keys(keys ...string) *RelationSpec[R] {
	for _, key := range keys {
		s.keys = append(s.keys, [2]string{key, key})
	}
	return s
}

// Filter sets the filter of the related model, which gets the relation's
// input. It may have relation filters of its own.
func (s *RelationSpec[R]) Filter(filter *Filter[R]) *RelationSpec[R] {
	s.filter = filter
	return s
}

// Setup sets clauses that run before the others, whether or not there is input
// ({relation}Setup).
func (s *RelationSpec[R]) Setup(setup func(*model.Builder[R]) *model.Builder[R]) *RelationSpec[R] {
	s.setup = setup
	return s
}

// Related adds a constraint that always applies (related('posts', ...)).
func (s *RelationSpec[R]) Related(clauses func(*model.Builder[R]) *model.Builder[R]) *RelationSpec[R] {
	return s.AddRelated(func(*Input) func(*model.Builder[R]) *model.Builder[R] { return clauses })
}

// AddRelated adds a constraint built from the whole input. Return nil to add
// nothing.
func (s *RelationSpec[R]) AddRelated(local func(*Input) func(*model.Builder[R]) *model.Builder[R]) *RelationSpec[R] {
	s.locals = append(s.locals, local)
	return s
}

// WhereHas adds a relation filter to f: an EXISTS subquery on relation (a dotted
// path such as "posts.comments" works, with R the last model). name identifies
// the relation for the relation queries of the filter. All keys of the spec
// land on the same related row. The subquery is added when one of the spec's
// input keys is present and not empty, or when the spec has a setup or local
// constraints. A relation with the same name is replaced.
func WhereHas[T, R any](f *Filter[T], name, relation string, spec *RelationSpec[R]) *Filter[T] {
	always := spec.setup != nil || len(spec.locals) > 0
	r := core.NewRelation(name, func(q *model.Builder[T], related, input *Input) *model.Builder[T] {
		return q.WhereHas(relation, func(sub *model.Builder[R]) *model.Builder[R] {
			if spec.setup != nil {
				sub = spec.setup(sub)
			}
			for _, local := range spec.locals {
				if clauses := local(input); clauses != nil {
					sub = clauses(sub)
				}
			}
			if related.Len() > 0 && spec.filter != nil {
				sub = spec.filter.Handle(sub, related).Query
			}
			return sub
		})
	})
	for _, pair := range spec.keys {
		r.Key(pair[0], pair[1])
	}
	if always {
		r.Always()
	}
	return f.Relation(r)
}

// Related adds a constraint on a relation that always applies
// (related($relation, $column, $value)): the models must have a related row
// that meets the clauses. A relation with the same name is replaced; use
// [WhereHas] to combine it with input keys.
func Related[T, R any](f *Filter[T], name, relation string, clauses func(*model.Builder[R]) *model.Builder[R]) *Filter[T] {
	return WhereHas(f, name, relation, NewRelationSpec[R]().Related(clauses))
}
