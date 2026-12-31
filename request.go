package stashbox

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
)

// allPageSize is the page size of the All… iterators.
const allPageSize = 100

// result runs a request and decodes data[name] into T.
func result[T any](ctx context.Context, c *Client, what, query string, vars map[string]any, name string) (T, error) {
	data, err := c.Execute(ctx, query, vars)
	return decodeResult[T](data, err, what, name)
}

func decodeResult[T any](data json.RawMessage, err error, what, name string) (T, error) {
	var zero, v T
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
		return nil, false, refuse("%s: blank %s", root, arg)
	}
	v, err := result[*T](ctx, c, root, `query($v: `+argType+`!) { `+root+`(`+arg+`: $v) {`+selection+`} }`,
		map[string]any{"v": value}, root)
	if err != nil || v == nil {
		return nil, false, err
	}
	return v, true, nil
}

// findMany fetches root(id: $v) { selection } for each id, sceneBatch to a
// request.
func findMany[T any](ctx context.Context, c *Client, what, root, selection string, ids []string) (map[string]T, error) {
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return nil, refuse("finding %s: blank id", what)
		}
	}
	out := map[string]T{}
	for chunk := range slices.Chunk(ids, sceneBatch) {
		var args, body strings.Builder
		vars := map[string]any{}
		for i, id := range chunk {
			n := strconv.Itoa(i)
			args.WriteString(" $i" + n + ": ID!")
			body.WriteString(" s" + n + ": " + root + "(id: $i" + n + ") {" + selection + "}")
			vars["i"+n] = id
		}
		data, err := c.Execute(ctx, "query("+args.String()+") {"+body.String()+" }", vars)
		if err != nil {
			return nil, fmt.Errorf("finding %s: %w", what, err)
		}
		var found map[string]*T
		if err := json.Unmarshal(data, &found); err != nil {
			return nil, fmt.Errorf("finding %s: decoding: %w", what, err)
		}
		for i, id := range chunk {
			v, ok := found["s"+strconv.Itoa(i)]
			if !ok {
				return nil, fmt.Errorf("finding %s: the response leaves out %s", what, id)
			}
			if v != nil {
				out[id] = *v
			}
		}
	}
	return out, nil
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

// mutate runs root(input: $input) { selection }.
func mutate[T any](ctx context.Context, c *Client, root, inputType, selection string, input any) (T, error) {
	return result[T](ctx, c, root, `mutation($input: `+inputType+`!) { `+root+`(input: $input) {`+selection+`} }`,
		map[string]any{"input": input}, root)
}

// mutateRecord is mutate for a record the server may answer null for.
func mutateRecord[T any](ctx context.Context, c *Client, root, inputType, selection string, input any) (*T, error) {
	v, err := mutate[*T](ctx, c, root, inputType, selection, input)
	if err == nil && v == nil {
		return nil, fmt.Errorf("stashbox: %s: the server returned no record", root)
	}
	return v, err
}

// do runs a mutation that answers a Boolean. args is its parameter list, such
// as "id: ID!", and vars holds each by name.
func do(ctx context.Context, c *Client, root, args string, vars map[string]any) error {
	var params, pass []string
	for arg := range strings.SplitSeq(args, ", ") {
		name, _, _ := strings.Cut(arg, ":")
		params = append(params, "$"+arg)
		pass = append(pass, name+": $"+name)
	}
	ok, err := result[bool](ctx, c, root,
		`mutation(`+strings.Join(params, ", ")+`) { `+root+`(`+strings.Join(pass, ", ")+`) }`, vars, root)
	if err == nil && !ok {
		return fmt.Errorf("stashbox: %s: the server answered false", root)
	}
	return err
}

// doInput is do for a mutation taking one input object.
func doInput(ctx context.Context, c *Client, root, inputType string, input any) error {
	return do(ctx, c, root, "input: "+inputType+"!", map[string]any{"input": input})
}

// notBlank reports the first blank value of name, value pairs.
func notBlank(what string, pairs ...string) error {
	for i := 0; i < len(pairs); i += 2 {
		if strings.TrimSpace(pairs[i+1]) == "" {
			return refuse("%s: blank %s", what, pairs[i])
		}
	}
	return nil
}

func decodeList[T any](what, list string, r map[string]json.RawMessage) ([]T, int, error) {
	var count int
	var items []T
	if r["count"] == nil || r[list] == nil || string(r[list]) == "null" {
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
// (records added meanwhile shift the pages). Neither a short page nor the count
// is enough to stop at: some servers cap the page, others count only the page.
func all[T any](id func(T) string, find func(page, perPage int) ([]T, int, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		seen, fetched := map[string]bool{}, 0
		for page := 1; ; page++ {
			items, count, err := find(page, allPageSize)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			fresh := false
			for _, item := range items {
				if k := id(item); k != "" {
					if seen[k] {
						continue
					}
					seen[k] = true
				}
				fresh = true
				if !yield(item, nil) {
					return
				}
			}
			fetched += len(items)
			if len(items) == 0 || len(items) < allPageSize && fetched >= count {
				return
			}
			if !fresh && len(items) >= allPageSize {
				var zero T
				yield(zero, fmt.Errorf("stashbox: page %d only repeats earlier ones; the server seems to ignore the page", page))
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

// searchList runs root(term, limit), which answers a bare list.
func searchList[T any](ctx context.Context, c *Client, root, selection, term string, limit int) ([]T, error) {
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
