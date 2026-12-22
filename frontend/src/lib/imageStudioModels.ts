export const IMAGE_BASE_MODELS = [
  'gpt-image-2.6-flare',
  'gpt-image-2.6-sunburst',
  'gpt-image-2.6',
  'gpt-image-2.5-flare',
  'gpt-image-2.5-sunburst',
  'gpt-image-2',
] as const

export const IMAGE_SIZE_TIERS = ['1k', '2k', '4k'] as const
export type ImageSizeTier = (typeof IMAGE_SIZE_TIERS)[number]

export const IMAGE_MODELS = IMAGE_BASE_MODELS.flatMap(model =>
  ['', '-2k', '-4k'].map(suffix => ({ label: model + suffix, value: model + suffix })),
)

export const IMAGE_SIZE_OPTIONS = [
  { label: 'Auto', value: 'auto' },
  { label: '1024x1024', value: '1024x1024' },
  { label: '1536x864', value: '1536x864' },
  { label: '864x1536', value: '864x1536' },
  { label: '1024x768', value: '1024x768' },
  { label: '768x1024', value: '768x1024' },
  { label: '2048x2048', value: '2048x2048' },
  { label: '2560x1440', value: '2560x1440' },
  { label: '1440x2560', value: '1440x2560' },
  { label: '2048x1536', value: '2048x1536' },
  { label: '1536x2048', value: '1536x2048' },
  { label: '3840x2160', value: '3840x2160' },
  { label: '2160x3840', value: '2160x3840' },
  { label: '2880x2880', value: '2880x2880' },
  { label: '3264x2448', value: '3264x2448' },
  { label: '2448x3264', value: '2448x3264' },
] as const

const SIZE_2K_VALUES = new Set(['auto', '2048x2048', '2560x1440', '1440x2560', '2048x1536', '1536x2048'])
const SIZE_4K_VALUES = new Set(['auto', '3840x2160', '2160x3840', '2880x2880', '3264x2448', '2448x3264'])

export const ASPECT_RATIO_IDS = ['auto', '1:1', '16:9', '9:16', '4:3', '3:4'] as const
// 'custom' 不是预设按钮，而是任意合法 WIDTHxHEIGHT 的选中态。
export type AspectRatioId = (typeof ASPECT_RATIO_IDS)[number] | 'custom'
export type PresetAspectRatioId = (typeof ASPECT_RATIO_IDS)[number]

const ASPECT_RATIO_SIZE_MAP: Record<ImageSizeTier, Record<Exclude<PresetAspectRatioId, 'auto'>, string>> = {
  '1k': {
    '1:1': '1024x1024',
    '16:9': '1536x864',
    '9:16': '864x1536',
    '4:3': '1024x768',
    '3:4': '768x1024',
  },
  '2k': {
    '1:1': '2048x2048',
    '16:9': '2560x1440',
    '9:16': '1440x2560',
    '4:3': '2048x1536',
    '3:4': '1536x2048',
  },
  '4k': {
    '1:1': '2880x2880',
    '16:9': '3840x2160',
    '9:16': '2160x3840',
    // 3840x2880 = 11.06M 像素，超过后端 validateGPTImage2Size 的 8,294,400 上限；
    // 3264x2448 = 7.99M，同样是 4:3 且 16 的倍数。
    '4:3': '3264x2448',
    '3:4': '2448x3264',
  },
}

const SIZE_TO_ASPECT: Record<string, PresetAspectRatioId> = {
  auto: 'auto',
  '1024x1024': '1:1',
  '2048x2048': '1:1',
  '2880x2880': '1:1',
  '1536x864': '16:9',
  '2560x1440': '16:9',
  '3840x2160': '16:9',
  '864x1536': '9:16',
  '1440x2560': '9:16',
  '2160x3840': '9:16',
  '1024x768': '4:3',
  '2048x1536': '4:3',
  '3264x2448': '4:3',
  '768x1024': '3:4',
  '1536x2048': '3:4',
  '2448x3264': '3:4',
}

// 与后端 proxy/images.go validateGPTImage2Size 对齐。
export const IMAGE_SIZE_MAX_PIXELS = 8294400

export function parseImageSize(size?: string): { width: number; height: number } | null {
  const match = /^(\d+)\s*[x×]\s*(\d+)$/i.exec((size || '').trim())
  if (!match) return null
  const width = Number(match[1])
  const height = Number(match[2])
  if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) return null
  return { width, height }
}

export type ImageSizeValidationError = 'multiple16' | 'maxPixels' | 'aspectRatio'

// 返回 null 表示合法；否则返回对应错误的 i18n 后缀。
export function validateImageSize(width: number, height: number): ImageSizeValidationError | null {
  if (!Number.isInteger(width) || !Number.isInteger(height) || width <= 0 || height <= 0) return 'multiple16'
  if (width % 16 !== 0 || height % 16 !== 0) return 'multiple16'
  if (width * height > IMAGE_SIZE_MAX_PIXELS) return 'maxPixels'
  const longSide = Math.max(width, height)
  const shortSide = Math.min(width, height)
  if (longSide > shortSide * 3) return 'aspectRatio'
  return null
}

export function imageSizeTierForModel(model: string): ImageSizeTier {
  const lower = model.trim().toLowerCase()
  if (lower.endsWith('-4k')) return '4k'
  if (lower.endsWith('-2k')) return '2k'
  return '1k'
}

export function splitImageModelTier(model: string): { baseModel: string; tier: ImageSizeTier } {
  const trimmed = model.trim() || 'gpt-image-2'
  const lower = trimmed.toLowerCase()
  if (lower.endsWith('-4k')) {
    return { baseModel: trimmed.slice(0, -3) || 'gpt-image-2', tier: '4k' }
  }
  if (lower.endsWith('-2k')) {
    return { baseModel: trimmed.slice(0, -3) || 'gpt-image-2', tier: '2k' }
  }
  return { baseModel: trimmed, tier: '1k' }
}

export function composeImageModelTier(baseModel: string, tier: ImageSizeTier): string {
  const cleanBase = splitImageModelTier(baseModel).baseModel
  if (tier === '1k') return cleanBase
  return `${cleanBase}-${tier}`
}

export function isImage25Model(model: string): boolean {
  return /^(gpt-image-2\.[56]-(?:flare|sunburst)|gpt-image-2\.6)(-\d{4}-\d{2}-\d{2})?$/.test(
    model.trim().toLowerCase().replace(/-(2k|4k)$/, ''),
  )
}

export function imageQualityOptions(model: string) {
  const values = ['auto', 'low', 'medium', 'high']
  if (isImage25Model(model)) values.push('xhigh', 'max')
  return values.map(value => ({ label: value === 'auto' ? 'Auto' : value, value }))
}

// 仅调整工作台的模型切换；公共 API 保留调用方显式传入的质量。
export function normalizeImageQualityForModel(quality: string, model: string): string {
  return (quality === 'xhigh' || quality === 'max') && !isImage25Model(model) ? 'high' : quality
}

export function sizeOptionsForModel(model: string) {
  switch (imageSizeTierForModel(model)) {
    case '2k':
      return IMAGE_SIZE_OPTIONS.filter(option => SIZE_2K_VALUES.has(option.value))
    case '4k':
      return IMAGE_SIZE_OPTIONS.filter(option => SIZE_4K_VALUES.has(option.value))
    default:
      return [...IMAGE_SIZE_OPTIONS]
  }
}

export function aspectFromSize(size?: string): AspectRatioId {
  const normalized = (size || '').trim().toLowerCase().replace(/\s*×\s*/g, 'x') || 'auto'
  const preset = SIZE_TO_ASPECT[normalized]
  if (preset) return preset
  return parseImageSize(normalized) ? 'custom' : 'auto'
}

// 切换模型/档位或套用模板时重新映射尺寸：预设比例按新档位取等比例尺寸，
// 自定义尺寸保持不变（合法时）。
export function resizeForModel(model: string, size?: string): string {
  const aspect = aspectFromSize(size)
  if (aspect === 'custom') return normalizeImageSizeForModel(model, size)
  return sizeForAspect(model, aspect)
}

export function sizeForAspect(model: string, aspect: Exclude<AspectRatioId, 'custom'>): string {
  if (aspect === 'auto') return 'auto'
  return ASPECT_RATIO_SIZE_MAP[imageSizeTierForModel(model)][aspect]
}

export function normalizeImageSizeForModel(model: string, size?: string): string {
  const value = (size || '').trim() || 'auto'
  if (sizeOptionsForModel(model).some(option => option.value === value)) return value
  // 其它档位的预设尺寸（如 1K 的 1024x768 切到 4K 档）按比例映射到当前档位，
  // 与旧行为一致；不在预设表里的合法 WIDTHxHEIGHT 才当作自定义尺寸保留。
  const preset = SIZE_TO_ASPECT[value.toLowerCase().replace(/\s*×\s*/g, 'x')]
  if (preset) return sizeForAspect(model, preset)
  const parsed = parseImageSize(value)
  if (parsed && validateImageSize(parsed.width, parsed.height) === null) {
    return `${parsed.width}x${parsed.height}`
  }
  return 'auto'
}

export function aspectRatioToCss(size?: string): string {
  const normalized = (size || '').trim().toLowerCase()
  const match = /^(\d+)\s*[x×]\s*(\d+)$/.exec(normalized)
  if (match) {
    const w = Number(match[1])
    const h = Number(match[2])
    if (w > 0 && h > 0) return `${w} / ${h}`
  }
  switch (aspectFromSize(size)) {
    case '1:1':
      return '1 / 1'
    case '16:9':
      return '16 / 9'
    case '9:16':
      return '9 / 16'
    case '4:3':
      return '4 / 3'
    case '3:4':
      return '3 / 4'
    default:
      return '4 / 3'
  }
}

export const IMAGE_STYLE_PRESETS = [
  {
    id: 'cinematic',
    value: 'Cinematic realistic photography, natural light, subtle film grain, rich but controlled color grading, soft shadows, professional composition, high detail.',
    swatch: 'studio-swatch-cinematic',
  },
  {
    id: 'commerce',
    value: 'Clean commercial product photography, premium studio lighting, crisp edges, realistic materials, neutral background, catalog-ready composition, high detail.',
    swatch: 'studio-swatch-commerce',
  },
  {
    id: 'sticker',
    value: 'Cute sticker illustration, bold clean outline, simple readable shapes, vibrant colors, playful expression, isolated subject, transparent-background friendly.',
    swatch: 'studio-swatch-sticker',
  },
  {
    id: 'toy',
    value: 'Premium 3D designer toy style, soft rounded forms, glossy vinyl material, studio render lighting, collectible figure presentation, charming details.',
    swatch: 'studio-swatch-toy',
  },
  {
    id: 'icon',
    value: 'Modern flat vector icon style, geometric shapes, simple silhouette, balanced negative space, clean edges, limited color palette, app-icon ready.',
    swatch: 'studio-swatch-icon',
  },
  {
    id: 'poster',
    value: 'Vintage editorial poster style, bold typography space, textured print grain, strong focal composition, retro color palette, dramatic visual hierarchy.',
    swatch: 'studio-swatch-poster',
  },
  {
    id: 'anime',
    value: 'Polished anime illustration style, expressive character design, clean line art, soft cel shading, luminous color accents, detailed atmosphere.',
    swatch: 'studio-swatch-anime',
  },
  {
    id: 'wallpaper',
    value: 'Minimal premium wallpaper style, spacious composition, refined lighting, elegant color contrast, calm background depth, suitable for desktop or mobile wallpaper.',
    swatch: 'studio-swatch-wallpaper',
  },
] as const

export type ImageStylePresetId = (typeof IMAGE_STYLE_PRESETS)[number]['id']
