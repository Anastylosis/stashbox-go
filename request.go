package stashbox

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"strings"
)

// allPageSize is the page size of the All… iterators.
const allPageSize = 100

// result runs a request and decodes data[name] into T.
func result[T any](ctx context.Context, c *Client, what, query string, vars map[string]any, name string) (T, error) {
	var zero, v T
	data, err := c.Execute(ctx, query, vars)
	if err != nil {
		return zero, fmt.Errorf("%s: %w", what, err)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		return zero, fmt.Errorf("%s: decoding: %w", what, err)
	}
	raw, ok := out[name]
	if !ok {
		return zero, fmt.Errorf("%s: the response has no %s", what, name)
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return zero, fmt.Errorf("%s: decoding: %w", what, err)
	}
	return v, nil
}

// findOne fetches root(<arg>: $v) { selection }; found is false on null.
func findOne[T any](ctx context.Context, c *Client, root, arg, argType, selection string, value any) (*T, bool, error) {
	if s, ok := value.(string); ok && strings.TrimSpace(s) == "" {
		return nil, false, fmt.Errorf("stashbox: %s: blank %s", root, arg)
	}
	v, err := result[*T](ctx, c, root, `query($v: `+argType+`!) { `+root+`(`+arg+`: $v) {`+selection+`} }`,
		map[string]any{"v": value}, root)
	if err != nil || v == nil {
		return nil, false, err
	}
	return v, true, nil
}

// findPage runs root(input: $input) { count <list> }.
func findPage[T any](ctx context.Context, c *Client, root, list, inputType, selection string, input map[string]any, page, perPage int) ([]T, int, error) {
	input["page"] = max(page, 1)
	if perPage > 0 {
		input["per_page"] = perPage
	}
	r, err := result[map[string]json.RawMessage](ctx, c, root,
		`query($input: `+inputType+`!) { `+root+`(input: $input) { count `+list+` {`+selection+`} } }`,
		map[string]any{"input": input}, root)
	if err != nil {
		return nil, 0, err
	}
	return decodeList[T](root, list, r)
}

func decodeList[T any](what, list string, r map[string]json.RawMessage) ([]T, int, error) {
	var count int
	var items []T
	if r["count"] == nil || r[list] == nil {
		return nil, 0, fmt.Errorf("%s: the response has no count or no %s", what, list)
	}
	if err := json.Unmarshal(r["count"], &count); err != nil {
		return nil, 0, fmt.Errorf("%s: decoding count: %w", what, err)
	}
	if err := json.Unmarshal(r[list], &items); err != nil {
		return nil, 0, fmt.Errorf("%s: decoding %s: %w", what, list, err)
	}
	return items, count, nil
}

// all walks find page by page to the end, skipping ids already seen
// (records added meanwhile shift the pages).
func all[T any](id func(T) string, find func(page, perPage int) ([]T, int, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		seen := map[string]bool{}
		for page := 1; ; page++ {
			items, total, err := find(page, allPageSize)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, item := range items {
				if k := id(item); k != "" {
					if seen[k] {
						continue
					}
					seen[k] = true
				}
				if !yield(item, nil) {
					return
				}
			}
			if len(items) == 0 || page*allPageSize >= total {
				return
			}
		}
	}
}

// list runs a query without arguments that answers { <field> [...] }.
func list[T any](ctx context.Context, c *Client, root, field, selection string) ([]T, error) {
	r, err := result[map[string]json.RawMessage](ctx, c, root, `{ `+root+` { count `+field+` {`+selection+`} } }`, nil, root)
	if err != nil {
		return nil, err
	}
	items, _, err := decodeList[T](root, field, r)
	return items, err
}

// search runs root(term, limit), which answers a bare list.
func search[T any](ctx context.Context, c *Client, root, selection, term string, limit int) ([]T, error) {
	if strings.TrimSpace(term) == "" {
		return nil, errBlankTerm
	}
	vars := map[string]any{"term": strings.TrimSpace(term)}
	if limit > 0 {
		vars["limit"] = limit
	}
	return result[[]T](ctx, c, root,
		`query($term: String!, $limit: Int) { `+root+`(term: $term, limit: $limit) {`+selection+`} }`, vars, root)
}
