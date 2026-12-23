package stashbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mime/multipart"
)

// maxImage is the largest picture stash-box accepts.
const maxImage = 10 << 20

// ImageInput is a picture to add; exactly one of the two is set.
type ImageInput struct {
	// File is a picture file of at most 10 MiB.
	File []byte
	// URL only records an address: the server neither fetches nor checks it, so
	// the size stays unknown. stash-box v0.10.3 holds only one such picture at a
	// time: the next one fails until the first is deleted.
	URL string
}

// CreateImage adds a picture, to use in an edit; it takes the EDIT role. A file
// the server already has keeps its id.
func (c *Client) CreateImage(ctx context.Context, image ImageInput) (*Image, error) {
	in := map[string]any{}
	if image.URL != "" {
		if err := notBlank("imageCreate", "URL", image.URL); err != nil {
			return nil, err
		}
		in["url"] = image.URL
	}
	if (image.URL == "") == (len(image.File) == 0) {
		return nil, errors.New("stashbox: imageCreate: give either File or URL")
	}
	i, err := uploadInput[*Image](ctx, c, "imageCreate", "ImageCreateInput", imageFields, in, "file", image.File)
	if err == nil && i == nil {
		return nil, errors.New("stashbox: imageCreate: the server returned no image")
	}
	return i, err
}

// DeleteImage removes a picture, which takes the MODIFY role.
func (c *Client) DeleteImage(ctx context.Context, id string) error {
	return c.destroy(ctx, "imageDestroy", "ImageDestroyInput", id)
}

// uploadInput is mutate with a file in input.<field>, sent as the GraphQL
// multipart request. Without a file it is mutate.
func uploadInput[T any](ctx context.Context, c *Client, root, inputType, selection string, in map[string]any, field string, file []byte) (T, error) {
	if len(file) == 0 {
		return mutate[T](ctx, c, root, inputType, selection, in)
	}
	var zero T
	if len(file) > maxImage {
		return zero, fmt.Errorf("stashbox: %s: the picture is over %d bytes", root, maxImage)
	}
	in = maps.Clone(in)
	in[field] = nil
	query := `mutation($input: ` + inputType + `!) { ` + root + `(input: $input) {` + selection + `} }`
	ops, err := json.Marshal(graphqlRequest{Query: query, Variables: map[string]any{"input": in}})
	if err != nil {
		return zero, fmt.Errorf("stashbox: %s: %w", root, err)
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part := func(name string, content []byte) {
		if err == nil {
			err = w.WriteField(name, string(content))
		}
	}
	part("operations", ops)
	part("map", []byte(`{"0":["variables.input.`+field+`"]}`))
	if err == nil {
		fw, e := w.CreateFormFile("0", "picture")
		if err = e; err == nil {
			_, err = fw.Write(file)
		}
	}
	if err = errors.Join(err, w.Close()); err != nil {
		return zero, fmt.Errorf("stashbox: %s: %w", root, err)
	}
	data, err := c.post(ctx, w.FormDataContentType(), body.Bytes())
	return decodeResult[T](data, err, root, root)
}
