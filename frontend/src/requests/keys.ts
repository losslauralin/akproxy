export const queryKeys = {
  home: {
    all: () => ["home"] as const,
    snapshot: () => ["home", "snapshot"] as const,
    models: (address: string | null) => ["home", "models", address] as const,
  },
  presets: {
    all: () => ["presets"] as const,
    catalog: () => ["presets", "catalog"] as const,
    cards: () => ["presets", "cards"] as const,
    models: (presetId: string, variantId: string) => ["presets", "models", presetId, variantId] as const,
  },
};
