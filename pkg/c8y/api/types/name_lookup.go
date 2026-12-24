package types

// NameLookup says what a "name:" or "query:" reference of the inventory does
// when it matches more than one object. It is set for a client with
// api.ClientOptions.NameLookup and for one call with api.WithNameLookup.
type NameLookup int

const (
	// NameLookupStrict fails with an ambiguity error (api.IsAmbiguous) when a
	// reference matches more than one object. It is the zero value, so it is the
	// default. The lookup asks for two items in the one request it always sends.
	NameLookupStrict NameLookup = iota

	// NameLookupFirstMatch takes the first match the platform returns, which is
	// the oldest object for a name. The lookup asks for one item. It is for names
	// only: a "query:" which matches more than one object is always an error.
	NameLookupFirstMatch
)
