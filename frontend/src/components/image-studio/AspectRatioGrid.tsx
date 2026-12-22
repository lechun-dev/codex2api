import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { SlidersHorizontal, Sparkles } from 'lucide-react'
import {
  ASPECT_RATIO_IDS,
  aspectFromSize,
  parseImageSize,
  sizeForAspect,
  validateImageSize,
  type AspectRatioId,
  type PresetAspectRatioId,
} from '@/lib/imageStudioModels'

const ASPECT_LABEL_KEY: Record<PresetAspectRatioId, string> = {
  auto: 'auto',
  '1:1': 'square',
  '16:9': 'landscape',
  '9:16': 'portrait',
  '4:3': 'ratio43',
  '3:4': 'ratio34',
}

function AspectGlyph({ aspect }: { aspect: AspectRatioId }) {
  if (aspect === 'auto') {
    return <Sparkles className="size-4" strokeWidth={1.7} aria-hidden="true" />
  }
  if (aspect === 'custom') {
    return <SlidersHorizontal className="size-4" strokeWidth={1.7} aria-hidden="true" />
  }
  const dims =
    aspect === '1:1'
      ? { width: 15, height: 15 }
      : aspect === '16:9'
        ? { width: 20, height: 12 }
        : aspect === '4:3'
          ? { width: 18, height: 13 }
          : aspect === '3:4'
            ? { width: 13, height: 18 }
            : { width: 12, height: 20 }
  return (
    <span className="studio-aspect-glyph-box" aria-hidden="true">
      <span
        className="studio-aspect-frame"
        style={{ width: `${dims.width}px`, height: `${dims.height}px` }}
      />
    </span>
  )
}

export function AspectRatioGrid({
  model,
  size,
  onChange,
  label,
  adaptiveLabel,
}: {
  model: string
  size: string
  onChange: (nextSize: string) => void
  label?: string
  adaptiveLabel?: string
}) {
  const { t } = useTranslation()
  const selectedAspect = aspectFromSize(size)
  const [customOpen, setCustomOpen] = useState(false)
  const [customWidth, setCustomWidth] = useState('1024')
  const [customHeight, setCustomHeight] = useState('768')
  const [customError, setCustomError] = useState('')

  const toggleCustom = () => {
    if (!customOpen) {
      const parsed = parseImageSize(size)
      setCustomWidth(parsed ? String(parsed.width) : '1024')
      setCustomHeight(parsed ? String(parsed.height) : '768')
      setCustomError('')
    }
    setCustomOpen(open => !open)
  }

  const applyCustomSize = () => {
    const width = Number(customWidth)
    const height = Number(customHeight)
    const error = validateImageSize(width, height)
    if (error) {
      setCustomError(t(`images.aspect.errors.${error}`))
      return
    }
    setCustomError('')
    setCustomOpen(false)
    onChange(`${width}x${height}`)
  }

  return (
    <div>
      <div className="studio-field-heading">
        <div>{label || t('images.aspectRatio')}</div>
        <span className="font-mono">
          {size === 'auto'
            ? adaptiveLabel || t('images.workspace.adaptiveSize')
            : size.replace('x', ' × ')}
        </span>
      </div>
      <div className="studio-ratios" role="group" aria-label={label || t('images.aspectRatio')}>
        {ASPECT_RATIO_IDS.map(aspect => (
          <button
            key={aspect}
            type="button"
            aria-pressed={selectedAspect === aspect}
            onClick={() => {
              setCustomOpen(false)
              setCustomError('')
              onChange(sizeForAspect(model, aspect))
            }}
          >
            <AspectGlyph aspect={aspect} />
            <span>{t(`images.aspect.${ASPECT_LABEL_KEY[aspect]}`)}</span>
          </button>
        ))}
        <button
          type="button"
          aria-pressed={selectedAspect === 'custom'}
          aria-expanded={customOpen}
          onClick={toggleCustom}
        >
          <AspectGlyph aspect="custom" />
          <span>{t('images.aspect.custom')}</span>
        </button>
      </div>
      {customOpen ? (
        <div className="studio-custom-size">
          <div className="studio-custom-size-inputs">
            <input
              type="number"
              inputMode="numeric"
              min={16}
              step={16}
              value={customWidth}
              aria-label={t('images.aspect.customWidth')}
              placeholder={t('images.aspect.customWidth')}
              onChange={event => setCustomWidth(event.target.value)}
              onKeyDown={event => {
                if (event.key === 'Enter') applyCustomSize()
              }}
            />
            <span aria-hidden="true">×</span>
            <input
              type="number"
              inputMode="numeric"
              min={16}
              step={16}
              value={customHeight}
              aria-label={t('images.aspect.customHeight')}
              placeholder={t('images.aspect.customHeight')}
              onChange={event => setCustomHeight(event.target.value)}
              onKeyDown={event => {
                if (event.key === 'Enter') applyCustomSize()
              }}
            />
            <button type="button" onClick={applyCustomSize}>
              {t('images.aspect.applyCustom')}
            </button>
          </div>
          <p className={customError ? 'studio-custom-size-error' : 'studio-custom-size-hint'}>
            {customError || t('images.aspect.customHint')}
          </p>
        </div>
      ) : null}
    </div>
  )
}
