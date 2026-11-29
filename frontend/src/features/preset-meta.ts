import AlibabaCloudColor from "@lobehub/icons/es/AlibabaCloud/components/Color";
import AnthropicMono from "@lobehub/icons/es/Anthropic/components/Mono";
import BaiduCloudColor from "@lobehub/icons/es/BaiduCloud/components/Color";
import BailianColor from "@lobehub/icons/es/Bailian/components/Color";
import ClineMono from "@lobehub/icons/es/Cline/components/Mono";
import DeepSeekColor from "@lobehub/icons/es/DeepSeek/components/Color";
import GeminiColor from "@lobehub/icons/es/Gemini/components/Color";
import GroqMono from "@lobehub/icons/es/Groq/components/Mono";
import HuaweiCloudColor from "@lobehub/icons/es/HuaweiCloud/components/Color";
import KimiMono from "@lobehub/icons/es/Kimi/components/Mono";
import LongCatColor from "@lobehub/icons/es/LongCat/components/Color";
import MinimaxColor from "@lobehub/icons/es/Minimax/components/Color";
import MistralColor from "@lobehub/icons/es/Mistral/components/Color";
import NousResearchMono from "@lobehub/icons/es/NousResearch/components/Mono";
import OllamaMono from "@lobehub/icons/es/Ollama/components/Mono";
import OpenAIMono from "@lobehub/icons/es/OpenAI/components/Mono";
import OpenCodeMono from "@lobehub/icons/es/OpenCode/components/Mono";
import QwenColor from "@lobehub/icons/es/Qwen/components/Color";
import StepfunMono from "@lobehub/icons/es/Stepfun/components/Mono";
import TencentCloudColor from "@lobehub/icons/es/TencentCloud/components/Color";
import VolcengineColor from "@lobehub/icons/es/Volcengine/components/Color";
import XAIMono from "@lobehub/icons/es/XAI/components/Mono";
import XiaomiMiMoMono from "@lobehub/icons/es/XiaomiMiMo/components/Mono";
import ZAIMono from "@lobehub/icons/es/ZAI/components/Mono";
import ZhipuColor from "@lobehub/icons/es/Zhipu/components/Color";
import { KeyIcon, PlugsConnectedIcon, TerminalWindowIcon } from "@phosphor-icons/react";
import { createElement, type FC } from "react";

export type PresetIconComponent = FC<{ size?: number }>;

const FallbackPresetIcon: PresetIconComponent = ({ size = 16 }) =>
  createElement(KeyIcon, { size, weight: "duotone" });

const CommandCodeIcon: PresetIconComponent = ({ size = 16 }) =>
  createElement(TerminalWindowIcon, { size, weight: "duotone" });

const OpenAICompatibleIcon: PresetIconComponent = ({ size = 16 }) =>
  createElement(PlugsConnectedIcon, { size, weight: "duotone" });

const presetIcons: Record<string, PresetIconComponent> = {
  "kimi-code": KimiMono,
  "kimi-code-cn": KimiMono,
  "qwen-token-plan": QwenColor,
  "bailian-token-plan": BailianColor,
  "alibaba-token-plan": AlibabaCloudColor,
  "qwencloud-token-plan": QwenColor,
  zhipu: ZhipuColor,
  zai: ZAIMono,
  minimax: MinimaxColor,
  "minimax-cn": MinimaxColor,
  stepfun: StepfunMono,
  "stepfun-cn": StepfunMono,
  xiaomi: XiaomiMiMoMono,
  "baidu-qianfan": BaiduCloudColor,
  "tencent-cloud": TencentCloudColor,
  huaweicloud: HuaweiCloudColor,
  volcengine: VolcengineColor,
  longcat: LongCatColor,
  "opencode-go": OpenCodeMono,
  clinepass: ClineMono,
  "command-code": CommandCodeIcon,
  "openai-compatible": OpenAICompatibleIcon,
  anthropic: AnthropicMono,
  openai: OpenAIMono,
  google: GeminiColor,
  deepseek: DeepSeekColor,
  xai: XAIMono,
  moonshot: KimiMono,
  "moonshot-cn": KimiMono,
  qwen: QwenColor,
  "qwen-cn": QwenColor,
  mistral: MistralColor,
  groq: GroqMono,
  "ollama-cloud": OllamaMono,
  nous: NousResearchMono,
};

export function presetIcon(presetId: string): PresetIconComponent {
  return presetIcons[presetId] ?? FallbackPresetIcon;
}

export {
  baseUrlIssueMessage,
  canRemovePresetModel,
  checkBaseUrl,
  countModelsByLine,
  filterModelsByLine,
  matchesPresetQuery,
  normalizeBaseUrl,
  parseManualModelInput,
  presetLineRoutes,
  presetNameSource,
  presetSearchText,
  validateNewApiKey,
  type BaseUrlIssue,
  type PresetLineRoute,
} from "@/features/preset-logic";
