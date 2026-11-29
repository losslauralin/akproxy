import {
  EyeIcon,
  EyeSlashIcon,
  KeyIcon,
  LockSimpleIcon,
  MagnifyingGlassIcon,
  PlusIcon,
} from "@phosphor-icons/react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FC, type FormEvent, useMemo, useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardPanel } from "@/components/ui/card";
import {
  Combobox,
  ComboboxEmpty,
  ComboboxGroup,
  ComboboxGroupLabel,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
  ComboboxPopup,
  ComboboxSeparator,
} from "@/components/ui/combobox";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectItem,
  SelectPopup,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { toastManager } from "@/components/ui/toast";
import {
  type BaseUrlIssue,
  baseUrlIssueMessage,
  checkBaseUrl,
  matchesPresetQuery,
  normalizeBaseUrl,
  parseManualModelInput,
  presetIcon,
  presetLineRoutes,
  presetNameSource,
  validateNewApiKey,
} from "@/features/preset-meta";
import { PresetVendorCard } from "@/features/preset-vendor-card";
import {
  api,
  errorText,
  type PresetCard,
  type PresetInfo,
  type PresetLine,
} from "@/lib/desktop";
import { cn } from "@/lib/utils";
import { usePresentation } from "@/presentation";
import { queryKeys } from "@/requests/keys";

export const ApiKeyPresetsPage: FC = () => {
  const { t, locale } = usePresentation();
  const client = useQueryClient();

  const catalogQuery = useQuery({
    queryKey: queryKeys.presets.catalog(),
    queryFn: api.presetCatalog,
    staleTime: Infinity,
  });

  const cardsQuery = useQuery({
    queryKey: queryKeys.presets.cards(),
    queryFn: api.presetCards,
  });

  const catalog = catalogQuery.data ?? [];
  const cards = cardsQuery.data ?? [];

  const catalogById = useMemo(
    () => new Map(catalog.map((item) => [item.presetId, item])),
    [catalog],
  );
  const cardsById = useMemo(
    () => new Map(cards.map((card) => [card.presetId, card])),
    [cards],
  );

  const [selectedPresetId, setSelectedPresetId] = useState<string>("");
  const [comboboxOpen, setComboboxOpen] = useState(false);
  const [searchInput, setSearchInput] = useState("");
  const [selectedVariantId, setSelectedVariantId] = useState<string>("");
  const [selectedAddLine, setSelectedAddLine] = useState<PresetLine | null>(null);
  const [apiKeyInput, setApiKeyInput] = useState("");
  const [baseUrlInput, setBaseUrlInput] = useState("");
  const [showInputKey, setShowInputKey] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [needsManualModels, setNeedsManualModels] = useState(false);
  const [manualModelsInput, setManualModelsInput] = useState("");

  const effectivePresetId = selectedPresetId || catalog[0]?.presetId || "";
  const selectedPreset: PresetInfo | undefined = catalogById.get(effectivePresetId);
  const existingCard: PresetCard | undefined = selectedPreset
    ? cardsById.get(selectedPreset.presetId)
    : undefined;

  const activeVariant = useMemo(() => {
    if (!selectedPreset) return undefined;
    if (existingCard) {
      return (
        selectedPreset.variants.find((item) => item.id === existingCard.variantId) ??
        selectedPreset.variants.find((item) => item.baseUrl === existingCard.baseUrl) ??
        selectedPreset.variants[0]
      );
    }
    return (
      selectedPreset.variants.find((item) => item.id === selectedVariantId) ??
      selectedPreset.variants[0]
    );
  }, [selectedPreset, existingCard, selectedVariantId]);

  const filteredSubscription = useMemo(
    () =>
      catalog.filter(
        (item) => item.group === "subscription" && matchesPresetQuery(item, searchInput),
      ),
    [catalog, searchInput],
  );

  const filteredMetered = useMemo(
    () =>
      catalog.filter(
        (item) => item.group === "metered" && matchesPresetQuery(item, searchInput),
      ),
    [catalog, searchInput],
  );

  const addRoutes = useMemo(
    () =>
      selectedPreset && activeVariant
        ? presetLineRoutes(selectedPreset, activeVariant.baseUrl)
        : [],
    [selectedPreset, activeVariant],
  );
  const activeAddRoute =
    addRoutes.length > 0
      ? (addRoutes.find((item) => item.line === selectedAddLine) ?? addRoutes[0])
      : null;
  const addEndpointBaseUrl = activeAddRoute
    ? activeAddRoute.baseUrl
    : (activeVariant?.baseUrl ?? "");

  const userUrl = selectedPreset?.userUrl === true;

  function selectPreset(preset: PresetInfo) {
    setSelectedPresetId(preset.presetId);
    setSelectedVariantId(preset.variants[0]?.id ?? "");
    setSelectedAddLine(null);
    setSearchInput("");
    setComboboxOpen(false);
    setFormError(null);
    setNeedsManualModels(false);
    setManualModelsInput("");
    setBaseUrlInput("");
  }

  function baseUrlIssueText(issue: BaseUrlIssue): string {
    return t(baseUrlIssueMessage(issue));
  }

  const submitPreset = useMutation({
    mutationFn: async () => {
      if (!selectedPreset || !activeVariant) {
        throw new Error("没有这个预设");
      }
      const trimmedKey = apiKeyInput.trim();
      const issue = validateNewApiKey(trimmedKey, existingCard?.apiKeys ?? []);
      if (issue === "empty") {
        throw new Error("API key 不能为空");
      }
      if (issue === "duplicate") {
        throw new Error("同一厂商的 API key 不能重复");
      }

      const endpoint = selectedPreset.userUrl
        ? normalizeBaseUrl(baseUrlInput)
        : activeVariant.baseUrl;
      if (selectedPreset.userUrl && !existingCard) {
        const issue = checkBaseUrl(baseUrlInput);
        if (issue) {
          throw new Error(baseUrlIssueText(issue));
        }
      }

      if (existingCard) {
        await api.savePreset({
          ...existingCard,
          apiKeys: [...existingCard.apiKeys, trimmedKey],
        });
        return { mode: "append" as const, name: selectedPreset.name };
      }

      let models: string[] = [];
      if (needsManualModels) {
        models = parseManualModelInput(manualModelsInput);
        if (models.length === 0) {
          throw new Error("至少输入一个模型 ID");
        }
      } else {
        if (!selectedPreset.userUrl) {
          try {
            models = await api.presetModels(selectedPreset.presetId, activeVariant.id);
          } catch {
            models = [];
          }
        }

        if (models.length === 0) {
          try {
            models = await api.probePresetModels(
              selectedPreset.presetId,
              activeVariant.id,
              trimmedKey,
              endpoint,
            );
          } catch (probeError) {
            setNeedsManualModels(true);
            throw new Error(
              `${t("该预设没有内置模型清单，在线拉取也未返回可用模型，请手动输入至少一个模型 ID（逗号或换行分隔）后再添加。")} (${errorText(probeError, locale)})`,
            );
          }
          if (models.length === 0) {
            setNeedsManualModels(true);
            throw new Error(
              t("该预设没有内置模型清单，在线拉取也未返回可用模型，请手动输入至少一个模型 ID（逗号或换行分隔）后再添加。"),
            );
          }
        }
      }

      await api.savePreset({
        presetId: selectedPreset.presetId,
        variantId: activeVariant.id,
        baseUrl: endpoint,
        apiKeys: [trimmedKey],
        models,
      });
      return { mode: "create" as const, name: selectedPreset.name };
    },
    onSuccess: async (result) => {
      setApiKeyInput("");
      setFormError(null);
      setNeedsManualModels(false);
      setManualModelsInput("");
      await Promise.all([
        client.invalidateQueries({ queryKey: queryKeys.presets.cards() }),
        client.invalidateQueries({ queryKey: queryKeys.home.all() }),
        client.invalidateQueries({ queryKey: ["status"] }),
      ]);
      toastManager.add({
        title:
          result.mode === "append"
            ? t("已追加 API key")
            : t("已添加 {name}", { name: result.name }),
        type: "success",
      });
    },
    onError: (error) => {
      const message = errorText(error, locale);
      setFormError(message);
      if (
        !message.includes("API key") &&
        !message.includes("模型 ID") &&
        !message.includes("内置模型清单") &&
        !message.includes("端点地址")
      ) {
        toastManager.add({ title: message, type: "error" });
      }
      void client.invalidateQueries({ queryKey: queryKeys.presets.cards() });
    },
  });

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    if (!selectedPreset || !activeVariant) return;
    const issue = validateNewApiKey(apiKeyInput, existingCard?.apiKeys ?? []);
    if (issue === "empty") {
      setFormError(t("API key 不能为空"));
      return;
    }
    if (issue === "duplicate") {
      setFormError(t("同一厂商的 API key 不能重复"));
      return;
    }
    if (selectedPreset.userUrl && !existingCard) {
      const addressIssue = checkBaseUrl(baseUrlInput);
      if (addressIssue) {
        setFormError(baseUrlIssueText(addressIssue));
        return;
      }
    }
    if (needsManualModels && parseManualModelInput(manualModelsInput).length === 0) {
      setFormError(t("至少输入一个模型 ID"));
      return;
    }
    setFormError(null);
    submitPreset.mutate();
  }

  return (
    <section className="flex min-w-0 flex-1 flex-col gap-6">
      <div>
        <h1 className="text-xl font-semibold">{t("API key")}</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          {t(
            "选择内置预设厂商并填写 API key，写入后立即生效，运行中自动热重载。中转或自建网关请选「OpenAI 兼容」并填写端点地址。",
          )}
        </p>
      </div>

      {/* Top Add Area */}
      <Card>
        <CardPanel className="p-4">
          <form onSubmit={handleSubmit} className="flex flex-col gap-4">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Field className="min-w-0">
                <FieldLabel>{t("选择预设厂商")}</FieldLabel>
                <Combobox<PresetInfo>
                  items={catalog}
                  open={comboboxOpen}
                  onOpenChange={(nextOpen) => {
                    setComboboxOpen(nextOpen);
                    setSearchInput("");
                  }}
                  value={selectedPreset ?? null}
                  inputValue={comboboxOpen ? searchInput : (selectedPreset?.name ?? "")}
                  itemToStringLabel={(item) => item?.name ?? ""}
                  itemToStringValue={(item) => item?.presetId ?? ""}
                  isItemEqualToValue={(a, b) => a.presetId === b.presetId}
                  filter={null}
                  onInputValueChange={(nextValue, details) => {
                    if (details.reason === "input-change" || details.reason === "input-clear") {
                      setSearchInput(nextValue);
                    }
                  }}
                  onValueChange={(nextPreset) => {
                    if (nextPreset) {
                      selectPreset(nextPreset);
                    }
                  }}
                >
                  <ComboboxInput
                    placeholder={t("搜索厂商名称、ID 或中文名…")}
                    startAddon={<MagnifyingGlassIcon size={15} />}
                    showClear={comboboxOpen && searchInput.length > 0}
                  />
                  <ComboboxPopup>
                    <ComboboxList>
                      {filteredSubscription.length > 0 ? (
                        <ComboboxGroup>
                          <ComboboxGroupLabel>
                            {t("订阅 / 套餐")} ({filteredSubscription.length})
                          </ComboboxGroupLabel>
                          {filteredSubscription.map((preset) => {
                            const Icon = presetIcon(preset.presetId);
                            const added = cardsById.has(preset.presetId);
                            return (
                              <ComboboxItem key={preset.presetId} value={preset}>
                                <div className="flex items-center justify-between gap-2">
                                  <span className="flex min-w-0 items-center gap-2">
                                    <Icon size={16} />
                                    <span className="truncate">{t(presetNameSource(preset))}</span>
                                  </span>
                                  {added ? (
                                    <Badge variant="secondary" size="sm">
                                      {t("已添加")}
                                    </Badge>
                                  ) : null}
                                </div>
                              </ComboboxItem>
                            );
                          })}
                        </ComboboxGroup>
                      ) : null}
                      {filteredSubscription.length > 0 && filteredMetered.length > 0 ? (
                        <ComboboxSeparator />
                      ) : null}
                      {filteredMetered.length > 0 ? (
                        <ComboboxGroup>
                          <ComboboxGroupLabel>
                            {t("按量厂商")} ({filteredMetered.length})
                          </ComboboxGroupLabel>
                          {filteredMetered.map((preset) => {
                            const Icon = presetIcon(preset.presetId);
                            const added = cardsById.has(preset.presetId);
                            return (
                              <ComboboxItem key={preset.presetId} value={preset}>
                                <div className="flex items-center justify-between gap-2">
                                  <span className="flex min-w-0 items-center gap-2">
                                    <Icon size={16} />
                                    <span className="truncate">{t(presetNameSource(preset))}</span>
                                  </span>
                                  {added ? (
                                    <Badge variant="secondary" size="sm">
                                      {t("已添加")}
                                    </Badge>
                                  ) : null}
                                </div>
                              </ComboboxItem>
                            );
                          })}
                        </ComboboxGroup>
                      ) : null}
                      {filteredSubscription.length === 0 && filteredMetered.length === 0 ? (
                        <ComboboxEmpty>{t("没有匹配的预设厂商")}</ComboboxEmpty>
                      ) : null}
                    </ComboboxList>
                  </ComboboxPopup>
                </Combobox>
              </Field>

              {selectedPreset && selectedPreset.variants.length > 1 ? (
                <Field className="min-w-0">
                  <FieldLabel>{t("区域 / 套餐")}</FieldLabel>
                  <Select
                    disabled={!!existingCard || submitPreset.isPending}
                    value={activeVariant?.id ?? ""}
                    onValueChange={(value) => {
                      if (typeof value === "string") {
                        setSelectedVariantId(value);
                        setNeedsManualModels(false);
                        setManualModelsInput("");
                        setFormError(null);
                      }
                    }}
                  >
                    <SelectTrigger>
                      <SelectValue>{activeVariant?.name ?? ""}</SelectValue>
                    </SelectTrigger>
                    <SelectPopup>
                      {selectedPreset.variants.map((variant) => (
                        <SelectItem key={variant.id} value={variant.id}>
                          {variant.name}
                        </SelectItem>
                      ))}
                    </SelectPopup>
                  </Select>
                </Field>
              ) : userUrl ? (
                <Field className="min-w-0 sm:col-span-2">
                  <FieldLabel>{t("端点地址")}</FieldLabel>
                  <div className="flex items-center gap-2">
                    <Input
                      type="url"
                      inputMode="url"
                      spellCheck={false}
                      className="flex-1 font-mono"
                      value={baseUrlInput}
                      placeholder="https://relay.example.com/v1"
                      disabled={!!existingCard || submitPreset.isPending}
                      aria-invalid={formError?.includes("端点地址") ? true : undefined}
                      onChange={(event) => {
                        setBaseUrlInput(event.target.value);
                        if (formError) setFormError(null);
                      }}
                    />
                    <Badge variant="outline" size="sm" className="shrink-0">
                      {t("OpenAI 兼容")}
                    </Badge>
                  </div>
                  <FieldDescription>
                    {existingCard
                      ? t("已添加的卡片请在上方卡片里修改端点地址。")
                      : t(
                          "填写上游的 OpenAI 兼容端点，例如 https://relay.example.com/v1。支持 http 与本机、内网地址；末尾斜杠会自动去掉。",
                        )}
                  </FieldDescription>
                </Field>
              ) : (
                <Field className="min-w-0 sm:col-span-2">
                  <FieldLabel>{t("固定端点")}</FieldLabel>
                  <div
                    className="flex min-h-8 w-full min-w-0 flex-wrap items-center gap-2 rounded-lg border bg-muted/40 px-3 py-1.5 text-xs text-muted-foreground"
                    data-slot="preset-add-readonly-endpoint"
                    data-endpoint-base={addEndpointBaseUrl}
                    data-endpoint-path={activeAddRoute?.path ?? ""}
                  >
                    <LockSimpleIcon size={13} className="shrink-0" aria-hidden="true" />
                    <span
                      className="min-w-0 break-all font-mono leading-4"
                      title={addEndpointBaseUrl}
                    >
                      {addEndpointBaseUrl}
                    </span>
                    {activeAddRoute ? (
                      <Badge
                        variant="outline"
                        size="sm"
                        className="max-w-full font-mono text-[11px]"
                      >
                        {activeAddRoute.path}
                      </Badge>
                    ) : null}
                    <Badge variant="outline" size="sm">
                      {t("只读")}
                    </Badge>
                  </div>
                </Field>
              )}
            </div>

            {addRoutes.length > 0 && activeAddRoute ? (
              <Field>
                <FieldLabel>{t("上游线路")}</FieldLabel>
                <div
                  role="tablist"
                  aria-label={t("上游线路")}
                  className="inline-flex w-fit flex-wrap items-center gap-1 rounded-lg bg-muted p-1"
                >
                  {addRoutes.map((route) => {
                    const active = route.line === activeAddRoute.line;
                    return (
                      <button
                        key={route.line}
                        type="button"
                        role="tab"
                        aria-selected={active}
                        className={cn(
                          "inline-flex cursor-pointer items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors",
                          active
                            ? "bg-background text-foreground shadow-xs"
                            : "text-muted-foreground hover:text-foreground",
                        )}
                        onClick={() => setSelectedAddLine(route.line)}
                      >
                        {route.label}
                      </button>
                    );
                  })}
                </div>
              </Field>
            ) : null}

            {selectedPreset && selectedPreset.variants.length > 1 ? (
              <div className="flex min-w-0 items-center gap-2 rounded-lg border bg-muted/40 px-3 py-1.5 text-xs text-muted-foreground">
                <LockSimpleIcon size={13} className="shrink-0" aria-hidden="true" />
                <span className="shrink-0">{t("固定端点")}:</span>
                <span className="min-w-0 flex-1 truncate font-mono" title={addEndpointBaseUrl}>
                  {addEndpointBaseUrl}
                </span>
                <Badge variant="outline" size="sm">
                  {t("只读")}
                </Badge>
              </div>
            ) : null}

            <Field>
              <FieldLabel>API key</FieldLabel>
              <div className="flex items-center gap-2">
                <div className="relative flex-1">
                  <Input
                    type={showInputKey ? "text" : "password"}
                    value={apiKeyInput}
                    placeholder={t("输入 API key")}
                    disabled={submitPreset.isPending || !selectedPreset}
                    aria-invalid={formError ? true : undefined}
                    onChange={(event) => {
                      setApiKeyInput(event.target.value);
                      if (formError) setFormError(null);
                    }}
                  />
                </div>
                <Button
                  type="button"
                  variant="outline"
                  size="icon"
                  aria-label={showInputKey ? t("隐藏 API key") : t("显示 API key")}
                  aria-pressed={showInputKey}
                  onClick={() => setShowInputKey((value) => !value)}
                >
                  {showInputKey ? <EyeIcon size={16} /> : <EyeSlashIcon size={16} />}
                </Button>
                <Button
                  type="submit"
                  loading={submitPreset.isPending}
                  disabled={!selectedPreset}
                >
                  <PlusIcon size={16} />
                  {existingCard ? t("追加密钥") : t("添加")}
                </Button>
              </div>
              {existingCard ? (
                <FieldDescription>
                  {t("该厂商已添加，提交后会把这把新 key 追加到下方卡片中。")}
                </FieldDescription>
              ) : null}
            </Field>

            {needsManualModels ? (
              <Field>
                <FieldLabel>{t("初始模型 ID")}</FieldLabel>
                <Input
                  type="text"
                  className="font-mono"
                  value={manualModelsInput}
                  placeholder={t("例如：Hermes-3-Llama-3.1-70B")}
                  disabled={submitPreset.isPending}
                  onChange={(event) => {
                    setManualModelsInput(event.target.value);
                    if (formError) setFormError(null);
                  }}
                />
              </Field>
            ) : null}

            {formError ? (
              <p role="alert" className="text-xs text-destructive-foreground">
                {formError}
              </p>
            ) : null}
          </form>
        </CardPanel>
      </Card>

      {/* Added Vendor Cards List */}
      {cardsQuery.isError || catalogQuery.isError ? (
        <div role="alert" className="flex flex-col items-start gap-3 rounded-xl border p-4">
          <p className="text-sm">
            {errorText(cardsQuery.error ?? catalogQuery.error, locale)}
          </p>
          <Button
            variant="outline"
            onClick={() => {
              void catalogQuery.refetch();
              void cardsQuery.refetch();
            }}
          >
            {t("重试")}
          </Button>
        </div>
      ) : cardsQuery.isLoading || catalogQuery.isLoading ? (
        <p className="text-sm text-muted-foreground">{t("正在读取预设…")}</p>
      ) : cards.length === 0 ? (
        <Empty className="flex-1">
          <EmptyHeader>
            <EmptyMedia>
              <KeyIcon size={36} weight="duotone" />
            </EmptyMedia>
            <EmptyTitle>{t("还没有已添加的预设厂商")}</EmptyTitle>
            <EmptyDescription>
              {t("从上方 {count} 项内置预设中选择厂商并填写 API key，即可直接接入本机代理。", {
                count: catalog.length || 35,
              })}
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <div className="flex flex-col gap-4">
          {cards.map((card) => {
            const preset = catalogById.get(card.presetId);
            if (!preset) return null;
            return <PresetVendorCard key={card.presetId} preset={preset} card={card} />;
          })}
        </div>
      )}
    </section>
  );
};
