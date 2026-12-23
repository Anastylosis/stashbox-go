#!/bin/sh
# Rebuild the rig from nothing: wipe the database, start the pinned stash-box,
# seed invented records and write dev/credentials.env. See docs/testing.md.
set -eu
cd "$(dirname "$0")"
URL=http://localhost:9996
GQL=$URL/graphql
JAR=$(mktemp)
trap 'rm -f "$JAR"' EXIT
KEY=
[ -z "${RIG_VERSION:-}" ] || export RIG_TAG=:latest

gql() { # query [variables-json]
	body=$(jq -nc --arg q "$1" --argjson v "${2:-{\}}" '{query: $q, variables: $v}')
	resp=$(curl -sS -m 60 -b "$JAR" -H 'Content-Type: application/json' ${KEY:+-H "ApiKey: $KEY"} --data-binary "$body" "$GQL")
	if ! printf '%s' "$resp" | jq -e '.data and (.errors | not)' >/dev/null 2>&1; then
		echo "reset: GraphQL error: $resp" >&2
		exit 1
	fi
	printf '%s' "$resp"
}

create() { # mutation InputType input-json → id
	gql "mutation(\$i: $2!) { r: $1(input: \$i) { id } }" "{\"i\": $3}" | jq -r .data.r.id
}

RIG_PASSWORD=$(openssl rand -hex 16)
export RIG_PASSWORD
docker compose down -v --remove-orphans
mkdir -p _box-data
docker run --rm -v "$PWD/_box-data:/d" alpine sh -c 'rm -rf /d/* /d/.[!.]*; mkdir /d/favicons'
cat > _box-data/stash-box-config.yml <<CONF
host: 0.0.0.0
port: 9998
database: stashbox:rig@postgres/stash-box?sslmode=disable
is_production: false
require_invite: false
require_activation: false
vote_application_threshold: 1
phash_distance: 4
image_backend: file
image_location: /root/.stash-box/images
favicon_path: /root/.stash-box/favicons
host_url: http://localhost:9996
email_host: mailpit
email_port: 1025
email_from: box@rig.test
email_tls_mode: none
email_cooldown: 0
CONF
docker compose up -d --build

i=0
until curl -sf -m 3 -c "$JAR" -o /dev/null --data-urlencode username=rigadmin --data-urlencode "password=$RIG_PASSWORD" "$URL/login"; do
	i=$((i + 1))
	[ "$i" -lt 60 ] || { echo "reset: stash-box did not come up" >&2; docker compose logs >&2; exit 1; }
	sleep 1
done
KEY=$(gql '{ me { api_key } }' | jq -r .data.me.api_key)

CAT=$(create siteCategoryCreate SiteCategoryCreateInput '{"name": "Rig Sites", "sort_order": 7}')
SITE=$(create siteCreate SiteCreateInput "{\"name\": \"Rig Site\", \"url\": \"https://site.rig.test\", \"valid_types\": [\"PERFORMER\", \"SCENE\", \"STUDIO\"], \"category_id\": $CAT, \"highlighted\": true}")
TAGCAT=$(create tagCategoryCreate TagCategoryCreateInput '{"name": "Rig Category", "group": "SCENE", "description": "invented"}')
TAG=$(create tagCreate TagCreateInput "{\"name\": \"rig tag\", \"description\": \"an invented tag\", \"aliases\": [\"rig alias\"], \"category_id\": \"$TAGCAT\"}")
TAG2=$(create tagCreate TagCreateInput '{"name": "rig other"}')

NETWORK=$(create studioCreate StudioCreateInput '{"name": "Rig Network"}')
STUDIO=$(create studioCreate StudioCreateInput "{\"name\": \"Rig Studio\", \"aliases\": [\"Rigworks\"], \"parent_id\": \"$NETWORK\", \"urls\": [{\"url\": \"https://site.rig.test/studio\", \"site_id\": \"$SITE\"}]}")

PERF=$(create performerCreate PerformerCreateInput "{\"name\": \"Rig Performer\", \"disambiguation\": \"the first\", \"aliases\": [\"Riggy Alias\"], \"gender\": \"FEMALE\", \"birthdate\": \"1990-05\", \"country\": \"PL\", \"ethnicity\": \"OTHER\", \"eye_color\": \"GREEN\", \"hair_color\": \"BLACK\", \"height\": 170, \"cup_size\": \"C\", \"band_size\": 34, \"waist_size\": 26, \"hip_size\": 36, \"breast_type\": \"NATURAL\", \"career_start_year\": 2012, \"career_end_year\": 2020, \"tattoos\": [{\"location\": \"arm\", \"description\": \"a gear\"}], \"piercings\": [{\"location\": \"ear\"}], \"urls\": [{\"url\": \"https://site.rig.test/performer\", \"site_id\": \"$SITE\"}]}")
PERF2=$(create performerCreate PerformerCreateInput '{"name": "Rig Unknown"}')
MERGED=$(create performerCreate PerformerCreateInput '{"name": "Rig Duplicate"}')

SCENE=$(create sceneCreate SceneCreateInput "{\"title\": \"Rig Scene\", \"details\": \"Invented.\", \"date\": \"2020-05-01\", \"production_date\": \"2020-04\", \"studio_id\": \"$STUDIO\", \"duration\": 1800, \"director\": \"Rig Director\", \"code\": \"RIG-001\", \"tag_ids\": [\"$TAG\", \"$TAG2\"], \"performers\": [{\"performer_id\": \"$PERF\", \"as\": \"Riggy\"}, {\"performer_id\": \"$PERF2\"}], \"urls\": [{\"url\": \"https://site.rig.test/scene\", \"site_id\": \"$SITE\"}], \"fingerprints\": []}")
SCENE2=$(create sceneCreate SceneCreateInput "{\"title\": \"Rig Loose Scene\", \"date\": \"2019\", \"tag_ids\": [\"$TAG\"], \"fingerprints\": []}")
GONE=$(create sceneCreate SceneCreateInput '{"title": "Rig Deleted Scene", "date": "2018-01-01", "fingerprints": []}')

for fp in "$SCENE OSHASH 00000000000000a1" "$SCENE PHASH ffff0000ffff0000" "$SCENE2 OSHASH 00000000000000b2"; do
	set -- $fp
	gql 'mutation($i: FingerprintSubmission!) { submitFingerprint(input: $i) }' \
		"{\"i\": {\"scene_id\": \"$1\", \"fingerprint\": {\"algorithm\": \"$2\", \"hash\": \"$3\", \"duration\": 1801}}}" >/dev/null
done

approve() { gql 'mutation($i: ApproveEditInput!) { approveEdit(input: $i) { applied } }' "{\"i\": {\"id\": \"$1\"}}" | jq -e .data.approveEdit.applied >/dev/null; }
approve "$(create sceneEdit SceneEditInput "{\"edit\": {\"id\": \"$GONE\", \"operation\": \"DESTROY\"}}")"
approve "$(create performerEdit PerformerEditInput "{\"edit\": {\"id\": \"$PERF\", \"operation\": \"MERGE\", \"merge_source_ids\": [\"$MERGED\"]}, \"details\": {}}")"
gql 'mutation($id: ID!) { favoritePerformer(id: $id, favorite: true) }' "{\"id\": \"$PERF\"}" >/dev/null

# Enough scenes to need several pages.
gql "mutation { $(i=0; while [ $i -lt 240 ]; do printf 's%d: sceneCreate(input: {title: "Filler %d", date: "2001-01-01", fingerprints: []}) { id } ' $i $i; i=$((i + 1)); done) }" >/dev/null

READER=$(create userCreate UserCreateInput "{\"name\": \"rigreader\", \"password\": \"$(openssl rand -hex 16)\", \"roles\": [\"READ\"], \"email\": \"reader@rig.test\"}")
READER_KEY=$(gql 'query($id: ID!) { findUser(id: $id) { api_key } }' "{\"id\": \"$READER\"}" | jq -r .data.findUser.api_key)

umask 077
cat > credentials.env <<ENV
STASHBOX_URL=$GQL
STASHBOX_API_KEY=$KEY
STASHBOX_READER_KEY=$READER_KEY
STASHBOX_RIG=1
RIG_MAIL=http://localhost:9995
RIG_USER=rigadmin
RIG_PASSWORD=$RIG_PASSWORD
RIG_SCENE=$SCENE
RIG_LOOSE_SCENE=$SCENE2
RIG_DELETED_SCENE=$GONE
RIG_PERFORMER=$PERF
RIG_UNKNOWN_PERFORMER=$PERF2
RIG_MERGED_PERFORMER=$MERGED
RIG_STUDIO=$STUDIO
RIG_NETWORK=$NETWORK
RIG_TAG=$TAG
RIG_OTHER_TAG=$TAG2
RIG_TAG_CATEGORY=$TAGCAT
RIG_SITE=$SITE
RIG_SITE_CATEGORY=$CAT
ENV
echo "rig ready: $URL (user rigadmin, password in dev/credentials.env)"
