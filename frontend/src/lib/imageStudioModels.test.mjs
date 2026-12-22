import test from 'node:test'
import assert from 'node:assert/strict'
import {
  IMAGE_MODELS,
  aspectFromSize,
  aspectRatioToCss,
  composeImageModelTier,
  imageQualityOptions,
  imageSizeTierForModel,
  normalizeImageQualityForModel,
  normalizeImageSizeForModel,
  parseImageSize,
  validateImageSize,
  sizeForAspect,
  sizeOptionsForModel,
  splitImageModelTier,
} from './imageStudioModels.ts'

test('2.5 and 2.6 snapshots and resolution aliases retain their quality when reused', () => {
  for (const model of [
    'gpt-image-2.5-flare',
    'gpt-image-2.5-sunburst-4k',
    'gpt-image-2.5-flare-2026-09-08-2k',
    'gpt-image-2.6-flare',
    'gpt-image-2.6-sunburst-4k',
    'gpt-image-2.6',
    'gpt-image-2.6-2k',
  ]) {
    assert.equal(normalizeImageQualityForModel('max', model), 'max')
    assert.ok(imageQualityOptions(model).some(option => option.value === 'xhigh'))
  }
  assert.ok(IMAGE_MODELS.some(option => option.value === 'gpt-image-2.5-sunburst-4k'))
  assert.ok(IMAGE_MODELS.some(option => option.value === 'gpt-image-2.6-sunburst-4k'))
  assert.ok(IMAGE_MODELS.some(option => option.value === 'gpt-image-2.6-flare-2k'))
  assert.ok(IMAGE_MODELS.some(option => option.value === 'gpt-image-2.6-4k'))
})

test('switching back to an older or unknown model normalizes only the new qualities', () => {
  for (const model of [
    'gpt-image-2',
    'gpt-image-2-4k',
    'gpt-image-2.50-flare',
    'gpt-image-2.5-unknown',
    'gpt-image-2.6-unknown',
  ]) {
    assert.equal(normalizeImageQualityForModel('max', model), 'high')
    assert.equal(normalizeImageQualityForModel('xhigh', model), 'high')
    assert.equal(normalizeImageQualityForModel('auto', model), 'auto')
    assert.ok(!imageQualityOptions(model).some(option => option.value === 'max'))
  }
})

test('splitImageModelTier and composeImageModelTier round-trip base models and tiers', () => {
  assert.deepEqual(splitImageModelTier('gpt-image-2.6-flare'), { baseModel: 'gpt-image-2.6-flare', tier: '1k' })
  assert.deepEqual(splitImageModelTier('gpt-image-2.6-flare-2k'), { baseModel: 'gpt-image-2.6-flare', tier: '2k' })
  assert.deepEqual(splitImageModelTier('gpt-image-2.6-sunburst-4k'), { baseModel: 'gpt-image-2.6-sunburst', tier: '4k' })
  assert.equal(composeImageModelTier('gpt-image-2.6-flare-2k', '4k'), 'gpt-image-2.6-flare-4k')
  assert.equal(composeImageModelTier('gpt-image-2.6-flare-4k', '1k'), 'gpt-image-2.6-flare')
  assert.equal(imageSizeTierForModel('gpt-image-2-4k'), '4k')
})

test('aspect ratio and resolution tiers map accurately across 1k, 2k, and 4k', () => {
  assert.equal(sizeForAspect('gpt-image-2.6', '16:9'), '1536x864')
  assert.equal(sizeForAspect('gpt-image-2.6-2k', '16:9'), '2560x1440')
  assert.equal(sizeForAspect('gpt-image-2.6-4k', '16:9'), '3840x2160')
  assert.equal(sizeForAspect('gpt-image-2.6-4k', '1:1'), '2880x2880')
  assert.equal(aspectFromSize('2560x1440'), '16:9')
  assert.equal(aspectFromSize('2160 × 3840'), '9:16')
  assert.equal(normalizeImageSizeForModel('gpt-image-2.6-4k', '1536x864'), '3840x2160')
  assert.equal(normalizeImageSizeForModel('gpt-image-2.6-2k', '1024x1024'), '2048x2048')
  assert.equal(sizeOptionsForModel('gpt-image-2.6-4k').length, 6)
  assert.equal(aspectRatioToCss('3840x2160'), '3840 / 2160')
  assert.equal(aspectRatioToCss('auto'), '4 / 3')
})


test('4:3 and 3:4 presets map across all three tiers and stay under the backend pixel cap', () => {
  assert.equal(sizeForAspect('gpt-image-2.6', '4:3'), '1024x768')
  assert.equal(sizeForAspect('gpt-image-2.6-2k', '4:3'), '2048x1536')
  assert.equal(sizeForAspect('gpt-image-2.6-4k', '4:3'), '3264x2448')
  assert.equal(sizeForAspect('gpt-image-2.6', '3:4'), '768x1024')
  assert.equal(sizeForAspect('gpt-image-2.6-2k', '3:4'), '1536x2048')
  assert.equal(sizeForAspect('gpt-image-2.6-4k', '3:4'), '2448x3264')
  for (const size of ['1024x768', '2048x1536', '3264x2448', '768x1024', '1536x2048', '2448x3264']) {
    const parsed = parseImageSize(size)
    assert.ok(parsed, size)
    assert.equal(validateImageSize(parsed.width, parsed.height), null, size)
    assert.notEqual(aspectFromSize(size), 'auto')
  }
  assert.equal(aspectFromSize('3264x2448'), '4:3')
  assert.equal(aspectFromSize('2448x3264'), '3:4')
  assert.equal(normalizeImageSizeForModel('gpt-image-2.6-4k', '1024x768'), '3264x2448')
  assert.ok(sizeOptionsForModel('gpt-image-2.6').some(option => option.value === '1024x768'))
  assert.ok(sizeOptionsForModel('gpt-image-2.6-2k').some(option => option.value === '2048x1536'))
  assert.ok(sizeOptionsForModel('gpt-image-2.6-4k').some(option => option.value === '3264x2448'))
})

test('custom WIDTHxHEIGHT sizes are validated like the backend and survive normalization', () => {
  assert.equal(aspectFromSize('1008x752'), 'custom')
  assert.equal(aspectFromSize('1008x752'), 'custom')
  assert.deepEqual(parseImageSize('1008×752'), { width: 1008, height: 752 })
  assert.equal(validateImageSize(1008, 752), null)
  assert.equal(validateImageSize(1008, 753), 'multiple16')
  assert.equal(validateImageSize(0, 752), 'multiple16')
  assert.equal(validateImageSize(3840, 2880), 'maxPixels')
  assert.equal(validateImageSize(1600, 400), 'aspectRatio')
  assert.equal(validateImageSize(3840, 2160), null)
  assert.equal(normalizeImageSizeForModel('gpt-image-2.6-4k', '1008x752'), '1008x752')
  assert.equal(normalizeImageSizeForModel('gpt-image-2.6-2k', '1008x752'), '1008x752')
  assert.equal(normalizeImageSizeForModel('gpt-image-2.6-2k', '1008x753'), 'auto')
  assert.equal(aspectRatioToCss('1008x752'), '1008 / 752')
  assert.equal(aspectRatioToCss('786x1048'), '786 / 1048')
})
