import {
  ArrowsClockwiseIcon,
  CopyIcon,
  EyeIcon,
  EyeSlashIcon,
  LockSimpleIcon,
  PlusIcon,
  TrashIcon,
  XIcon,
} from "@phosphor-icons/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Clipboard } from "@wailsio/runtime";
import { type FC, type FormEvent, useState } from "react";
import { maskClientKey } from "@/components/client-key-display";
import {
  AlertDialog,
  AlertDialogClose,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogPopup,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardHeader, CardPanel, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectItem,
  SelectPopup,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";
import { toastManager } from "@/components/ui/toast";
import {
  baseUrlIssueMessage,
  canRemovePresetModel,
  checkBaseUrl,
  countModelsByLine,
  filterModelsByLine,
  normalizeBaseUrl,
  presetIcon,
  presetLineRoutes,
  presetNameSource,
  validateNewApiKey,
} from "@/features/preset-meta";
import {
  api,
  errorText,
  type PresetCard,
  type PresetInfo,
  type PresetLine,
  type PresetVariantInfo,
} from "@/lib/desktop";
import { cn } from "@/lib/utils";
import { usePresentation } from "@/presentation";
import { queryKeys } from "@/requests/keys";

function resolveVariant(preset: PresetInfo, card: PresetCard): PresetVariantInfo | undefined {
  return (
    preset.variants.find((item) => item.id === card.variantId) ??
    preset.variants.find((item) => item.baseUrl === card.baseUrl) ??
    preset.variants[0]
  );
}

export const PresetVendorCard: FC<{
  preset: PresetInfo;
  card: PresetCard;
  initialLine?: PresetLine;
}> = ({ preset, card, initialLine }) => {
  const { t, locale } = usePresentation();
  const client = useQueryClient();
  const Icon = presetIcon(preset.presetId);
  const currentVariant = resolveVariant(preset, card);
  const hasVariants = preset.variants.length > 1;
  const userUrl = preset.userUrl === true;
  const noList = currentVariant?.noList === true;
  const onlyPrefix = currentVariant?.only ?? "";

  const routes = presetLineRoutes(preset, card.baseUrl);
  const [selectedLine, setSelectedLine] = useState<PresetLine | null>(() => {
    if (routes.length === 0) return null;
    if (initialLine && routes.some((item) => item.line === initialLine)) {
      return initialLine;
    }
    return routes[0].line;
  });
  const activeRoute =
    routes.length > 0
      ? (routes.find((item) => item.line === selectedLine) ?? routes[0])
      : null;
  const displayBaseUrl = activeRoute ? activeRoute.baseUrl : card.baseUrl;
  const visibleModels = filterModelsByLine(
    card.models,
    card.modelLines,
    activeRoute?.line ?? null,
  );

  const [revealedKeys, setRevealedKeys] = useState<Record<string, boolean>>({});
  const [newKeyInput, setNewKeyInput] = useState("");
  const [keyError, setKeyError] = useState<string | null>(null);
  const [endpointInput, setEndpointInput] = useState(card.baseUrl);
  const [endpointError, setEndpointError] = useState<string | null>(null);
  const [newModelInput, setNewModelInput] = useState("");
  const [modelError, setModelError] = useState<string | null>(null);
  const [confirmDeleteVendor, setConfirmDeleteVendor] = useState(false);
  const [confirmDeleteLastKey, setConfirmDeleteLastKey] = useState<string | null>(null);

  async function syncAfterWrite() {
    await Promise.all([
      client.invalidateQueries({ queryKey: queryKeys.presets.cards() }),
      client.invalidateQueries({ queryKey: queryKeys.home.all() }),
      client.invalidateQueries({ queryKey: ["status"] }),
    ]);
  }

  function handleWriteError(error: unknown) {
    toastManager.add({ title: errorText(error, locale), type: "error" });
    void client.invalidateQueries({ queryKey: queryKeys.presets.cards() });
  }

  const saveCard = useMutation({
    mutationFn: (next: PresetCard) => api.savePreset(next),
    onSuccess: async () => {
      await syncAfterWrite();
    },
    onError: handleWriteError,
  });

  function handleSaveEndpoint(event: FormEvent) {
    event.preventDefault();
    const issue = checkBaseUrl(endpointInput);
    if (issue) {
      setEndpointError(t(baseUrlIssueMessage(issue)));
      return;
    }
    const next = normalizeBaseUrl(endpointInput);
    setEndpointError(null);
    if (next === card.baseUrl) return;
    saveCard.mutate(
      { ...card, baseUrl: next },
      {
        onSuccess: () => {
          setEndpointInput(next);
          toastManager.add({ title: t("已更新端点地址"), type: "success" });
        },
      },
    );
  }

  const switchVariant = useMutation({
    mutationFn: (variantId: string) => api.setPresetVariant(card.presetId, variantId),
    onSuccess: async (updated) => {
      await syncAfterWrite();
      const target = preset.variants.find((item) => item.id === updated.variantId);
      if (target?.name) {
        toastManager.add({
          title: t("已切换至 {variant}", { variant: target.name }),
          type: "success",
        });
      }
    },
    onError: handleWriteError,
  });

  const deleteVendor = useMutation({
    mutationFn: () => api.deletePreset(card.presetId),
    onSuccess: async () => {
      setConfirmDeleteVendor(false);
      setConfirmDeleteLastKey(null);
      await syncAfterWrite();
      toastManager.add({ title: t("已删除 {name}", { name: t(presetNameSource(preset)) }), type: "success" });
    },
    onError: handleWriteError,
  });

  const refreshModels = useMutation({
    mutationFn: () => api.refreshPresetModels(card.presetId),
    onSuccess: async (models) => {
      await client.invalidateQueries({ queryKey: queryKeys.presets.cards() });
      toastManager.add({
        title: t("已更新模型列表（{count} 个模型）", { count: models.length }),
        type: "success",
      });
    },
    onError: (error) => {
      toastManager.add({ title: errorText(error, locale), type: "error" });
    },
  });

  const busy = saveCard.isPending || switchVariant.isPending || deleteVendor.isPending;

  async function copyKey(key: string) {
    try {
      await Clipboard.SetText(key);
      toastManager.add({ title: t("已复制 API key"), type: "success" });
    } catch {
      toastManager.add({ title: t("复制失败，请重试"), type: "error" });
    }
  }

  function handleAddKey(event: FormEvent) {
    event.preventDefault();
    const issue = validateNewApiKey(newKeyInput, card.apiKeys);
    if (issue === "empty") {
      setKeyError(t("API key 不能为空"));
      return;
    }
    if (issue === "duplicate") {
      setKeyError(t("同一厂商的 API key 不能重复"));
      return;
    }
    setKeyError(null);
    const trimmed = newKeyInput.trim();
    saveCard.mutate(
      { ...card, apiKeys: [...card.apiKeys, trimmed] },
      {
        onSuccess: () => {
          setNewKeyInput("");
          toastManager.add({ title: t("已追加 API key"), type: "success" });
        },
      },
    );
  }

  function handleRemoveKey(targetKey: string) {
    if (card.apiKeys.length <= 1) {
      setConfirmDeleteLastKey(targetKey);
      return;
    }
    saveCard.mutate(
      { ...card, apiKeys: card.apiKeys.filter((item) => item !== targetKey) },
      {
        onSuccess: () => {
          setRevealedKeys((current) => {
            const next = { ...current };
            delete next[targetKey];
            return next;
          });
          toastManager.add({ title: t("已删除 API key"), type: "success" });
        },
      },
    );
  }

  function handleAddModel(event: FormEvent) {
    event.preventDefault();
    const trimmed = newModelInput.trim();
    if (!trimmed) {
      setModelError(t("模型 ID 不能为空"));
      return;
    }
    if (onlyPrefix && !trimmed.startsWith(onlyPrefix)) {
      setModelError(t("模型 ID 需要以 {prefix} 开头", { prefix: onlyPrefix }));
      return;
    }
    if (card.models.includes(trimmed)) {
      setModelError(t("该模型 ID 已存在"));
      return;
    }
    setModelError(null);
    const nextModelLines = activeRoute
      ? {
          ...(card.modelLines ?? {}),
          [trimmed]: [activeRoute.line],
        }
      : card.modelLines;
    saveCard.mutate(
      { ...card, models: [...card.models, trimmed], modelLines: nextModelLines },
      {
        onSuccess: () => {
          setNewModelInput("");
          toastManager.add({ title: t("已添加模型"), type: "success" });
        },
      },
    );
  }

  function handleRemoveModel(modelId: string) {
    if (!canRemovePresetModel(preset.partition, card.models.length)) {
      const message = t("OpenAI 兼容预设至少要保留一个模型");
      setModelError(message);
      toastManager.add({ title: message, type: "error" });
      return;
    }
    setModelError(null);
    saveCard.mutate(
      { ...card, models: card.models.filter((item) => item !== modelId) },
      {
        onSuccess: () => {
          toastManager.add({ title: t("已删除模型"), type: "success" });
        },
      },
    );
  }

  return (
    <>
      <Card>
        <CardHeader className="gap-3 p-4 pb-3">
          <div className="flex min-w-0 items-center gap-3">
            <div className="flex size-9 shrink-0 items-center justify-center rounded-lg border bg-muted/40">
              <Icon size={20} />
            </div>
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-2">
                <CardTitle className="truncate text-base">{t(presetNameSource(preset))}</CardTitle>
                <Badge variant="secondary" size="sm">
                  {preset.group === "subscription" ? t("订阅 / 套餐") : t("按量厂商")}
                </Badge>
              </div>
              <div
                className={cn(
                  "mt-1 flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground",
                  activeRoute && "flex-wrap gap-y-1",
                )}
                data-slot={userUrl ? "preset-endpoint" : "preset-readonly-endpoint"}
                data-endpoint-base={displayBaseUrl}
                data-endpoint-path={activeRoute?.path ?? ""}
              >
                {activeRoute ? (
                  <>
                    <span className="inline-flex min-w-0 max-w-full items-start gap-1.5">
                      <LockSimpleIcon
                        size={12}
                        className="mt-0.5 shrink-0"
                        aria-hidden="true"
                      />
                      <span
                        className="min-w-0 break-all font-mono leading-4"
                        title={displayBaseUrl}
                      >
                        {displayBaseUrl}
                      </span>
                    </span>
                    <Badge variant="outline" size="sm" className="max-w-full font-mono text-[11px]">
                      {activeRoute.path}
                    </Badge>
                  </>
                ) : userUrl ? (
                  <span className="min-w-0 break-all font-mono leading-4" title={displayBaseUrl}>
                    {displayBaseUrl}
                  </span>
                ) : (
                  <>
                    <LockSimpleIcon size={12} className="shrink-0" aria-hidden="true" />
                    <span className="min-w-0 truncate font-mono" title={displayBaseUrl}>
                      {displayBaseUrl}
                    </span>
                  </>
                )}
              </div>
            </div>
          </div>
          <CardAction className="items-center gap-2">
            {hasVariants ? (
              <Select
                disabled={busy}
                value={currentVariant?.id ?? ""}
                onValueChange={(value) => {
                  if (typeof value === "string" && value !== currentVariant?.id) {
                    switchVariant.mutate(value);
                  }
                }}
              >
                <SelectTrigger size="sm" className="w-44" aria-label={t("区域 / 套餐")}>
                  <SelectValue>{currentVariant?.name ?? ""}</SelectValue>
                </SelectTrigger>
                <SelectPopup>
                  {preset.variants.map((variant) => (
                    <SelectItem key={variant.id} value={variant.id}>
                      {variant.name}
                    </SelectItem>
                  ))}
                </SelectPopup>
              </Select>
            ) : null}
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={t("删除厂商")}
              title={t("删除厂商")}
              disabled={busy}
              onClick={() => setConfirmDeleteVendor(true)}
            >
              <TrashIcon size={16} />
            </Button>
          </CardAction>
        </CardHeader>

        <CardPanel className="flex flex-col gap-4 p-4 pt-0">
          <Separator />

          {/* API Keys section */}
          <div className="flex flex-col gap-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-xs font-medium text-muted-foreground">
                API key ({card.apiKeys.length})
              </span>
              {card.apiKeys.length > 1 ? (
                <span className="text-xs text-muted-foreground">
                  {t("多把 key 共享端点与模型清单，按设置页路由策略调度。")}
                </span>
              ) : null}
            </div>

            <div className="flex flex-col gap-1.5">
              {card.apiKeys.map((key) => {
                const visible = !!revealedKeys[key];
                return (
                  <div
                    key={key}
                    className="flex items-center gap-2 rounded-lg border bg-muted/25 px-2.5 py-1.5"
                  >
                    <Button
                      type="button"
                      size="icon-xs"
                      variant="ghost"
                      aria-label={visible ? t("隐藏 API key") : t("显示 API key")}
                      aria-pressed={visible}
                      onClick={() =>
                        setRevealedKeys((current) => ({ ...current, [key]: !current[key] }))
                      }
                    >
                      {visible ? <EyeIcon size={14} /> : <EyeSlashIcon size={14} />}
                    </Button>
                    <span className="min-w-0 flex-1 truncate font-mono text-xs">
                      {visible ? key : maskClientKey(key)}
                    </span>
                    <Button
                      type="button"
                      size="icon-xs"
                      variant="ghost"
                      aria-label={t("复制")}
                      title={t("复制")}
                      onClick={() => void copyKey(key)}
                    >
                      <CopyIcon size={14} />
                    </Button>
                    <Button
                      type="button"
                      size="icon-xs"
                      variant="ghost"
                      aria-label={t("删除")}
                      title={t("删除")}
                      disabled={busy}
                      onClick={() => handleRemoveKey(key)}
                    >
                      <TrashIcon size={14} />
                    </Button>
                  </div>
                );
              })}
            </div>

            <form onSubmit={handleAddKey} className="flex items-center gap-2">
              <Input
                type="password"
                size="sm"
                className="flex-1"
                value={newKeyInput}
                placeholder={t("新增一条 API key…")}
                disabled={busy}
                aria-invalid={keyError ? true : undefined}
                onChange={(event) => {
                  setNewKeyInput(event.target.value);
                  if (keyError) setKeyError(null);
                }}
              />
              <Button type="submit" variant="outline" size="sm" disabled={busy}>
                <PlusIcon size={14} />
                {t("追加密钥")}
              </Button>
            </form>
            {keyError ? (
              <p role="alert" className="text-xs text-destructive-foreground">
                {keyError}
              </p>
            ) : null}
          </div>

          <Separator />

          {/* Endpoint editor: the one preset whose base URL the user owns. */}
          {userUrl ? (
            <div className="flex flex-col gap-2">
              <span className="text-xs font-medium text-muted-foreground">
                {t("端点地址")}
              </span>
              <form onSubmit={handleSaveEndpoint} className="flex items-center gap-2">
                <Input
                  type="url"
                  inputMode="url"
                  spellCheck={false}
                  size="sm"
                  className="flex-1 font-mono"
                  value={endpointInput}
                  placeholder="https://relay.example.com/v1"
                  disabled={busy}
                  aria-invalid={endpointError ? true : undefined}
                  data-slot="preset-endpoint-input"
                  onChange={(event) => {
                    setEndpointInput(event.target.value);
                    if (endpointError) setEndpointError(null);
                  }}
                />
                <Button
                  type="submit"
                  variant="outline"
                  size="sm"
                  disabled={busy || endpointInput.trim() === card.baseUrl}
                >
                  {t("保存端点")}
                </Button>
              </form>
              {endpointError ? (
                <p role="alert" className="text-xs text-destructive-foreground">
                  {endpointError}
                </p>
              ) : (
                <p className="text-xs text-muted-foreground">
                  {t("保存后写入 config.yaml 的 base-url，运行中的服务会热重载。")}
                </p>
              )}
            </div>
          ) : null}

          {userUrl ? <Separator /> : null}

          {/* Multi-route switcher (only for presets with extraRoutes, e.g. Command Code) */}
          {routes.length > 0 && activeRoute ? (
            <div className="flex flex-col gap-1.5">
              <span className="text-xs font-medium text-muted-foreground">
                {t("上游线路")}
              </span>
              <div
                role="tablist"
                aria-label={t("上游线路")}
                className="inline-flex w-fit flex-wrap items-center gap-1 rounded-lg bg-muted p-1"
              >
                {routes.map((route) => {
                  const active = route.line === activeRoute.line;
                  const count = countModelsByLine(card.models, card.modelLines, route.line);
                  return (
                    <button
                      key={route.line}
                      type="button"
                      role="tab"
                      aria-selected={active}
                      data-route-line={route.line}
                      className={cn(
                        "inline-flex cursor-pointer items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors",
                        active
                          ? "bg-background text-foreground shadow-xs"
                          : "text-muted-foreground hover:text-foreground",
                      )}
                      onClick={() => setSelectedLine(route.line)}
                    >
                      <span>{route.label}</span>
                      <span className="font-mono text-[11px] opacity-75">{count}</span>
                    </button>
                  );
                })}
              </div>
            </div>
          ) : null}

          {/* Models section */}
          <div className="flex flex-col gap-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-xs font-medium text-muted-foreground">
                  {t("模型清单")}
                </span>
                <Badge variant="outline" size="sm" data-slot="preset-model-count">
                  {activeRoute
                    ? t("当前线路 {visible} / 共 {total} 个", {
                        visible: visibleModels.length,
                        total: card.models.length,
                      })
                    : t("共 {count} 个", { count: card.models.length })}
                </Badge>
              </div>
              <Button
                type="button"
                variant="outline"
                size="xs"
                disabled={busy || noList || refreshModels.isPending}
                loading={refreshModels.isPending}
                title={noList ? t("该套餐不支持在线拉取模型，请使用内置列表或手动增删。") : undefined}
                onClick={() => refreshModels.mutate()}
              >
                <ArrowsClockwiseIcon size={13} />
                {t("刷新模型")}
              </Button>
            </div>

            {activeRoute ? (
              <p className="text-xs text-muted-foreground">
                {t("仅显示当前线路支持的模型")}
              </p>
            ) : null}

            {noList ? (
              <p className="text-xs text-muted-foreground">
                {t("该套餐不支持在线拉取模型，请使用内置列表或手动增删。")}
              </p>
            ) : null}

            <div
              className="flex max-h-36 flex-wrap gap-1.5 overflow-y-auto rounded-lg border bg-muted/20 p-2"
              data-slot="preset-model-list"
            >
              {visibleModels.length === 0 ? (
                <span className="px-1 py-0.5 text-xs text-muted-foreground">
                  {t("当前线路下暂无模型。")}
                </span>
              ) : (
                visibleModels.map((modelId) => (
                  <span
                    key={modelId}
                    data-model-id={modelId}
                    className="inline-flex max-w-full items-center gap-1 rounded-md border bg-background px-2 py-0.5 font-mono text-xs"
                  >
                    <span className="truncate">{modelId}</span>
                    <button
                      type="button"
                      className="inline-flex shrink-0 cursor-pointer items-center justify-center rounded-sm p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-40"
                      aria-label={`${t("删除")} ${modelId}`}
                      disabled={busy}
                      onClick={() => handleRemoveModel(modelId)}
                    >
                      <XIcon size={11} />
                    </button>
                  </span>
                ))
              )}
            </div>

            <form onSubmit={handleAddModel} className="flex items-center gap-2">
              <Input
                type="text"
                size="sm"
                className="flex-1 font-mono"
                value={newModelInput}
                placeholder={onlyPrefix ? `${onlyPrefix}...` : t("手动输入模型 ID…")}
                disabled={busy}
                aria-invalid={modelError ? true : undefined}
                onChange={(event) => {
                  setNewModelInput(event.target.value);
                  if (modelError) setModelError(null);
                }}
              />
              <Button type="submit" variant="outline" size="sm" disabled={busy}>
                <PlusIcon size={14} />
                {t("添加模型")}
              </Button>
            </form>
            {modelError ? (
              <p role="alert" className="text-xs text-destructive-foreground">
                {modelError}
              </p>
            ) : null}
          </div>
        </CardPanel>
      </Card>

      {/* Delete vendor confirmation */}
      <AlertDialog open={confirmDeleteVendor} onOpenChange={setConfirmDeleteVendor}>
        <AlertDialogPopup>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("删除 {name}？", { name: t(presetNameSource(preset)) })}</AlertDialogTitle>
            <AlertDialogDescription>
              {t(
                "{name} 将从 config.yaml 中移除。正在运行的服务会通过热重载停止使用它；你在 config.yaml 中手写的其他条目不会受影响。",
                { name: t(presetNameSource(preset)) },
              )}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogClose render={<Button variant="outline" />}>{t("取消")}</AlertDialogClose>
            <Button
              variant="destructive"
              loading={deleteVendor.isPending}
              onClick={() => deleteVendor.mutate()}
            >
              {t("删除")}
            </Button>
          </AlertDialogFooter>
        </AlertDialogPopup>
      </AlertDialog>

      {/* Delete last key confirmation */}
      <AlertDialog
        open={confirmDeleteLastKey !== null}
        onOpenChange={(open) => {
          if (!open) setConfirmDeleteLastKey(null);
        }}
      >
        <AlertDialogPopup>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("删除最后一把 API key？")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t(
                "这是 {name} 的最后一把 key。删除后会一并移除该厂商条目，正在运行的服务将停止使用它。",
                { name: t(presetNameSource(preset)) },
              )}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogClose render={<Button variant="outline" />}>{t("取消")}</AlertDialogClose>
            <Button
              variant="destructive"
              loading={deleteVendor.isPending}
              onClick={() => deleteVendor.mutate()}
            >
              {t("删除")}
            </Button>
          </AlertDialogFooter>
        </AlertDialogPopup>
      </AlertDialog>
    </>
  );
};
