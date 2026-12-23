package stashbox_test

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/Anastylosis/stashbox-go"
)

func Example() {
	ctx := context.Background()
	c := stashbox.NewClient("https://box.example.test/graphql",
		stashbox.WithAPIKey("your key"), stashbox.WithUserAgent("example/1.0"))

	me, err := c.Me(ctx)
	if errors.Is(err, stashbox.ErrUnauthorized) {
		log.Fatal("the server does not know this key")
	} else if err != nil {
		log.Fatal(err)
	}
	fmt.Println("signed in as", me.Name)
}

func ExampleClient_FindScenesByFingerprints() {
	ctx := context.Background()
	c := stashbox.NewClient("https://box.example.test/graphql", stashbox.WithAPIKey("your key"))

	files := [][]stashbox.Hash{
		{{Algorithm: stashbox.OSHash, Value: "00000000000000a1"}, {Algorithm: stashbox.PHash, Value: "00000000000000b2"}},
		{{Algorithm: stashbox.OSHash, Value: "00000000000000c3"}},
	}
	matches, err := c.FindScenesByFingerprints(ctx, files)
	if err != nil {
		log.Fatal(err)
	}
	for i, scenes := range matches {
		for _, s := range scenes {
			fmt.Printf("file %d may be %q\n", i, s.Title)
		}
	}
}

func ExampleClient_AllScenes() {
	ctx := context.Background()
	c := stashbox.NewClient("https://box.example.test/graphql", stashbox.WithAPIKey("your key"))

	filter := stashbox.SceneFilter{
		ReleaseDate: &stashbox.DateFilter{Compare: stashbox.GreaterThan, Value: "2020-01-01"},
	}
	for scene, err := range c.AllScenes(ctx, filter) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(scene.ReleaseDate, scene.Title)
	}
}

func ExampleClient_SubmitSceneEdit() {
	ctx := context.Background()
	c := stashbox.NewClient("https://box.example.test/graphql", stashbox.WithAPIKey("your key"))

	edit, err := c.SubmitSceneEdit(ctx,
		stashbox.EditRequest{Operation: stashbox.OpModify, TargetID: "scene id", Comment: "from the cover"},
		&stashbox.SceneDetails{Title: new("Better Title")})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("proposed as", edit.ID)
}
