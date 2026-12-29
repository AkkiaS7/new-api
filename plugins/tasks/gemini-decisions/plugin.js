// Gemini Decisions on the Gemini API (Google AI Studio), served on Gemini
// (type 24) channels with their API key.
//
// Request handling and billing follow the Apache-2.0 plugin
// https://github.com/huangdijia/new-api-plugin-gemini-decisions and the Gemini
// Decisions support proposed for the vertex-ai plugin in
// https://github.com/QuantumNous/new-api/pull/8683. Differences: input is text
// only, the reservation follows the request size, and upstream errors keep
// their HTTP status and Retry-After in a Google error envelope.

const PLUGIN_KEY = "gemini-decisions";
const MODELS = ["gemini-decision-2", "gemini-decision-1"];
const ACTION = "decisions";
// The context window covers the input and every question.
const MAX_INPUT_TOKENS = 262144;
const MAX_QUESTIONS = 1000;
const MAX_OPTIONS = 255;
// A text request never uses more tokens than its UTF-8 bytes; each question
// also pays for the upstream prompt that frames it.
const RESERVE_BASE_TOKENS = 512;
const RESERVE_TOKENS_PER_QUESTION = 128;
const REQUEST_FIELDS = ["model", "input", "questions"];
const QUESTION_FIELDS = ["type", "instructions", "criteria"];
const TEXT_BLOCK_FIELDS = ["type", "text"];
// google.rpc.Code names for the HTTP statuses Google APIs return.
const GOOGLE_STATUS = {
  400: "INVALID_ARGUMENT",
  401: "UNAUTHENTICATED",
  403: "PERMISSION_DENIED",
  404: "NOT_FOUND",
  409: "ABORTED",
  429: "RESOURCE_EXHAUSTED",
  499: "CANCELLED",
  500: "INTERNAL",
  501: "UNIMPLEMENTED",
  502: "UNAVAILABLE",
  503: "UNAVAILABLE",
  504: "DEADLINE_EXCEEDED",
};

export const meta = {
  apiVersion: 1,
  key: PLUGIN_KEY,
  name: "Gemini Decisions (Gemini API)",
  icon: "Gemini.Color",
  description: {
    en: "Gemini Decisions text classification on the Gemini API",
    zh: "Gemini Decisions 文本判定，Gemini API 版本",
  },
  version: "1.0.0",
  author: { name: "AkkiaS7" },
  channelTypes: [24],
  models: MODELS,
  fetchMode: "per_task",
  upstreams: ["vendor", "new_api"],
  // Choice options and questions reach the model in the order the client sent them.
  requiredCapabilities: ["json-order@1"],
  usageSchema: {
    // Settled on usage.total_input_tokens; Decisions produces no output tokens.
    input_tokens: {
      type: "number",
      unit: "token",
      description: { en: "Input token unit price", zh: "输入 Token 单价" },
    },
  },
  usageExamples: [
    { label: "1K", facts: { input_tokens: 1000 } },
    { label: "100K", facts: { input_tokens: 100000 } },
  ],
  // The gateway also serves the route under /gemini-decisions.
  routes: [
    {
      method: "POST",
      path: "/v1beta/decisions",
      type: "submit",
      decode: "decisions",
      render: "decided",
      retainResult: false,
      upstreamError: "structured",
      models: MODELS,
    },
  ],
};

function plainObject(value) {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function onlyFields(value, allowed, where) {
  for (const key of Object.keys(value)) {
    if (!allowed.includes(key)) throw new Error(where + "." + key + " is not supported");
  }
}

// Text, a text block, or a list of text blocks. A shared API key can read every
// file uploaded to its project and Google fetches external URLs itself, so
// media blocks and URIs are refused rather than forwarded.
function validateText(value, where) {
  if (typeof value === "string") {
    if (!value) throw new Error(where + " cannot be empty");
    return;
  }
  const blocks = Array.isArray(value) ? value : [value];
  if (blocks.length === 0) throw new Error(where + " cannot be empty");
  for (let i = 0; i < blocks.length; i++) {
    const label = Array.isArray(value) ? where + "[" + i + "]" : where;
    const block = blocks[i];
    if (!plainObject(block)) throw new Error(label + " must be a string or a text content block");
    if (block.type !== "text") throw new Error(label + ".type must be text; media and URI content are not supported");
    onlyFields(block, TEXT_BLOCK_FIELDS, label);
    if (typeof block.text !== "string") throw new Error(label + ".text must be a string");
  }
}

function validateCriteria(question, where) {
  const criteria = question.criteria;
  if (question.type === "noul") {
    if (criteria === undefined || criteria === null) return;
    if (!plainObject(criteria)) throw new Error(where + ".criteria must be an object");
    onlyFields(criteria, ["true_description", "false_description"], where + ".criteria");
    for (const key of Object.keys(criteria)) {
      if (typeof criteria[key] !== "string") throw new Error(where + ".criteria." + key + " must be a string");
    }
    return;
  }
  if (question.type === "choice") {
    if (!plainObject(criteria)) throw new Error(where + ".criteria must map option keys to descriptions");
    const keys = Object.keys(criteria);
    if (keys.length < 2 || keys.length > MAX_OPTIONS) throw new Error(where + ".criteria must contain between 2 and 255 options");
    for (const key of keys) {
      if (!key || key.length > 128 || key !== key.trim()) {
        throw new Error(where + " option keys must be 1 to 128 characters without leading or trailing spaces");
      }
      if (typeof criteria[key] !== "string") throw new Error(where + " option descriptions must be strings");
    }
    return;
  }
  if (!Array.isArray(criteria) || criteria.length < 2 || criteria.length > MAX_OPTIONS) {
    throw new Error(where + ".criteria must list between 2 and 255 levels");
  }
  for (const level of criteria) {
    if (typeof level !== "string" || !level) throw new Error(where + " levels must be non-empty strings");
  }
}

// Returns the number of questions.
function validateRequest(body) {
  if (!plainObject(body)) throw new Error("request body must be a JSON object");
  onlyFields(body, REQUEST_FIELDS, "request");
  if (typeof body.model !== "string" || !body.model.trim()) throw new Error("model is required");
  if (body.input === undefined || body.input === null) throw new Error("input is required");
  validateText(body.input, "input");
  if (!plainObject(body.questions)) throw new Error("questions must be a JSON object");
  const ids = Object.keys(body.questions);
  if (ids.length < 1 || ids.length > MAX_QUESTIONS) throw new Error("questions must contain between 1 and 1000 items");
  for (const id of ids) {
    if (!/^[A-Za-z0-9_-]{1,64}$/.test(id)) {
      throw new Error("question keys must be 1 to 64 characters of A-Z, a-z, 0-9, _ or -");
    }
    const where = "questions." + id;
    const question = body.questions[id];
    if (!plainObject(question)) throw new Error(where + " must be an object");
    onlyFields(question, QUESTION_FIELDS, where);
    if (!["noul", "choice", "score"].includes(question.type)) throw new Error(where + ".type must be noul, choice, or score");
    if (question.instructions === undefined || question.instructions === null) throw new Error(where + ".instructions is required");
    validateText(question.instructions, where + ".instructions");
    validateCriteria(question, where);
  }
  return ids.length;
}

function upstreamModel(ctx) {
  const model = String(ctx.upstreamModel || ctx.model || "").trim();
  if (!MODELS.includes(model)) {
    throw new Error("unsupported Gemini Decisions model; map aliases to " + MODELS.join(" or "));
  }
  return model;
}

function utf8ByteLength(text) {
  let bytes = 0;
  for (let i = 0; i < text.length; i++) {
    const code = text.charCodeAt(i);
    if (code < 0x80) bytes += 1;
    else if (code < 0x800) bytes += 2;
    else if (code >= 0xd800 && code <= 0xdbff) {
      bytes += 4;
      i++;
    } else bytes += 3;
  }
  return bytes;
}

function viaGateway(ctx) {
  return Boolean(ctx.upstream && ctx.upstream.kind === "new_api");
}

export const native = {
  decisions: function (ctx) {
    if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
    const body = ctx.body.value;
    validateRequest(body);
    return { kind: "submit", model: body.model, action: ACTION, requestBody: body };
  },
  // The answers, usage and prompt_feedback reach the client unchanged.
  decided: function (ctx, task) {
    if (!plainObject(task.data)) {
      return { __status: 502, __body: { error: { code: 502, message: "Gemini Decisions response is not a JSON object", status: "UNAVAILABLE" } } };
    }
    return task.data;
  },
  // The host passes a sanitized message and, for an upstream HTTP failure, its
  // status and Retry-After; the raw upstream body never reaches this hook.
  error: function (ctx, error) {
    const upstream = plainObject(error.upstream) ? error.upstream : null;
    const status = upstream && Number.isInteger(upstream.status) ? upstream.status : error.httpStatus;
    const body = { error: { code: status, message: error.message, status: GOOGLE_STATUS[status] || "UNKNOWN" } };
    if (!upstream || status < 400 || status > 599) return body;
    const reply = { __status: status, __body: body };
    if (typeof upstream.retryAfter === "string" && upstream.retryAfter) reply.__headers = { "Retry-After": upstream.retryAfter };
    return reply;
  },
};

export function buildSubmitRequest(ctx) {
  const req = ctx.requestBody || {};
  validateRequest(req);
  const body = { model: upstreamModel(ctx), input: req.input, questions: req.questions };
  // The channel may hold the service root or its /v1beta address.
  const base = String(ctx.baseUrl || "")
    .trim()
    .replace(/\/+$/, "")
    .replace(/\/v1beta$/, "");
  const headers = { "Content-Type": "application/json", Accept: "application/json" };
  if (viaGateway(ctx)) headers.Authorization = "Bearer " + ctx.apiKey;
  else headers["x-goog-api-key"] = ctx.apiKey;
  return {
    url: base + (viaGateway(ctx) ? "/" + PLUGIN_KEY : "") + "/v1beta/decisions",
    method: "POST",
    headers: headers,
    body: body,
    action: ACTION,
  };
}

// The host calls this only for 2xx replies. Usage is checked at completion so
// that a reply Google has already billed keeps its reservation instead of a refund.
export function parseSubmitResponse(ctx, resp) {
  if (!plainObject(resp.body)) throw new Error("Gemini Decisions response is not a JSON object");
  if (!ctx.publicTaskId) throw new Error("missing gateway request ID");
  return { taskId: ctx.publicTaskId, taskData: resp.body, immediate: { status: "SUCCESS", progress: "100%" } };
}

export function extractUsage(ctx) {
  const req = ctx.requestBody || {};
  const questionCount = validateRequest(req);
  upstreamModel(ctx);
  // A legacy per-call price takes no token multiplier.
  if (ctx.usagePurpose === "billing_ratios") return null;
  const bytes = utf8ByteLength(JSON.stringify({ input: req.input, questions: req.questions }));
  const reserved = bytes + RESERVE_BASE_TOKENS + RESERVE_TOKENS_PER_QUESTION * questionCount;
  return { input_tokens: Math.min(MAX_INPUT_TOKENS, reserved) };
}

// A missing or out-of-range count fails here, which keeps the reservation;
// settling it to zero would bill nothing for a request Google charged.
export function extractUsageOnComplete(ctx, result, body) {
  const usage = plainObject(body) && plainObject(body.usage) ? body.usage : null;
  if (!usage) throw new Error("Gemini Decisions token usage is missing");
  const tokens = usage.total_input_tokens;
  if (!Number.isInteger(tokens) || tokens < 0 || tokens > MAX_INPUT_TOKENS) {
    throw new Error("Gemini Decisions input token usage is invalid");
  }
  return { input_tokens: tokens };
}

// Task Plugin v1 requires the query hooks; Decisions has no tasks to query.
export function buildQueryRequest() {
  throw new Error("Gemini Decisions has no task retrieval endpoint");
}

export function parseTaskResult() {
  return { status: "UNKNOWN", reason: "Gemini Decisions has no asynchronous tasks" };
}
