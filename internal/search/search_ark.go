package search

// arkHost is Volcengine Ark's (火山方舟) API host. Its Responses API runs
// the web_search tool itself, on pay-as-you-go (/api/v3) and the plans
// (/api/coding/v3, /api/plan/v3) alike: Ark's 联网搜索工具 page
// (docs.volcengine.com/docs/82379/1756990) asks it on
// ark.cn-beijing.volces.com/api/v3/responses with {"type":"web_search"},
// and its Web Search page marks the tool 支持 on the Responses API and 不支持
// on the Chat API (axelburks on Discord: Codex's web_search was taken from
// its body, and the model said it had no such tool). BytePlus ModelArk's
// docs name no such tool, so its host isn't counted.
const ArkHost = "ark.cn-beijing.volces.com"
