import { listCharges, getChargeRangeStats, getBatteryHealthSummary } from '../../utils/api'
import { duration, kwh, cost, km } from '../../utils/format'
import { onLogin, isTeslaBound } from '../../utils/auth'

const PAGE_SIZE = 20

const RANGE_OPTIONS = [
  { key: '7d', label: '近一周' },
  { key: '1m', label: '近一个月' },
  { key: '3m', label: '近三个月' },
  { key: '6m', label: '近半年' },
  { key: '1y', label: '近一年' },
]

const WEEKDAYS = ['日', '一', '二', '三', '四', '五', '六']

function fmtDate(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

function getDateRange(rangeKey: string): { from: string; to: string } {
  const now = new Date()
  const to = fmtDate(now)
  const from = new Date(now)
  switch (rangeKey) {
    case '7d': from.setDate(from.getDate() - 7); break
    case '1m': from.setMonth(from.getMonth() - 1); break
    case '3m': from.setMonth(from.getMonth() - 3); break
    case '6m': from.setMonth(from.getMonth() - 6); break
    case '1y': from.setFullYear(from.getFullYear() - 1); break
  }
  return { from: fmtDate(from), to }
}

function durationShort(min?: number | null): string {
  if (min == null || min === 0) return '--'
  if (min < 60) return min + ' 分钟'
  return (min / 60).toFixed(1) + ' 小时'
}

interface FormattedStats {
  chargeCount: string
  totalEnergy: string
  totalEnergyUnit: string
  totalCost: string
  acCount: string
  acEnergy: string
  acDuration: string
  dcCount: string
  dcEnergy: string
  dcDuration: string
}

interface ChargeDisplayItem extends ChargingProcessInfo {
  displayDate: string
  displayMonth: string
  displayWeekday: string
  displayStartTime: string
  displayEndTime: string
  displayEnergy: string
  displayBatteryChange: string
  displayDuration: string
  displayCost: string
  displayEfficiency: string
  dateKey: string
  monthKey: string
}

interface DateGroup {
  dateKey: string
  dateLabel: string
  weekdayLabel: string
  items: ChargeDisplayItem[]
}

interface MonthGroup {
  monthKey: string
  monthLabel: string
  days: DateGroup[]
}

interface FormattedBattery {
  healthPct: string
  gaugeColor: string
  gaugeBg: string
  originalCapacity: string
  currentCapacity: string
  capacityLoss: string
  capacityLossPct: string
  originalRange: string
  currentRange: string
  rangeLoss: string
  rangeLossPct: string
}

interface PageData {
  teslaBound: boolean
  battery: FormattedBattery | null
  batteryLoading: boolean
  rangeLabels: string[]
  rangeIndex: number
  stats: FormattedStats | null
  statsLoading: boolean
  months: MonthGroup[]
  total: number
  page: number
  loading: boolean
  hasMore: boolean
}

function formatStats(s: ChargeRangeStats): FormattedStats {
  const enVal = s.total_energy_kwh
  return {
    chargeCount: String(s.charge_count),
    totalEnergy: enVal != null ? enVal.toFixed(0) : '--',
    totalEnergyUnit: 'kWh',
    totalCost: s.total_cost > 0 ? cost(s.total_cost) : '--',
    acCount: String(s.ac_count),
    acEnergy: kwh(s.ac_energy_kwh),
    acDuration: durationShort(s.ac_duration_min),
    dcCount: String(s.dc_count),
    dcEnergy: kwh(s.dc_energy_kwh),
    dcDuration: durationShort(s.dc_duration_min),
  }
}

function formatBattery(s: BatteryHealthSummary): FormattedBattery | null {
  if (s.original_capacity_kwh <= 0) return null
  const lossPct = (100 - s.health_pct).toFixed(1) + '%'
  const ARC_DEG = 300
  const fillDeg = Math.min(s.health_pct, 100) / 100 * ARC_DEG
  const accent = s.health_pct >= 95 ? '#44FF88' : s.health_pct >= 90 ? '#FFD030' : '#FF4444'
  const track = 'rgba(255,255,255,0.08)'
  const startAngle = 180 + (360 - ARC_DEG) / 2
  const gaugeBg = `conic-gradient(from ${startAngle}deg, ${accent} 0deg, ${accent} ${fillDeg}deg, ${track} ${fillDeg}deg, ${track} ${ARC_DEG}deg, transparent ${ARC_DEG}deg)`
  return {
    healthPct: s.health_pct.toFixed(1) + '%',
    gaugeColor: accent,
    gaugeBg,
    originalCapacity: s.original_capacity_kwh.toFixed(1) + ' kWh',
    currentCapacity: s.current_capacity_kwh.toFixed(1) + ' kWh',
    capacityLoss: s.capacity_loss_kwh.toFixed(1) + ' kWh',
    capacityLossPct: lossPct,
    originalRange: km(s.original_range_km),
    currentRange: km(s.current_range_km),
    rangeLoss: km(s.range_loss_km),
    rangeLossPct: lossPct,
  }
}

function formatTime(dateStr: string | undefined | null): string {
  if (!dateStr) return '--'
  const d = new Date(dateStr)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

function buildDisplayItem(c: ChargingProcessInfo): ChargeDisplayItem {
  const dt = new Date(c.start_date)
  const mm = String(dt.getMonth() + 1).padStart(2, '0')
  const dd = String(dt.getDate()).padStart(2, '0')
  const dateKey = `${dt.getFullYear()}-${mm}-${dd}`
  const monthKey = `${dt.getFullYear()}-${mm}`

  return {
    ...c,
    displayDate: dd,
    displayMonth: `${dt.getFullYear()}.${dt.getMonth() + 1}`,
    displayWeekday: '周' + WEEKDAYS[dt.getDay()],
    displayStartTime: formatTime(c.start_date),
    displayEndTime: formatTime(c.end_date),
    displayEnergy: kwh(c.charge_energy_added),
    displayBatteryChange: c.start_battery_level != null && c.end_battery_level != null
      ? `${c.start_battery_level}%→${c.end_battery_level}%`
      : '--',
    displayDuration: duration(c.duration_min),
    displayCost: cost(c.cost),
    displayEfficiency: c.efficiency != null ? (c.efficiency * 100).toFixed(0) + '%' : '--',
    dateKey,
    monthKey,
  }
}

function flatItemsFromMonths(months: MonthGroup[]): ChargeDisplayItem[] {
  const result: ChargeDisplayItem[] = []
  for (const m of months) {
    for (const d of m.days) {
      result.push(...d.items)
    }
  }
  return result
}

function buildMonths(items: ChargeDisplayItem[]): MonthGroup[] {
  const months: MonthGroup[] = []
  for (const item of items) {
    let month = months[months.length - 1]
    if (!month || month.monthKey !== item.monthKey) {
      month = { monthKey: item.monthKey, monthLabel: item.displayMonth, days: [] }
      months.push(month)
    }
    let day = month.days[month.days.length - 1]
    if (!day || day.dateKey !== item.dateKey) {
      day = { dateKey: item.dateKey, dateLabel: item.displayDate, weekdayLabel: item.displayWeekday, items: [] }
      month.days.push(day)
    }
    day.items.push(item)
  }
  return months
}

Page({
  data: {
    teslaBound: false,
    battery: null,
    batteryLoading: false,
    rangeLabels: RANGE_OPTIONS.map((o) => o.label),
    rangeIndex: 1,
    stats: null,
    statsLoading: false,
    months: [] as MonthGroup[],
    total: 0,
    page: 1,
    loading: false,
    hasMore: true,
  } as PageData,

  onLoad() {
    onLogin(() => {
      const bound = isTeslaBound()
      this.setData({ teslaBound: bound })
      if (bound) {
        this.loadBattery()
        this.loadStats()
        this.loadCharges(true)
      }
    })
  },

  onPullDownRefresh() {
    this.setData({ page: 1, hasMore: true } as Partial<PageData>, () => {
      Promise.all([
        this.loadBattery(),
        this.loadStats(),
        this.loadCharges(true),
      ]).finally(() => wx.stopPullDownRefresh())
    })
  },

  onReachBottom() {
    if (!this.data.hasMore || this.data.loading) return
    this.loadCharges(false)
  },

  onRangeChange(e: WechatMiniprogram.PickerChange) {
    const idx = Number(e.detail.value)
    if (idx === this.data.rangeIndex) return
    this.setData({ rangeIndex: idx })
    this.loadStats()
  },

  async loadBattery() {
    this.setData({ batteryLoading: true })
    try {
      const s = await getBatteryHealthSummary({ silent: true })
      this.setData({ battery: formatBattery(s) })
    } catch {
      this.setData({ battery: null })
    } finally {
      this.setData({ batteryLoading: false })
    }
  },

  async loadStats() {
    const { from, to } = getDateRange(RANGE_OPTIONS[this.data.rangeIndex].key)
    this.setData({ statsLoading: true })
    try {
      const s = await getChargeRangeStats(from, to, { silent: true })
      this.setData({ stats: formatStats(s) })
    } catch {
      this.setData({ stats: null })
    } finally {
      this.setData({ statsLoading: false })
    }
  },

  async loadCharges(refresh: boolean) {
    if (this.data.loading) return
    const { page, months, hasMore } = this.data
    if (!refresh && !hasMore) return

    this.setData({ loading: true })

    try {
      const res = await listCharges(refresh ? 1 : page, PAGE_SIZE) as ListChargesResp
      const rawCharges = res.charges || []
      const existingItems = refresh ? [] : flatItemsFromMonths(months)

      const formatted: ChargeDisplayItem[] = rawCharges.map((c) => {
        return buildDisplayItem(c)
      })

      const allItems = [...existingItems, ...formatted]
      const newPage = refresh ? 2 : page + 1
      const newTotal = res.total || 0
      const newHasMore = allItems.length < newTotal

      this.setData({
        months: buildMonths(allItems),
        total: newTotal,
        page: newPage,
        hasMore: newHasMore,
      } as Partial<PageData>)
    } catch (err: unknown) {
      wx.showToast({
        title: (err as Error).message || '加载失败',
        icon: 'none',
      })
      if (refresh) this.setData({ hasMore: false })
    } finally {
      this.setData({ loading: false })
    }
  },

  onChargeTap(e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id as string | undefined
    if (id) {
      wx.navigateTo({ url: `/pages/charges/detail?id=${id}` })
    }
  },

  onGoBind() {
    wx.navigateTo({ url: '/pages/tesla-bind/tesla-bind' })
  },
})
