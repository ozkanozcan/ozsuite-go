package lighthouse

import "fmt"

// @interface and @union name the registered TypeResolver (Builder.TypeResolver) that decides the
// object type of a value of the interface or union.
func init() {
	register(&directive{
		name: "interface",
		sdl: `"Use a custom resolver to determine the concrete type of an interface."
directive @interface(resolveType: String!) on INTERFACE`,
	})
	register(&directive{
		name: "union",
		sdl: `"Use a custom function to determine the concrete type of unions."
directive @union(resolveType: String!) on UNION`,
	})
}

// bindTypeResolvers registers the type resolvers that @interface and @union name under their
// abstract type.
func (s *Server) bindTypeResolvers() error {
	for _, def := range s.schema.Types {
		if def.BuiltIn {
			continue
		}
		for _, name := range []string{"interface", "union"} {
			d := def.Directives.ForName(name)
			if d == nil {
				continue
			}
			resolver, _ := dirString(d, "resolveType")
			fn, ok := lookupByName(s.typeResolvers, resolver)
			if !ok {
				return fmt.Errorf("lighthouse: type [%s]: no type resolver [%s] is registered for @%s", def.Name, resolver, name)
			}
			s.typeResolvers[def.Name] = fn
		}
	}
	return nil
}
