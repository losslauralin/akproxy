import * as app from "../../bindings/akproxy/app";
import type {
  AppPrefs as WireAppPrefs,
  PresetCard as WirePresetCard,
  PresetInfo as WirePresetInfo,
  PresetRouteInfo as WirePresetRouteInfo,
  PresetVariantInfo as WirePresetVariantInfo,
  ServiceSettings as WireServiceSettings,
} from "../../bindings/akproxy/internal/desktop/models";
import type { Line as WireLine } from "../../bindings/akproxy/internal/presets/models";
import type { BuildInfo as WireBuildInfo, UpdatePrefsStatus as WireUpdatePrefsStatus } from "../../bindings/akproxy/models";
import { currentLocale, localizeErrorMessage, type Locale } from "@/lib/i18n";

export type AppPrefs = WireAppPrefs;

export type UpdatePrefsStatus = WireUpdatePrefsStatus;
export type BuildInfo = WireBuildInfo;

export type PresetLine = "/chat/completions" | "/responses" | "/messages";

export type PresetRouteInfo = {
  partition: "openai-compatibility" | "claude-api-key";
  baseUrl: string;
  lines: PresetLine[];
};

export type PresetVariantInfo = WirePresetVariantInfo;

export type PresetInfo = {
  presetId: string;
  name: string;
  group: "subscription" | "metered";
  partition: "openai-compatibility" | "claude-api-key";
  variants: PresetVariantInfo[];
  extraRoutes: PresetRouteInfo[];
  /** The user types this preset's endpoint; the page shows an address field. */
  userUrl: boolean;
};

export type PresetCard = {
  presetId: string;
  variantId: string;
  baseUrl: string;
  apiKeys: string[];
  models: string[];
  modelLines?: Record<string, PresetLine[]>;
};

export type ServiceSettings = {
  listenMode: "local" | "all" | "custom";
  customHost: string;
  port: number;
  clientApiKeys: string[];
  proxyUrl: string;
  routingStrategy: string;
  debug: boolean;
};

export type Account = {
  id: string;
  provider: string;
  label: string;
  needsReauthorization: boolean;
};

export type UsageWindow = {
  kind: string;
  used: number;
  resetsAt: string;
  durationSeconds: number;
};

export type AccountUsage = {
  id: string;
  plan: string;
  windows: UsageWindow[] | null;
  extra?: { amount: number; currency: string; kind: string } | null;
  resetCredits?: number | null;
  error: string;
};

export type Status = {
  running: boolean;
  action: "start" | "stop" | "restart";
  address: string;
  allInterfaces: boolean;
  restartRequired: boolean;
  savedAddress: string;
  error: string;
  loginActive: boolean;
};

export function rawErrorText(error: unknown): string {
  if (error instanceof Error && error.message) {
    return error.message;
  }
  if (typeof error === "string" && error) {
    return error;
  }
  return "操作失败";
}

export function errorText(error: unknown, locale: Locale = currentLocale()): string {
  return localizeErrorMessage(rawErrorText(error), locale);
}

export const api = {
  home: () => app.Home(),
  homeModels: async () => (await app.HomeModels()) ?? [],
  status: async (): Promise<Status> => {
    const status = await app.Status();
    if (status.action !== "start" && status.action !== "stop" && status.action !== "restart") {
      throw new Error("服务返回了未知的控制动作");
    }
    return { ...status, action: status.action };
  },
  service: async () => normalizeService(await app.ServiceSettings()),
  saveService: (input: ServiceSettings) => app.SaveService(input),
  start: () => app.Start(),
  stop: () => app.Stop(),
  restart: () => app.Restart(),
  login: (provider: string) => app.Login(provider),
  reauthorizeAccount: (id: string) => app.ReauthorizeAccount(id),
  cancelLogin: () => app.CancelLogin(),
  accounts: (page: string, signal?: AbortSignal) => {
    const request = app.Accounts(page);
    if (signal) {
      const abort = () => request.cancel();
      if (signal.aborted) {
        abort();
      } else {
        signal.addEventListener("abort", abort, { once: true });
      }
    }
    return request.then((rows) => rows ?? []);
  },
  accountUsage: async (page: string) => (await app.AccountUsage(page)) ?? [],
  deleteAccount: (id: string) => app.DeleteAccount(id),
  buildInfo: () => app.BuildInfo(),
  checkUpdates: () => app.CheckUpdates(),
  applyUpdate: () => app.ApplyUpdate(),
  updatePrefStatus: () => app.UpdatePrefStatus(),
  saveUpdatePrefs: (input: AppPrefs) => app.SaveUpdatePrefs(input),
  cliStatus: () => app.CLIStatus(),
  setCLIEnabled: (enabled: boolean) => app.SetCLIEnabled(enabled),
  setPresentation: (language: "zh-CN" | "en", dark: boolean) => app.SetPresentation(language, dark),
  downloadPendingUpdate: () => app.DownloadPendingUpdate(),
  presetCatalog: async (): Promise<PresetInfo[]> =>
    ((await app.PresetCatalog()) ?? []).map(normalizePresetInfo),
  presetCards: async (): Promise<PresetCard[]> =>
    ((await app.PresetCards()) ?? []).map(normalizePresetCard),
  presetModels: async (presetId: string, variantId: string): Promise<string[]> =>
    (await app.PresetModels(presetId, variantId)) ?? [],
  probePresetModels: async (
    presetId: string,
    variantId: string,
    apiKey: string,
    baseUrl: string,
  ): Promise<string[]> =>
    (await app.ProbePresetModels(presetId, variantId, apiKey, baseUrl)) ?? [],
  savePreset: (card: PresetCard) =>
    app.SavePreset({
      presetId: card.presetId,
      variantId: card.variantId,
      baseUrl: card.baseUrl,
      apiKeys: card.apiKeys,
      models: card.models,
      modelLines: card.modelLines as WirePresetCard["modelLines"],
    }),
  setPresetVariant: async (presetId: string, variantId: string): Promise<PresetCard> =>
    normalizePresetCard(await app.SetPresetVariant(presetId, variantId)),
  deletePreset: (presetId: string) => app.DeletePreset(presetId),
  refreshPresetModels: async (presetId: string): Promise<string[]> =>
    (await app.RefreshPresetModels(presetId)) ?? [],
};

function isPresetLine(value: string): value is PresetLine {
  return value === "/chat/completions" || value === "/responses" || value === "/messages";
}

function normalizeLines(lines?: (WireLine | string)[] | null): PresetLine[] {
  return (lines ?? []).filter((line): line is PresetLine => isPresetLine(String(line)));
}

function normalizeExtraRoute(route: WirePresetRouteInfo): PresetRouteInfo {
  return {
    partition: route.partition === "claude-api-key" ? "claude-api-key" : "openai-compatibility",
    baseUrl: route.baseUrl ?? "",
    lines: normalizeLines(route.lines),
  };
}

function normalizePresetInfo(item: WirePresetInfo): PresetInfo {
  return {
    presetId: item.presetId,
    name: item.name,
    group: item.group === "metered" ? "metered" : "subscription",
    partition: item.partition === "claude-api-key" ? "claude-api-key" : "openai-compatibility",
    variants: item.variants ?? [],
    extraRoutes: (item.extraRoutes ?? []).map(normalizeExtraRoute),
    userUrl: item.userUrl === true,
  };
}

function normalizePresetCard(card: WirePresetCard): PresetCard {
  let modelLines: Record<string, PresetLine[]> | undefined;
  if (card.modelLines) {
    const table: Record<string, PresetLine[]> = {};
    for (const [modelId, lines] of Object.entries(card.modelLines)) {
      const cleaned = normalizeLines(lines);
      if (cleaned.length > 0) {
        table[modelId] = cleaned;
      }
    }
    if (Object.keys(table).length > 0) {
      modelLines = table;
    }
  }
  return {
    presetId: card.presetId,
    variantId: card.variantId ?? "",
    baseUrl: card.baseUrl ?? "",
    apiKeys: card.apiKeys ?? [],
    models: card.models ?? [],
    modelLines,
  };
}

function normalizeService(input: WireServiceSettings): ServiceSettings {
  return {
    ...input,
    listenMode: input.listenMode === "all" || input.listenMode === "custom" ? input.listenMode : "local",
    customHost: input.customHost ?? "",
    clientApiKeys: input.clientApiKeys ?? [],
    proxyUrl: input.proxyUrl ?? "",
    routingStrategy: input.routingStrategy || "round-robin",
  };
}
