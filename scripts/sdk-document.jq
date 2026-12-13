# Writes the document openapi-generator generates the SDK from, out of openapi.json, the API's
# document. Each step sets aside what the SDK doesn't offer or New sends on every request, or what
# the generated code would read more narrowly than the API answers, and refuses a document whose
# shape the step doesn't know, so that a change there is looked at before the SDK is generated.
# openapi.json itself is what the specs read the SDK's requests against.

def operations(f): .paths |= map_values(map_values(if type == "object" then f else . end));

# The names of the schemas a value's references lead to, by one step.
def refs: [.. | objects | ."$ref"? | strings | select(startswith("#/components/schemas/")) | ltrimstr("#/components/schemas/")];

# Each schema a list of schema names leads to by references, the names themselves among them.
def reachable($schemas):
  {seen: [], todo: .}
  | until(.todo == [];
      .todo[0] as $name
      | .todo |= .[1:]
      | if (.seen | index($name)) != null then .
        else .seen += [$name] | .todo += ($schemas[$name] | refs) end)
  | .seen;

# The SDK takes an API key alone, and New sends it on every request. The document's security, which
# names that key's scheme, is set aside, so the generated code takes no second key.
if (.components.securitySchemes | keys) != ["apiKey"]
  or .components.securitySchemes.apiKey.type != "http"
  or .components.securitySchemes.apiKey.scheme != "bearer"
then error("openapi.json's security schemes aren't apiKey, a bearer token, alone: see what the SDK should offer before generating it")
else . end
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

# The IPFS Pinning Service API at /pins is a standard of its own, which its own clients speak: its
# operations and the schemas they alone use are set aside.
| ["Pin", "PinError", "PinRequest", "PinResults"] as $pins
| if ([.components.schemas | keys[] | select(startswith("Pin"))] != $pins) then
    error("openapi.json's Pin schemas aren't the pinning standard's four: see which the SDK should offer before generating it")
  else . end
| .paths |= with_entries(select(.key != "/pins" and (.key | startswith("/pins/") | not)))
| .components.schemas |= with_entries(select(.key as $name | $pins | index($name) == null))
| . as $kept
| if [$kept | refs[] | select(. as $name | $pins | index($name) != null)] != [] then
    error("a schema of the pinning standard is used outside /pins: see how the SDK should offer it before generating it")
  else . end

# The webhooks are XipDrive's requests to your server, which the generator would make into methods
# that post an event to the API. The bodies they carry stay typed, as SpaceChangedEvent and
# WebhookTestEvent.
| del(.webhooks)

# The audit trail answers JSON lines, which the generator reads no further than text: GET
# /audit/events answers its lines as they came, and AuditLine, the one schema only that answer used,
# goes with it.
| [.paths[][] | objects | select(has("responses")) | .responses[] | select(has("content")) | .content | keys[] | select(. != "application/json")] as $other
| if $other != ["application/x-ndjson"] then
    error("openapi.json answers a media type other than JSON, or other than the audit trail's JSON lines: see how the SDK should read it before generating it")
  else . end
| if [.paths[][] | objects | select(has("responses")) | .responses[] | select(has("content")) | select(.content | has("application/x-ndjson")) | .content["application/x-ndjson"].schema."$ref"] != ["#/components/schemas/AuditLine"] then
    error("openapi.json's JSON lines aren't the audit trail's AuditLine: see how the SDK should read them before generating it")
  else . end
| .paths |= map_values(map_values(if type == "object" and has("responses") then
    .responses |= map_values(if has("content") and (.content | has("application/x-ndjson")) then .content = {"application/x-ndjson": {"schema": {"type": "string"}}} else . end)
  else . end))
| if [.. | objects | ."$ref"? | strings | select(. == "#/components/schemas/AuditLine")] != [] then
    error("openapi.json names AuditLine beyond the audit trail's JSON lines: see how the SDK should read it before generating it")
  else . end
| del(.components.schemas.AuditLine)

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
| if [.components.schemas | .. | objects | select(has("oneOf"))] != [] then
    error("openapi.json's schemas hold a oneOf beyond Event's and AuditLine's: see how the SDK should read it before generating it")
  else . end

# An answer may gain a member, and its set of values a value, within its version, which the SDK reads
# rather than refuses: each enum under the schemas is set aside, and its value is read as the string
# it is, and each schema no request body uses is opened, since the generated code refuses a member a
# closed one doesn't name. So the step refuses a request body that isn't JSON by a reference to one of
# the schemas, one that leads to an enum or a date-time, and an enum on anything but a string. A
# request's parameters keep theirs.
| . as $document
| [.paths[][] | objects | select(has("requestBody")) | .requestBody] as $bodies
| if [$bodies[] | select(
      (.content | type) != "object"
      or (.content | keys) != ["application/json"]
      or (.content["application/json"].schema | type) != "object"
      or (.content["application/json"].schema | keys) != ["$ref"]
      or (.content["application/json"].schema."$ref" | type) != "string"
      or (.content["application/json"].schema."$ref" | startswith("#/components/schemas/") | not)
      or ($document.components.schemas[.content["application/json"].schema."$ref" | ltrimstr("#/components/schemas/")] | type) != "object"
    )] != [] then
    error("a request body in openapi.json isn't JSON by a reference to one of its schemas: see how the SDK should read its values before generating it")
  else . end
| [$bodies[] | [.content["application/json"].schema."$ref" | ltrimstr("#/components/schemas/")] | reachable($document.components.schemas)[]] as $named
| [$named[] | $document.components.schemas[.]] as $sent
| if [$sent[] | select(type != "object")] != [] then
    error("a schema a request body leads to by references isn't in openapi.json's schemas: see how the SDK should read its values before generating it")
  else . end
| if [$sent[] | .. | objects | select((.enum? | type == "array") or .format? == "date-time")] != [] then
    error("a schema a request body names, or leads to by references, holds an enum or a date-time: see how the SDK should write it before generating it")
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
    if .key as $name | $named | index($name) != null then .
    else .value |= walk(if type == "object" and .additionalProperties? == false then del(.additionalProperties) else . end)
    end)

# The generator drops the description of a nullable member and keeps that of the schema inside it,
# so the description moves in. A nullable member is one the document writes as anyOf a schema and
# null.
| .components.schemas |= walk(
    if type == "object" and has("description") and (.anyOf? | type == "array") and (.anyOf | length) == 2 and .anyOf[1] == {"type": "null"}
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
