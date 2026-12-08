package axconfig

import (
	"fmt"
	"slices"
	"strings"
)

// provider_alias.go holds providers.<id>.aliases: shorter names a provider
// answers to in a model reference ("<alias>/<model>"). Only ResolveModel turns
// an alias into the canonical provider id; everything else (refs, trace,
// sessions, the model lists) keeps the official id, so no other reader has to
// know about aliases.

// normalizeAliasList reads providers.<id>.aliases. Unlike compat the value may
// be written as a YAML list ([cmdc, cc]) or as a comma separated string
// (cmdc,cc); items are trimmed, empty ones dropped and duplicates removed.
func normalizeAliasList(raw any) []string {
	var items []string
	switch value := raw.(type) {
	case string:
		items = strings.Split(value, ",")
	default:
		items = normalizeStringList(raw)
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

// providerByAlias returns the id of the provider declaring alias, or "" when no
// provider does. Both sides are compared trimmed; ids and aliases are otherwise
// case sensitive, like provider ids in a reference.
func providerByAlias(alias string, providers map[string]ProviderConfig) string {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return ""
	}
	for id, provider := range providers {
		if slices.Contains(provider.Aliases, alias) {
			return id
		}
	}
	return ""
}

// validateProviderAliases rejects an alias that is ambiguous or misleading,
// naming both sides: an alias equal to a provider id would make one of the two
// unreachable, one alias on two providers would resolve to whichever the map
// iteration reached first, and an alias with a "/" could never be written as a
// reference prefix (it would split at the wrong place). Blank aliases are
// refused too, although normalizeAliasList drops them already.
func validateProviderAliases(providers map[string]ProviderConfig) error {
	ids := make([]string, 0, len(providers))
	for id := range providers {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	owner := make(map[string]string, len(providers)) // alias -> provider id
	for _, id := range ids {
		for _, alias := range providers[id].Aliases {
			alias = strings.TrimSpace(alias)
			switch {
			case alias == "":
				return fmt.Errorf("providers.%s.aliases: alias is empty", id)
			case strings.Contains(alias, "/"):
				return fmt.Errorf("providers.%s.aliases: alias %q must not contain \"/\" (a reference splits at the first \"/\")", id, alias)
			}
			if _, isProviderID := providers[alias]; isProviderID {
				return fmt.Errorf("providers.%s.aliases: alias %q is already the id of provider %q", id, alias, alias)
			}
			if other, taken := owner[alias]; taken {
				return fmt.Errorf("providers.%s.aliases: alias %q is already an alias of provider %q", id, alias, other)
			}
			owner[alias] = id
		}
	}
	return nil
}
