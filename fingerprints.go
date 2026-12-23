package stashbox

import (
	"context"
	"fmt"
)

// submitBatch is how many fingerprints stash-box takes in one request.
const submitBatch = 1000

func (h Hash) check() error {
	if h.Algorithm != OSHash && h.Algorithm != PHash {
		return fmt.Errorf("stash-box does not take %q hashes", h.Algorithm)
	}
	return checkHash(h.Value)
}

// Claim is what a user says about a fingerprint and a scene.
type Claim string

// The claims. ClaimWrong needs a fingerprint someone has submitted; ClaimWithdraw
// takes back the user's own submission or report.
const (
	ClaimMatch    Claim = "VALID"
	ClaimWrong    Claim = "INVALID"
	ClaimWithdraw Claim = "REMOVE"
)

// SubmitFingerprint tells the server that a file is of this scene, or with
// another claim that it is not; an empty claim means ClaimMatch. The server
// reports success for a scene it does not have or has deleted, and stores
// nothing: [Client.SubmitFingerprints] tells.
func (c *Client) SubmitFingerprint(ctx context.Context, sceneID string, fingerprint FingerprintInput, claim Claim) error {
	const root = "submitFingerprint"
	if err := notBlank(root, "scene id", sceneID); err != nil {
		return err
	}
	if claim == ClaimWithdraw && fingerprint.Duration == 0 {
		fingerprint.Duration = 1 // unused, but without one the server does nothing
	}
	f, err := fingerprint.fields()
	if err != nil {
		return fmt.Errorf("stashbox: %s: %w", root, err)
	}
	in := map[string]any{"scene_id": sceneID, "fingerprint": f}
	if claim != "" && claim != ClaimMatch {
		in["vote"] = claim
	}
	return doInput(ctx, c, root, "FingerprintSubmission", in)
}

// FingerprintSubmission is one file of [Client.SubmitFingerprints].
type FingerprintSubmission struct {
	SceneID string
	Hash
	// Duration is that of the file in seconds.
	Duration int
}

// SubmissionResult is what became of one [FingerprintSubmission].
type SubmissionResult struct {
	Hash    string `json:"hash"`
	SceneID string `json:"scene_id"`
	// Error says why it was not stored; empty when it was.
	Error string `json:"error"`
}

const submissionFields = ` hash scene_id error `

// SubmitFingerprints tells the server which scenes files are of, 1000 to a
// request, and returns one result for each, in order. When a request fails the
// results of those before it come with the error.
func (c *Client) SubmitFingerprints(ctx context.Context, submissions []FingerprintSubmission) ([]SubmissionResult, error) {
	const root = "submitFingerprints"
	in := make([]map[string]any, len(submissions))
	for i, s := range submissions {
		if err := notBlank("submission", "scene id", s.SceneID); err != nil {
			return nil, fmt.Errorf("stashbox: %s: %d: %w", root, i, err)
		}
		f, err := FingerprintInput{Hash: s.Hash, Duration: s.Duration}.fields()
		if err != nil {
			return nil, fmt.Errorf("stashbox: %s: %d: %w", root, i, err)
		}
		f["scene_id"] = s.SceneID
		in[i] = f
	}
	out := make([]SubmissionResult, 0, len(in))
	for start := 0; start < len(in); start += submitBatch {
		chunk := in[start:min(start+submitBatch, len(in))]
		done, err := mutate[[]SubmissionResult](ctx, c, root, "[FingerprintBatchSubmission!]", submissionFields, chunk)
		if err != nil {
			return out, err
		}
		if len(done) != len(chunk) {
			return out, fmt.Errorf("stashbox: %s: sent %d, got %d results", root, len(chunk), len(done))
		}
		out = append(out, done...)
	}
	return out, nil
}

// MoveFingerprints moves everyone's submissions of these hashes from one scene
// to another; moderators only. Reports against them are dropped.
func (c *Client) MoveFingerprints(ctx context.Context, fromSceneID, toSceneID string, hashes []Hash) error {
	const root = "sceneMoveFingerprintSubmissions"
	in, err := hashInputs(root, hashes)
	if err != nil {
		return err
	}
	if err := notBlank(root, "source scene id", fromSceneID, "target scene id", toSceneID); err != nil {
		return err
	}
	if fromSceneID == toSceneID {
		return fmt.Errorf("stashbox: %s: source and target are the same scene", root)
	}
	return doInput(ctx, c, root, "MoveFingerprintSubmissionsInput",
		map[string]any{"fingerprints": in, "source_scene_id": fromSceneID, "target_scene_id": toSceneID})
}

// DeleteFingerprints removes everyone's submissions of these hashes from a
// scene; moderators only.
func (c *Client) DeleteFingerprints(ctx context.Context, sceneID string, hashes []Hash) error {
	const root = "sceneDeleteFingerprintSubmissions"
	in, err := hashInputs(root, hashes)
	if err != nil {
		return err
	}
	if err := notBlank(root, "scene id", sceneID); err != nil {
		return err
	}
	return doInput(ctx, c, root, "DeleteFingerprintSubmissionsInput", map[string]any{"fingerprints": in, "scene_id": sceneID})
}

func hashInputs(root string, hashes []Hash) ([]map[string]any, error) {
	if len(hashes) == 0 {
		return nil, fmt.Errorf("stashbox: %s: no hashes", root)
	}
	out := make([]map[string]any, len(hashes))
	for i, h := range hashes {
		if err := h.check(); err != nil {
			return nil, fmt.Errorf("stashbox: %s: %w", root, err)
		}
		out[i] = map[string]any{"algorithm": h.Algorithm, "hash": h.Value}
	}
	return out, nil
}

// Clusters groups the phashes of scenes that share similar ones.
type Clusters struct {
	Clusters []Cluster `json:"clusters"`
	// Truncated: the search hit a limit and more may be related.
	Truncated bool `json:"truncated"`
}

// Cluster is a group of similar phashes.
type Cluster struct {
	Members []ClusterMember `json:"members"`
}

// ClusterMember is a phash and the scenes it was submitted for.
type ClusterMember struct {
	Hash   string         `json:"hash"`
	Scenes []ClusterScene `json:"scene_submissions"`
}

// ClusterScene is what was submitted for a phash on one scene.
type ClusterScene struct {
	Scene       SceneRef        `json:"scene"`
	Submissions int             `json:"submissions"`
	Reports     int             `json:"reports"`
	Durations   []DurationCount `json:"durations"`
	// OSHashes were submitted for the scene by the same users within a minute
	// of the phash, so most likely for the same files.
	OSHashes []ClusterHash `json:"linked_fingerprints"`
}

// DurationCount is how many submissions gave a duration.
type DurationCount struct {
	Duration int `json:"duration"`
	Count    int `json:"count"`
}

// ClusterHash is a hash and how often it was submitted and reported.
type ClusterHash struct {
	Hash        string `json:"hash"`
	Submissions int    `json:"submissions"`
	Reports     int    `json:"reports"`
}

const clusterFields = ` truncated clusters { members { hash scene_submissions {
	scene {` + sceneRefFields + `} submissions reports durations { duration count }
	linked_fingerprints { hash submissions reports } } } } `

// FingerprintClusters finds scenes whose phashes are related to this scene's,
// at most distance bits apart: 2 to 8, or 16 for moderators. It takes the EDIT
// role.
func (c *Client) FingerprintClusters(ctx context.Context, sceneID string, distance int) (*Clusters, error) {
	const root = "fingerprintClusters"
	if err := notBlank(root, "scene id", sceneID); err != nil {
		return nil, err
	}
	out, err := result[Clusters](ctx, c, root, `query($input: FingerprintClustersInput!) { `+root+`(input: $input) {`+clusterFields+`} }`,
		map[string]any{"input": map[string]any{"scene_id": sceneID, "distance": distance}}, root)
	if err != nil {
		return nil, err
	}
	return &out, nil
}
