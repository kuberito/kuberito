package cli

import "context"

func contextTODO() context.Context { return context.Background() }

func unstructuredString(obj map[string]any, keys ...string) (string, bool, error) {
	cur := any(obj)
	for _, k := range keys {
		m, ok := cur.(map[string]any)
		if !ok {
			return "", false, nil
		}
		cur = m[k]
	}
	s, ok := cur.(string)
	return s, ok, nil
}
