export type PresetLine = "/chat/completions" | "/responses" | "/messages";

export type PresetLineRoute = {
  line: PresetLine;
  label: string;
  path: string;
  baseUrl: string;
  partition: "openai-compatibility" | "claude-api-key";
};

const searchAliases: Record<string, string[]> = {
  "kimi-code": ["月之暗面", "moonshot", "kimi", "coding", "国际"],
  "kimi-code-cn": ["月之暗面", "moonshot", "kimi", "coding", "中国", "国内"],
  "qwen-token-plan": ["通义千问", "千问", "阿里", "dashscope", "套餐"],
  "bailian-token-plan": ["百炼", "阿里", "通义", "千问", "中国", "北京"],
  "alibaba-token-plan": ["阿里云", "国际", "通义", "千问", "新加坡"],
  "qwencloud-token-plan": ["通义千问", "千问云", "阿里", "国际"],
  zhipu: ["智谱", "智谱清言", "glm", "bigmodel", "coding plan"],
  zai: ["智谱", "智谱国际", "z.ai", "glm", "coding plan"],
  minimax: ["稀宇", "海螺", "minimax", "国际"],
  "minimax-cn": ["稀宇", "海螺", "minimax", "中国", "国内"],
  stepfun: ["阶跃星辰", "阶跃", "step", "国际"],
  "stepfun-cn": ["阶跃星辰", "阶跃", "step", "中国", "国内"],
  xiaomi: ["小米", "mimo", "米莫", "中国", "新加坡", "欧洲"],
  "baidu-qianfan": ["百度", "千帆", "文心", "baidu", "qianfan"],
  "tencent-cloud": ["腾讯", "腾讯云", "混元", "hunyuan", "tokenhub"],
  huaweicloud: ["华为", "华为云", "盘古", "maas", "modelarts"],
  volcengine: ["火山引擎", "字节", "字节跳动", "豆包", "方舟", "doubao", "ark"],
  longcat: ["美团", "龙猫", "longcat"],
  "opencode-go": ["opencode", "go"],
  clinepass: ["cline", "cline-pass"],
  "command-code": ["command", "code", "commandcode", "cc", "relay", "多线路"],
  anthropic: ["claude", "anthropic", "克劳德"],
  openai: ["chatgpt", "gpt", "openai"],
  google: ["gemini", "谷歌", "google"],
  deepseek: ["深度求索", "deepseek", "ds"],
  xai: ["grok", "xai", "x.ai"],
  moonshot: ["月之暗面", "kimi", "moonshot", "国际"],
  "moonshot-cn": ["月之暗面", "kimi", "moonshot", "中国", "国内"],
  qwen: ["通义千问", "千问", "阿里", "dashscope", "国际"],
  "qwen-cn": ["通义千问", "千问", "阿里", "dashscope", "中国", "国内"],
  mistral: ["mistral", "米斯特拉尔"],
  groq: ["groq"],
  "ollama-cloud": ["ollama", "云端"],
  nous: ["nous", "hermes", "portal"],
};

export function presetSearchText(preset: { presetId: string; name: string; group: string }): string {
  const aliases = searchAliases[preset.presetId] ?? [];
  const groupText =
    preset.group === "subscription" ? "订阅 套餐 subscription plan" : "按量 metered pay as you go";
  return `${preset.name} ${preset.presetId} ${aliases.join(" ")} ${groupText}`.toLowerCase();
}

export function matchesPresetQuery(
  preset: { presetId: string; name: string; group: string },
  query: string,
): boolean {
  const tokens = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  if (tokens.length === 0) {
    return true;
  }
  const haystack = presetSearchText(preset);
  return tokens.every((token) => haystack.includes(token));
}

export function parseManualModelInput(raw: string): string[] {
  const parts = raw
    .split(/[\n,]+/)
    .map((item) => item.trim())
    .filter((item) => item.length > 0);
  return [...new Set(parts)];
}

export function validateNewApiKey(raw: string, existingKeys: string[]): "empty" | "duplicate" | null {
  const trimmed = raw.trim();
  if (!trimmed) {
    return "empty";
  }
  if (existingKeys.includes(trimmed)) {
    return "duplicate";
  }
  return null;
}

export function canRemovePresetModel(partition: string, modelCount: number): boolean {
  if (partition === "openai-compatibility" && modelCount <= 1) {
    return false;
  }
  return true;
}

/**
 * Returns the selectable upstream lines for a multi-route preset (e.g. Command Code).
 * Single-route presets (no extraRoutes) return an empty list so their UI stays unchanged.
 */
export function presetLineRoutes(
  preset: {
    partition: "openai-compatibility" | "claude-api-key";
    extraRoutes?: {
      partition: "openai-compatibility" | "claude-api-key";
      baseUrl: string;
      lines: PresetLine[];
    }[];
  },
  primaryBaseUrl: string,
): PresetLineRoute[] {
  const extraRoutes = preset.extraRoutes ?? [];
  if (extraRoutes.length === 0) {
    return [];
  }

  const routes: PresetLineRoute[] = [];
  if (preset.partition === "openai-compatibility") {
    routes.push(
      {
        line: "/chat/completions",
        label: "Chat",
        path: "/v1/chat/completions",
        baseUrl: primaryBaseUrl,
        partition: "openai-compatibility",
      },
      {
        line: "/responses",
        label: "Responses",
        path: "/v1/responses",
        baseUrl: primaryBaseUrl,
        partition: "openai-compatibility",
      },
    );
  }

  for (const extra of extraRoutes) {
    for (const line of extra.lines) {
      if (routes.some((item) => item.line === line)) {
        continue;
      }
      if (line === "/messages") {
        routes.push({
          line: "/messages",
          label: "Anthropic Messages",
          path: "/v1/messages",
          baseUrl: extra.baseUrl,
          partition: extra.partition,
        });
      } else if (line === "/chat/completions") {
        routes.push({
          line: "/chat/completions",
          label: "Chat",
          path: "/v1/chat/completions",
          baseUrl: extra.baseUrl,
          partition: extra.partition,
        });
      } else if (line === "/responses") {
        routes.push({
          line: "/responses",
          label: "Responses",
          path: "/v1/responses",
          baseUrl: extra.baseUrl,
          partition: extra.partition,
        });
      }
    }
  }

  return routes;
}

/**
 * Filters a preset's model list to only the models supported by the selected line.
 * When selectedLine is null (single-route preset), returns models unchanged.
 */
export function filterModelsByLine(
  models: string[],
  modelLines: Record<string, PresetLine[]> | undefined,
  selectedLine: PresetLine | null,
): string[] {
  if (!selectedLine) {
    return models;
  }
  return models.filter((modelId) => modelLines?.[modelId]?.includes(selectedLine) ?? false);
}

export function countModelsByLine(
  models: string[],
  modelLines: Record<string, PresetLine[]> | undefined,
  line: PresetLine,
): number {
  return filterModelsByLine(models, modelLines, line).length;
}
