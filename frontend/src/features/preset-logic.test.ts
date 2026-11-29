import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { test } from "node:test";
import { gunzipSync } from "node:zlib";
import { translate } from "../lib/i18n.ts";
import {
  canRemovePresetModel,
  countModelsByLine,
  filterModelsByLine,
  matchesPresetQuery,
  parseManualModelInput,
  presetLineRoutes,
  presetNameSource,
  validateNewApiKey,
  type PresetLine,
} from "./preset-logic.ts";

test("the custom-endpoint preset is named in the interface language, vendor names are not", () => {
  const compatible = { presetId: "openai-compatible", name: "OpenAI Compatible" };
  const deepseek = { presetId: "deepseek", name: "DeepSeek" };

  assert.equal(translate(presetNameSource(compatible), "zh-CN"), "OpenAI 兼容");
  assert.equal(translate(presetNameSource(compatible), "en"), "OpenAI Compatible");
  assert.equal(translate(presetNameSource(deepseek), "zh-CN"), "DeepSeek");
  assert.equal(translate(presetNameSource(deepseek), "en"), "DeepSeek");

  assert.equal(matchesPresetQuery(compatible, "openai compatible"), true);
  assert.equal(matchesPresetQuery(compatible, "兼容"), true);
});

test("matchesPresetQuery matches display name, id, Chinese aliases, and group labels", () => {
  const zhipu = { presetId: "zhipu", name: "Zhipu GLM", group: "subscription" };
  const deepseek = { presetId: "deepseek", name: "DeepSeek", group: "metered" };

  assert.equal(matchesPresetQuery(zhipu, ""), true);
  assert.equal(matchesPresetQuery(zhipu, "智谱"), true);
  assert.equal(matchesPresetQuery(zhipu, "zhipu coding"), true);
  assert.equal(matchesPresetQuery(zhipu, "deepseek"), false);
  assert.equal(matchesPresetQuery(deepseek, "深度求索"), true);
  assert.equal(matchesPresetQuery(deepseek, "按量"), true);
});

test("validateNewApiKey blocks empty and duplicate keys", () => {
  assert.equal(validateNewApiKey("   ", []), "empty");
  assert.equal(validateNewApiKey("sk-one", ["sk-one", "sk-two"]), "duplicate");
  assert.equal(validateNewApiKey(" sk-one ", ["sk-one"]), "duplicate");
  assert.equal(validateNewApiKey("sk-three", ["sk-one"]), null);
});

test("parseManualModelInput splits commas/newlines, trims, and deduplicates", () => {
  assert.deepEqual(
    parseManualModelInput(" Hermes-3-Llama-3.1-70B, deepseek-chat \n Hermes-3-Llama-3.1-70B "),
    ["Hermes-3-Llama-3.1-70B", "deepseek-chat"],
  );
  assert.deepEqual(parseManualModelInput(" , \n  "), []);
});

test("canRemovePresetModel blocks deleting the last model on openai-compatibility", () => {
  assert.equal(canRemovePresetModel("openai-compatibility", 1), false);
  assert.equal(canRemovePresetModel("openai-compatibility", 2), true);
  assert.equal(canRemovePresetModel("claude-api-key", 1), true);
});

test("presetLineRoutes exposes 3 routes for Command Code and 0 for single-route presets", () => {
  const deepseekRoutes = presetLineRoutes(
    { partition: "openai-compatibility", extraRoutes: [] },
    "https://api.deepseek.com/v1",
  );
  assert.deepEqual(deepseekRoutes, []);

  const ccRoutes = presetLineRoutes(
    {
      partition: "openai-compatibility",
      extraRoutes: [
        {
          partition: "claude-api-key",
          baseUrl: "https://api.commandcode.ai/provider",
          lines: ["/messages"],
        },
      ],
    },
    "https://api.commandcode.ai/provider/v1",
  );
  assert.deepEqual(
    ccRoutes.map((r) => ({ line: r.line, label: r.label, baseUrl: r.baseUrl, path: r.path })),
    [
      {
        line: "/chat/completions",
        label: "Chat",
        baseUrl: "https://api.commandcode.ai/provider/v1",
        path: "/v1/chat/completions",
      },
      {
        line: "/responses",
        label: "Responses",
        baseUrl: "https://api.commandcode.ai/provider/v1",
        path: "/v1/responses",
      },
      {
        line: "/messages",
        label: "Anthropic Messages",
        baseUrl: "https://api.commandcode.ai/provider",
        path: "/v1/messages",
      },
    ],
  );
});

test("filterModelsByLine filters Command Code 105 built-in models accurately per route", () => {
  const gzPath = resolve(import.meta.dirname, "../../../internal/presets/endpoints.json.gz");
  const snapshot = JSON.parse(gunzipSync(readFileSync(gzPath)).toString("utf8")) as {
    providers: Record<string, { models: { id: string; lines: PresetLine[] }[] }>;
  };
  const entries = snapshot.providers["command-code"].models;
  const models = entries.map((m) => m.id);
  const modelLines = Object.fromEntries(entries.map((m) => [m.id, m.lines]));

  assert.equal(models.length, 105);
  assert.equal(countModelsByLine(models, modelLines, "/chat/completions"), 93);
  assert.equal(countModelsByLine(models, modelLines, "/responses"), 79);
  assert.equal(countModelsByLine(models, modelLines, "/messages"), 16);

  const chatModels = filterModelsByLine(models, modelLines, "/chat/completions");
  const responsesModels = filterModelsByLine(models, modelLines, "/responses");
  const messagesModels = filterModelsByLine(models, modelLines, "/messages");

  // Messages-only models must not appear on Chat or Responses
  const messagesOnly = entries.find((m) => m.lines.length === 1 && m.lines[0] === "/messages")!.id;
  assert.equal(messagesModels.includes(messagesOnly), true);
  assert.equal(chatModels.includes(messagesOnly), false);
  assert.equal(responsesModels.includes(messagesOnly), false);

  // Chat-only models must not appear on Responses or Messages
  const chatOnly = entries.find((m) => m.lines.length === 1 && m.lines[0] === "/chat/completions")!.id;
  assert.equal(chatModels.includes(chatOnly), true);
  assert.equal(responsesModels.includes(chatOnly), false);
  assert.equal(messagesModels.includes(chatOnly), false);

  // Single-route presets (selectedLine = null) keep all models unchanged
  assert.deepEqual(filterModelsByLine(models, undefined, null), models);
});
