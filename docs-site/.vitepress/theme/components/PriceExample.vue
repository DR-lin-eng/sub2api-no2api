<script setup lang="ts">
import { computed, reactive } from 'vue'

const example = { input: 1000, output: 250, inputPrice: 2, outputPrice: 8, rate: 1.5 }
const values = reactive({ ...example })
const fields = [
  ['input', '输入 Token'], ['output', '输出 Token'],
  ['inputPrice', '输入单价（$/MTok）'], ['outputPrice', '输出单价（$/MTok）'],
  ['rate', '有效倍率']
] as const
const result = computed(() => {
  const { input, output, inputPrice, outputPrice, rate } = values
  const base = (input * inputPrice + output * outputPrice) / 1e6
  if (!Number.isSafeInteger(input) || !Number.isSafeInteger(output) ||
      ![...Object.values(values), base, base * rate].every(v => Number.isFinite(v) && v >= 0)) return null
  return { base: base.toFixed(8), cost: (base * rate).toFixed(8) }
})
</script>

<template>
  <section class="calculator" aria-label="普通文本费用试算">
    <label v-for="[key, title] in fields" :key="key">{{ title }}
      <input type="number" v-model.number="values[key]" min="0" :step="key === 'input' || key === 'output' ? 1 : 'any'" />
    </label>
    <button type="button" @click="Object.assign(values, example)">恢复示例</button>
    <output aria-live="polite">
      <template v-if="result">基础费用 &#36;{{ result.base }}　<strong>预计扣费 &#36;{{ result.cost }}</strong></template>
      <template v-else>请填写非负数字，Token 数量须为整数。</template>
    </output>
  </section>
</template>

<style scoped>
.calculator {
  display: grid; grid-template-columns: repeat(2,minmax(0,1fr)); align-items: end;
  gap: 14px; padding: 20px; border-radius: 10px; background: var(--vp-c-bg-soft); font-size: 14px;
}
input {
  display: block; margin-top: 5px; width: 100%; padding: 6px 10px; background: var(--vp-c-bg);
  border: 1px solid var(--vp-c-divider); border-radius: 6px; font: inherit;
}
input:focus { outline: 2px solid var(--vp-c-brand-1) }
output { grid-column: 1/-1; overflow-wrap: anywhere }
button { justify-self: start; padding: 6px }
button, strong { color: var(--vp-c-brand-1) }
</style>
