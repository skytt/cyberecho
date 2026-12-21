export function km(val?: number | null): string {
  if (val == null) return '--'
  return val.toFixed(1) + ' km'
}

export function kwh(val?: number | null): string {
  if (val == null) return '--'
  return val.toFixed(2) + ' kWh'
}

export function percent(val?: number | null): string {
  if (val == null) return '--'
  return val + '%'
}

export function temp(val?: number | null): string {
  if (val == null) return '--'
  return val.toFixed(1) + '°C'
}

export function speed(val?: number | null): string {
  if (val == null) return '--'
  return val + ' km/h'
}

export function duration(min?: number | null): string {
  if (min == null) return '--'
  if (min < 60) return min + ' 分'
  const h = Math.floor(min / 60)
  const m = min % 60
  return m > 0 ? `${h} 时 ${m} 分` : `${h} 时`
}

/**
 * Returns compact duration with value and unit separated.
 * Usage in WXML: {{dur.val}}<text class="stat-unit"> {{dur.unit}}</text>
 * Formats: "38 分", "1 h12m", "22h"
 */
export function durationParts(min?: number | null): { val: string; unit: string } | null {
  if (min == null) return null
  if (min < 60) return { val: String(min), unit: '分' }
  const h = Math.floor(min / 60)
  const m = min % 60
  if (m === 0) return { val: String(h), unit: 'h' }
  return { val: String(h), unit: `h${m}m` }
}

export function cost(val?: number | null): string {
  if (val == null) return '--'
  return '¥' + val.toFixed(2)
}

export function pressure(val?: number | null,withUnit:boolean=true): string {
  if (val == null) return '--'
  return val.toFixed(2) + (withUnit?' bar':"")
}

export function date(str?: string | null): string {
  if (!str) return '--'
  return str.replace('T', ' ').substring(0, 16)
}

export function dateShort(str?: string | null): string {
  if (!str) return '--'
  return str.substring(0, 10)
}
