# Writes the document openapi-generator generates the SDK from, out of openapi.json, the API's
# document. Each step sets aside what the SDK doesn't offer or New sends on every request, or what
# the generated code would read more narrowly than the API answers, and refuses a document whose
# shape the step doesn't know, so that a change there is looked at before the SDK is generated.
# openapi.json itself is what the specs read the SDK's requests against.

def operations(f): .paths |= map_values(map_values(if type == "object" then f else . end));

# Each $ref a value holds.
def refs: [.. | objects | ."$ref"? | strings];

# The references a list of references leads to, the ones themselves among them.
def reachable($document):
  {seen: [], todo: .}
  | until(.todo == [];
      .todo[0] as $ref
      | .todo |= .[1:]
      | if (.seen | index($ref)) != null then .
        else .seen += [$ref] | .todo += ($document | getpath($ref | ltrimstr("#/") | split("/")) | refs)
        end)
  | .seen;

# The SDK takes a team's API key alone, which New sends on every request. It offers each
# operation whose security takes that key, but the IPFS Pinning Service API's at /pins, a standard
# of its own, which its own clients speak.
[{"apiKey": []}] as $key
| if (.components.securitySchemes | keys) != ["apiKey", "oauth2"]
    or .components.securitySchemes.apiKey != {"type": "http", "scheme": "bearer"}
    or .components.securitySchemes.oauth2.type != "oauth2"
    or .security != $key
  then error("openapi.json's security isn't the API key's by default beside a person's sign-in: see what the SDK should offer before generating it")
  else . end
| if [.paths[][] | objects | .security // $key
      | select(. != $key and . != [] and (length != 1 or (.[0] | keys) != ["oauth2"]))] != []
  then error("an operation's security isn't the API key, a person's sign-in or none: see whether the SDK should offer it before generating it")
  else . end
| .paths |= with_entries(
    select(.key != "/pins" and (.key | startswith("/pins/") | not))
    | .value |= with_entries(select((.value | type) != "object" or (.value.security // $key) == $key))
    | select([.value[] | objects] != []))
| del(.components.securitySchemes, .security)
| operations(del(.security))

# New names APIVersion in Xip-Version on every request, so no call takes a version of its own.
| .info.version as $version
| if (.components.parameters.XipVersion | .name != "Xip-Version" or .in != "header" or (.required // false) or .schema.enum != [$version]) then
    error("openapi.json's Xip-Version isn't an optional header taking \($version) alone: see how the SDK should offer a choice of versions before generating it")
  else . end
| operations(if has("parameters") then .parameters |= map(select(. != {"$ref": "#/components/parameters/XipVersion"})) else . end)
| del(.components.parameters.XipVersion)
| if [.. | objects | select(.name? == "Xip-Version" or ."$ref"? == "#/components/parameters/XipVersion")] != [] then
    error("openapi.json names Xip-Version somewhere other than its parameter XipVersion: see how the SDK should send it before generating it")
  else . end

# The webhooks are XipDrive's requests to your server, which the generator would make into methods
# that post an event to the API. The bodies they carry stay typed, as SpaceChangedEvent and
# WebhookTestEvent.
| ["#/components/schemas/SpaceChangedEvent", "#/components/schemas/WebhookTestEvent"] as $events
| if ([.webhooks[][] | .requestBody.content["application/json"].schema."$ref"] | unique) != $events then
    error("openapi.json's webhooks don't carry its two event bodies alone: see which the SDK should type before generating it")
  else . end
| del(.webhooks)

# The audit trail answers JSON lines, which the generator reads no further than text: GET
# /audit/events answers its lines as they came.
| [.paths[][] | objects | .responses[] | select(has("content")) | .content | keys[] | select(. != "application/json")] as $other
| if $other != ["application/x-ndjson"]
    or .paths["/audit/events"].get.operationId != "listAuditEvents"
    or .paths["/audit/events"].get.responses["200"].content["application/x-ndjson"].schema != {"$ref": "#/components/schemas/AuditLine"}
  then error("openapi.json answers a media type other than JSON, or other than the audit trail's JSON lines: see how the SDK should read it before generating it")
  else . end
| .paths["/audit/events"].get.responses["200"].content = {"application/x-ndjson": {"schema": {"type": "string"}}}

# A download answers 302 with the content's signed address in Location, which the call answers as its
# response, and templates/api.mustache takes no other answer of it as one.
| .paths["/files/{file_id}/content"].get as $download
| if [.paths[][] | objects | .responses | keys[] | select(startswith("3"))] != ["302"]
    or $download.operationId != "getFileContent"
    or [$download.responses | keys[] | select(startswith("2"))] != []
    or ($download.responses["302"] | has("content"))
  then error("openapi.json's redirect isn't getFileContent's 302 alone: see how the SDK should answer it before generating it")
  else . end

# What no call of the SDK and neither webhook body leads to goes, so that no class is written for it
# and the steps below read only what the SDK holds.
| . as $document
| (((.paths | refs) + $events) | reachable($document)) as $used
| .components |= with_entries(
    .key as $section
    | .value |= with_entries(select("#/components/\($section)/\(.key)" as $ref | $used | index($ref) != null)))

# A request's member that may be null means one thing left out and another as null: a completed file
# upload's doc_type_id left out takes the folder's type, a file's type set as null takes it off, and
# null stands for no type in both. The generator writes a nullable reference to a string as a string,
# which can't be sent as null, so each becomes a string or null, sent as null only where it is set.
# The API requires SetType's, which the generator would send as null where it isn't set, taking the
# type off: it is generated as one that may be left out, so that the API refuses a body without it.
| . as $document
| [[.paths[][] | objects | .requestBody? // empty | .content["application/json"].schema."$ref"]
    | reachable($document)[]
    | . as $ref
    | $document | getpath($ref | ltrimstr("#/") | split("/"))
    | (.required // []) as $required
    | (.properties // {}) | to_entries[]
    | .key as $member
    | select(((.value.anyOf? // []) | any(.type? == "null")) or (.value.type? | type) == "array")
    | "\($ref | ltrimstr("#/components/schemas/")).\($member) \(if $required | index($member) == null then "optional" else "required" end)"]
  as $nullable
| [{"$ref": "#/components/schemas/Id"}, {"type": "null"}] as $id_or_null
| if ($nullable | sort) != ["CompleteFileUpload.doc_type_id optional", "SetType.doc_type_id required"]
    or .components.schemas.Id.type != "string"
    or .components.schemas.CompleteFileUpload.properties.doc_type_id.anyOf != $id_or_null
    or .components.schemas.SetType.properties.doc_type_id.anyOf != $id_or_null
  then error("openapi.json's request members that may be null aren't a file type's two: see how the SDK should write them before generating it")
  else . end
| reduce ("CompleteFileUpload", "SetType") as $name (.;
    .components.schemas[$name].properties.doc_type_id |= {type: ["string", "null"], description})
| .components.schemas.SetType.required -= ["doc_type_id"]

# An event is one of the bodies the webhooks carry, and a list may hold a type the SDK was made
# before, as the document's Additions rule allows: Event becomes what every event holds, its data as
# it came, so that no list is refused and nothing in it is lost.
| .components.schemas as $schemas
| ["#/components/schemas/SpaceChangedEvent", "#/components/schemas/WebhookTestEvent"] as $events
| ["api_version", "created_at", "data", "id", "type"] as $members
| if [$schemas.Event.oneOf[]?."$ref"] != $events
    or ($schemas.Event | keys) - ["description", "oneOf"] != []
    or [$events[] | ltrimstr("#/components/schemas/") | $schemas[.] | (.properties | keys), (.required | sort)] != [$members, $members, $members, $members]
  then error("openapi.json's Event isn't one of its two webhook bodies, each of the same five members: see how the SDK should read an event before generating it")
  else . end
| .components.schemas.Event = ($schemas.SpaceChangedEvent
    | {type: "object", description: ($schemas.Event.description // "An event, as the team's webhook endpoints were sent it."), required, additionalProperties: {}, properties}
    | .properties.type = {type: "string", description: "The event's type, such as space.changed."}
    | .properties.data = {type: "object", additionalProperties: {}, description: "What the event tells of, by its type."})

# A list of keywords holds one of each kind, and may hold a kind the SDK was made before: its items
# become one shape, what every kind holds and what some add.
| .components.schemas.Keywords.properties.data.items as $items
| [$items.oneOf[]?] as $kinds
| if ($items | keys) != ["oneOf"]
    or [$kinds[] | select(.type != "object" or (["id", "kind", "name"] - .required) != [] or (.properties.kind.const | type) != "string")] != []
    or ([$kinds[].properties | keys[]] | unique) != ["currency", "id", "kind", "name", "options"]
  then error("openapi.json's Keywords items aren't kinds of one shape: see how the SDK should read them before generating it")
  else . end
| .components.schemas.Keywords.properties.data.items = {
    type: "object",
    properties: (([$kinds[].properties] | add) + {kind: {type: "string"}}),
    required: ["id", "name", "kind"]
  }

# A file's keyword is answered with its value, or, where its keyword masks it, with its last
# characters: the two become one shape.
| .components.schemas.FileKeywords.properties.values.items as $held
| [$held.anyOf[]?] as $forms
| if ($held | keys) != ["anyOf"]
    or [$forms[] | .required | sort] != [["keyword_id", "kind", "name", "value"], ["keyword_id", "kind", "masked", "name"]]
    or [$forms[] | select(.type != "object")] != []
  then error("openapi.json's FileKeywords items aren't a value or its mask: see how the SDK should read them before generating it")
  else . end
| .components.schemas.FileKeywords.properties.values.items = {
    type: "object",
    properties: ($forms[0].properties + $forms[1].properties),
    required: ["keyword_id", "name", "kind"]
  }

# A keyword's value is a string, a number or money, by its kind, which the generator writes as a
# class that tries each: it becomes any JSON value, so that money is a map of amount_minor and
# currency.
| [.components.schemas | .. | objects | .value? | objects | select(has("anyOf"))] as $values
| if ($values | length) != 4
    or [$values[] | select([.anyOf[].type] != ["string", "number", "object"] or (.anyOf[2].properties | keys) != ["amount_minor", "currency"])] != []
  then error("openapi.json's keyword values aren't four of a string, a number or money: see how the SDK should read and write them before generating it")
  else . end
| .components.schemas |= walk(
    if type == "object" and (.value? | type) == "object" and (.value | has("anyOf")) then .value = {} else . end)

# What is left of a oneOf or an anyOf says a member may be null.
| if [.components.schemas | .. | objects | select(has("oneOf") or has("allOf"))] != []
    or [.components.schemas | .. | objects | select(has("anyOf")) | select((.anyOf | length) != 2 or .anyOf[1] != {"type": "null"})] != []
  then error("openapi.json's schemas hold a choice of shapes this filter doesn't know: see how the SDK should read it before generating it")
  else . end

# A part's upload address is its own credential: xipdrive.go has the two types that hold one
# print it as *, so the step refuses a document that holds it elsewhere.
| if [.components.schemas.Upload, .components.schemas.UploadPartUrls | .properties.parts.items.properties.url]
    != [{"type": "string", "format": "uri"}, {"type": "string", "format": "uri"}]
  then error("openapi.json's part addresses aren't Upload's and UploadPartUrls' url: see which members are credentials before generating it")
  else . end

# An answer may gain a set of values a value within its version, which the SDK reads rather than
# refuses: each enum under the schemas is set aside, and its value is read as the string it is, and
# each schema no request body uses is opened, since the generated code refuses a member a closed one
# doesn't name. So the step refuses a request body that isn't JSON by a reference to one of the schemas, one that
# leads to an enum or a date-time, and an enum on anything but a string. A request's parameters keep
# theirs.
| . as $document
| [.paths[][] | objects | select(has("requestBody")) | .requestBody] as $bodies
| if [$bodies[] | select((.content | keys) != ["application/json"] or (.content["application/json"].schema | keys) != ["$ref"])] != [] then
    error("a request body in openapi.json isn't JSON by a reference to one of its schemas: see how the SDK should write its values before generating it")
  else . end
| [[$bodies[].content["application/json"].schema."$ref"] | reachable($document)[]] as $named
| [$named[] | . as $ref | $document | getpath($ref | ltrimstr("#/") | split("/"))] as $sent
| if [$sent[] | select(type != "object")] != []
    or [$sent[] | .. | objects | select((.enum? | type == "array") or .format? == "date-time")] != []
  then error("a schema a request body names, or leads to by references, is missing or holds an enum or a date-time: see how the SDK should write it before generating it")
  else . end
# A date-time the API takes in a query is the API's own text, such as 2026-11-02T14:05:09.100Z, with
# its three decimals, which Go's time.Time would be written without: each query parameter's
# date-time is set aside, so that the call takes the text.
| operations(if has("parameters") then .parameters |= map(if .in? == "query" and .schema.format? == "date-time" then del(.schema.format) else . end) else . end)
| if [.components.schemas | .. | objects | select(.enum? | type == "array") | select(.type != "string")] != [] then
    error("an enum under openapi.json's schemas isn't on a string: see how the SDK should read it before generating it")
  else . end
| .components.schemas |= walk(if type == "object" and (.enum? | type == "array") then del(.enum) else . end)
| .components.schemas |= with_entries(
    if "#/components/schemas/\(.key)" as $ref | $named | index($ref) != null then .
    else .value |= walk(if type == "object" and .additionalProperties? == false then del(.additionalProperties) else . end)
    end)

# The generator drops the description of a nullable member and keeps that of the schema inside it,
# so the description moves in. A nullable member is one the document writes as anyOf a schema and
# null.
| .components.schemas |= walk(
    if type == "object" and has("description") and (.anyOf? | type == "array")
    then .description as $text | .anyOf[0] += {description: $text} | del(.description)
    else . end)

# An integer the document lets pass 32 bits, such as a file's size in bytes, is an int64: the
# generator would make it an int32, which a file over 2 GiB doesn't fit.
| walk(
    if type == "object"
       and (.type? == "integer" or ((.type? | type) == "array" and (.type | index("integer")) != null))
       and (.maximum // 9007199254740991) > 2147483647 and (has("format") | not)
    then .format = "int64"
    else . end)

# Each generated file's header carries the document's description: its first paragraph alone keeps
# it to what the API is, so that a new entry in the changelog changes no generated file.
| .info.description |= split("\n\n")[0]
