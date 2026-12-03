package unifi

import "regexp"

var legacyObjectIDPattern = regexp.MustCompile(`^[0-9a-f]{24}$`)

// isLegacyObjectID reports whether id is a 24-hex ObjectID, the form every
// ID had before UniFi Network 11 re-keyed objects to UUIDs.
func isLegacyObjectID(id string) bool {
	return legacyObjectIDPattern.MatchString(id)
}

// adoptMigrated finds the object a stored ID named before Network 11 re-keyed
// it. Network 11 serves the v2 collections only under the new UUIDs, so a
// Read that looks the old ID up finds nothing and would drop an object that
// still exists, and the next apply creates a duplicate (#716, #742).
//
// It lists the candidates only when storedID is an ObjectID, and returns the
// one with a UUID that is the same object by its natural key; nil when there
// is none, or more than one, or storedID is still in the list. On controllers
// before Network 11 every ID is an ObjectID, so nothing is adopted there.
//
// sameObject takes the matchers from the most to the least specific. The
// first one that matches exactly one candidate wins, so a resource whose
// natural key alone can be shared (round-robin DNS records) passes a
// stricter matcher first and still adopts when only the key is left.
func adoptMigrated[T any](
	storedID string,
	list func() ([]T, error),
	id func(T) string,
	sameObject ...func(T) bool,
) (*T, error) {
	if !isLegacyObjectID(storedID) {
		return nil, nil
	}
	candidates, err := list()
	if err != nil {
		return nil, err
	}
	var migrated []int
	for i, c := range candidates {
		if id(c) == storedID {
			return nil, nil
		}
		if !isLegacyObjectID(id(c)) {
			migrated = append(migrated, i)
		}
	}
	for _, same := range sameObject {
		var adopted *T
		matches := 0
		for _, i := range migrated {
			if same(candidates[i]) {
				matches++
				adopted = &candidates[i]
			}
		}
		if matches == 1 {
			return adopted, nil
		}
	}
	return nil, nil
}
