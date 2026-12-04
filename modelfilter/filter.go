package modelfilter

import (
	"maps"
	"slices"
)

// Method narrows a query with the value of one input key.
type Method[Q any] func(q Q, value any) Q

// InputMethod is a [Method] that also gets the whole input, for a filter that
// depends on a second value ($this->input('other') in the PHP package).
type InputMethod[Q any] func(q Q, value any, input *Input) Q

// Setup runs before any input method (setup() of the PHP package). It gets the
// input, so it can add values with [Input.Set] and [Input.Merge] (push()),
// which then run their methods and relation filters.
type Setup[Q any] func(q Q, input *Input) Q

// Applied is the result of [Filter.Handle].
type Applied[Q any] struct {
	// Query is the filtered query.
	Query Q
	// Input is the input that was used: the input without the values the
	// filter treats as empty. Paginators append it to their page links
	// ($this->filtered in the PHP package). Values a Setup pushed are not part
	// of it.
	Input *Input
}

// Filter maps the keys of an [Input] to methods that narrow a query Q. It is the
// counterpart of EloquentFilter\ModelFilter. Q is the query type, normally a
// *model.Builder (see the laravelgo/modelfilter module), but any type works.
//
// A method is registered under the name an input key maps to
// ([Filter.FilterMethod]): by default a trailing _id is dropped (company_id is
// "company") and the key is camel cased (first_name is "firstName").
// [Filter.DropIDSuffix] and [Filter.ConvertToCamelCasedMethods] change that,
// and a blacklist switches single methods off.
//
// The configuration methods change the filter and return it, so they chain.
// Configure a filter before sharing it: Handle only reads it and may run on
// many goroutines at once.
type Filter[Q any] struct {
	methods          map[string]InputMethod[Q]
	setup            Setup[Q]
	relations        []*Relation[Q]
	blacklist        []string
	allowEmpty       bool
	dropID           bool
	camelCased       bool
	relationsEnabled bool
	include          func(key string, value any) bool
}

// New returns a filter with no methods: _id dropped, camel cased method names,
// empty input removed and relations enabled.
func New[Q any]() *Filter[Q] {
	return &Filter[Q]{
		methods:          map[string]InputMethod[Q]{},
		dropID:           true,
		camelCased:       true,
		relationsEnabled: true,
	}
}

// Clone returns a copy that can be configured independently.
func (f *Filter[Q]) Clone() *Filter[Q] {
	c := *f
	c.methods = maps.Clone(f.methods)
	c.relations = slices.Clone(f.relations)
	c.blacklist = slices.Clone(f.blacklist)
	return &c
}

// Method registers the method for an input key. name is the method name the
// key maps to, see [Filter.FilterMethod]. Registering a name again replaces
// the earlier method.
func (f *Filter[Q]) Method(name string, method Method[Q]) *Filter[Q] {
	return f.MethodWithInput(name, func(q Q, value any, _ *Input) Q { return method(q, value) })
}

// MethodWithInput registers a method that also gets the whole input.
func (f *Filter[Q]) MethodWithInput(name string, method InputMethod[Q]) *Filter[Q] {
	f.methods[name] = method
	return f
}

// Setup sets the function that runs before any input method, see [Setup].
func (f *Filter[Q]) Setup(setup Setup[Q]) *Filter[Q] {
	f.setup = setup
	return f
}

// Relation adds a relation filter, see [Relation]. A relation with the same
// name is replaced.
func (f *Filter[Q]) Relation(relation *Relation[Q]) *Filter[Q] {
	f.relations = slices.DeleteFunc(f.relations, func(r *Relation[Q]) bool { return r.name == relation.name })
	f.relations = append(f.relations, relation)
	return f
}

// BlacklistMethod makes the filter never call these methods, even when their
// input key is present (blacklistMethod).
func (f *Filter[Q]) BlacklistMethod(methods ...string) *Filter[Q] {
	for _, method := range methods {
		if !slices.Contains(f.blacklist, method) {
			f.blacklist = append(f.blacklist, method)
		}
	}
	return f
}

// WhitelistMethod removes a method from the blacklist (whitelistMethod).
func (f *Filter[Q]) WhitelistMethod(method string) *Filter[Q] {
	f.blacklist = slices.DeleteFunc(f.blacklist, func(name string) bool { return name == method })
	return f
}

// MethodIsBlacklisted reports whether the method is blacklisted.
func (f *Filter[Q]) MethodIsBlacklisted(method string) bool {
	return slices.Contains(f.blacklist, method)
}

// MethodIsCallable reports whether the method is registered and not
// blacklisted (methodIsCallable).
func (f *Filter[Q]) MethodIsCallable(method string) bool {
	_, ok := f.methods[method]
	return ok && !f.MethodIsBlacklisted(method)
}

// DropIDSuffix chooses whether "_id" is dropped from the end of input keys when
// looking for methods (default true, dropIdSuffix).
func (f *Filter[Q]) DropIDSuffix(drop bool) *Filter[Q] {
	f.dropID = drop
	return f
}

// DropsIDSuffix reports whether "_id" is dropped from input keys.
func (f *Filter[Q]) DropsIDSuffix() bool { return f.dropID }

// ConvertToCamelCasedMethods chooses whether input keys are camel cased when
// looking for methods (default true, convertToCamelCasedMethods).
func (f *Filter[Q]) ConvertToCamelCasedMethods(convert bool) *Filter[Q] {
	f.camelCased = convert
	return f
}

// ConvertsToCamelCasedMethods reports whether input keys are camel cased.
func (f *Filter[Q]) ConvertsToCamelCasedMethods() bool { return f.camelCased }

// AllowEmptyFilters makes the filter call methods with empty values too: "",
// nil and empty lists ($allowedEmptyFilters, default false).
func (f *Filter[Q]) AllowEmptyFilters(allow bool) *Filter[Q] {
	f.allowEmpty = allow
	return f
}

// IncludeInput sets the rule that decides per key and value whether it is
// filter input (includeFilterInput). The default is [DefaultInclude].
func (f *Filter[Q]) IncludeInput(include func(key string, value any) bool) *Filter[Q] {
	f.include = include
	return f
}

// EnableRelations makes the filter run its relation filters (the default).
func (f *Filter[Q]) EnableRelations() *Filter[Q] {
	f.relationsEnabled = true
	return f
}

// DisableRelations stops the filter running its relation filters. Use it for a
// query whose related table is joined, so no subquery is added
// (disableRelations).
func (f *Filter[Q]) DisableRelations() *Filter[Q] {
	f.relationsEnabled = false
	return f
}

// RelationsEnabled reports whether relation filters run (relationsEnabled).
func (f *Filter[Q]) RelationsEnabled() bool { return f.relationsEnabled }

// FilterMethod returns the method name an input key maps to, with this
// filter's settings (getFilterMethod).
func (f *Filter[Q]) FilterMethod(key string) string {
	return FilterMethodName(key, f.dropID, f.camelCased)
}

// Includes reports whether key and value are input the filter works with
// (includeFilterInput).
func (f *Filter[Q]) Includes(key string, value any) bool {
	if f.include != nil {
		return f.include(key, value)
	}
	return DefaultInclude(value)
}

// RemoveEmptyInput returns the input without the values that are not filter
// input (removeEmptyInput). With [Filter.AllowEmptyFilters] it is a copy of the
// input.
func (f *Filter[Q]) RemoveEmptyInput(input *Input) *Input {
	if f.allowEmpty {
		return input.Clone()
	}
	return input.retain(f.Includes)
}

// Relations returns the relation filters in the order they were added.
func (f *Filter[Q]) Relations() []*Relation[Q] { return slices.Clone(f.relations) }

// RelatedFilterInput returns the input that goes to the filter of a relation:
// the relation's keys that are present and not empty, under their output names
// (getRelatedFilterInput). An unknown relation gives an empty input.
func (f *Filter[Q]) RelatedFilterInput(relation string, input *Input) *Input {
	for _, r := range f.relations {
		if r.name == relation {
			return r.filterInput(input, f.Includes)
		}
	}
	return NewInput()
}

// RelationIsFilterable reports whether the relation has input to filter by or
// local constraints (relationIsFilterable).
func (f *Filter[Q]) RelationIsFilterable(relation string, input *Input) bool {
	return f.RelationUsesFilter(relation, input) || f.RelationIsLocal(relation)
}

// RelationUsesFilter reports whether there is input for the relation's own
// filter (relationUsesFilter).
func (f *Filter[Q]) RelationUsesFilter(relation string, input *Input) bool {
	return f.RelatedFilterInput(relation, input).Len() > 0
}

// RelationIsLocal reports whether the relation has local constraints that
// apply without input (relationIsLocal).
func (f *Filter[Q]) RelationIsLocal(relation string) bool {
	return slices.ContainsFunc(f.relations, func(r *Relation[Q]) bool { return r.name == relation && r.always })
}

// Handle applies the filter to q (handle): empty input is removed, the setup
// runs, every input key with a callable method runs it, then the relation
// filters run. It does not change the input it is given.
func (f *Filter[Q]) Handle(q Q, input *Input) Applied[Q] {
	filtered := f.RemoveEmptyInput(input)
	working := filtered.Clone()
	if f.setup != nil {
		q = f.setup(q, working)
	}
	q = f.FilterInput(q, working)
	if f.relationsEnabled {
		q = f.FilterRelations(q, working)
	}
	return Applied[Q]{Query: q, Input: filtered}
}

// FilterInput runs the input methods only (filterInput).
func (f *Filter[Q]) FilterInput(q Q, input *Input) Q {
	input.Each(func(key string, value any) bool {
		name := f.FilterMethod(key)
		if f.MethodIsBlacklisted(name) {
			return true
		}
		if method, ok := f.methods[name]; ok {
			q = method(q, value, input)
		}
		return true
	})
	return q
}

// FilterRelations runs the relation filters only (filterRelations), whether or
// not relations are enabled.
func (f *Filter[Q]) FilterRelations(q Q, input *Input) Q {
	for _, r := range f.relations {
		related := r.filterInput(input, f.Includes)
		if related.Len() > 0 || r.always {
			q = r.apply(q, related, input)
		}
	}
	return q
}

// Relation is a relation filter of a [Filter]: which input keys belong to a
// related model and what to do with them. It is one $relations entry of the
// PHP package. The laravelgo/modelfilter module builds these for WhereHas
// subqueries; with a plain query type you write the apply function yourself.
type Relation[Q any] struct {
	name   string
	keys   []keyPair
	always bool
	apply  func(q Q, related, input *Input) Q
}

type keyPair struct{ input, name string }

// NewRelation returns a relation named name. apply gets the query, the input
// of this relation (its keys under their output names) and the whole input.
func NewRelation[Q any](name string, apply func(q Q, related, input *Input) Q) *Relation[Q] {
	return &Relation[Q]{name: name, apply: apply}
}

// Key sends the input key inputKey to the related filter as name: the alias
// support of the PHP package (['client_name' => 'name']).
func (r *Relation[Q]) Key(inputKey, name string) *Relation[Q] {
	r.keys = append(r.keys, keyPair{input: inputKey, name: name})
	return r
}

// Keys sends these input keys to the related filter under their own names.
func (r *Relation[Q]) Keys(keys ...string) *Relation[Q] {
	for _, key := range keys {
		r.keys = append(r.keys, keyPair{input: key, name: key})
	}
	return r
}

// Always applies the relation even when none of its keys is in the input,
// because it has local constraints.
func (r *Relation[Q]) Always() *Relation[Q] {
	r.always = true
	return r
}

// Name returns the relation's name.
func (r *Relation[Q]) Name() string { return r.name }

func (r *Relation[Q]) filterInput(input *Input, includes func(key string, value any) bool) *Input {
	out := NewInput()
	for _, pair := range r.keys {
		if value, ok := input.Get(pair.input); ok && includes(pair.input, value) {
			out.Set(pair.name, value)
		}
	}
	return out
}
