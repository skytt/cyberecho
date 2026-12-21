import { listDrives, getDriveRangeStats } from '../../utils/api'
import { km, kwh, duration, durationParts } from '../../utils/format'
import { onLogin, isTeslaBound } from '../../utils/auth'

const PAGE_SIZE = 20

const RANGE_OPTIONS = [
  { key: '7d', label: '近一周' },
  { key: '1m', label: '近一个月' },
  { key: '3m', label: '近三个月' },
  { key: '6m', label: '近半年' },
  { key: '1y', label: '近一年' },
]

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
  driveCount: string
  distance: string
  distanceUnit: string
  duration: string
  durationPart1: string
  durationUnit1: string
  durationPart2: string
  durationUnit2: string
  energy: string
  energyUnit: string
  consumption: string
  consumptionUnit: string
}

const WEEKDAYS = ['日', '一', '二', '三', '四', '五', '六']

interface DriveDisplayItem extends DriveInfo {
  displayDate: string
  displayMonth: string
  displayYear: string
  displayWeekday: string
  displayStartTime: string
  displayEndTime: string
  displayDuration: string
  displayDistance: string
  displayBatteryChange: string
  displayEnergy: string
  dateKey: string
  monthKey: string
}

interface DateGroup {
  dateKey: string
  dateLabel: string
  weekdayLabel: string
  items: DriveDisplayItem[]
}

interface MonthGroup {
  monthKey: string
  monthLabel: string
  days: DateGroup[]
}

interface PageData {
  teslaBound: boolean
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

function formatStats(s: DriveRangeStats): FormattedStats {
  const distVal = s.total_distance_km
  const enVal = s.total_energy_used_kwh
  const conVal = s.avg_consumption_wh_per_km
  const durParts = durationParts(s.total_duration_min)
  const dur = s.total_duration_min
  let durPart1 = '--', durUnit1 = '', durPart2 = '', durUnit2 = ''
  if (dur != null) {
    if (dur < 60) { durPart1 = String(dur); durUnit1 = '分' }
    else {
      const h = Math.floor(dur / 60); const m = dur % 60
      durPart1 = String(h); durUnit1 = '时'
      if (m > 0) { durPart2 = String(m); durUnit2 = '分' }
    }
  }
  return {
    driveCount: String(s.drive_count),
    distance: distVal != null ? distVal.toFixed(0) : '--',
    distanceUnit: 'km',
    duration: durationShort(s.total_duration_min),
    durationPart1: durPart1,
    durationUnit1: durUnit1,
    durationPart2: durPart2,
    durationUnit2: durUnit2,
    energy: enVal != null ? enVal.toFixed(0) : '--',
    energyUnit: 'kWh',
    consumption: conVal > 0 ? conVal.toFixed(0) : '--',
    consumptionUnit: 'Wh/km',
  }
}

function formatTime(dateStr: string | undefined | null): string {
  if (!dateStr) return '--'
  const d = new Date(dateStr)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

function buildDisplayItem(d: DriveInfo): DriveDisplayItem {
  const batteryUsed = d.start_battery_level != null && d.end_battery_level != null
    ? d.start_battery_level - d.end_battery_level
    : null
  const dt = new Date(d.start_date)
  const mm = String(dt.getMonth() + 1).padStart(2, '0')
  const dd = String(dt.getDate()).padStart(2, '0')
  const dateKey = `${dt.getFullYear()}-${mm}-${dd}`
  const monthKey = `${dt.getFullYear()}-${mm}`

  return {
    ...d,
    displayDate: dd,
    displayMonth: `${dt.getFullYear()}.${dt.getMonth() + 1}`,
    displayYear: String(dt.getFullYear()),
    displayWeekday: '周' + WEEKDAYS[dt.getDay()],
    displayStartTime: formatTime(d.start_date),
    displayEndTime: formatTime(d.end_date),
    displayDuration: duration(d.duration_min),
    displayDistance: km(d.distance),
    displayBatteryChange: batteryUsed != null ? `${d.start_battery_level}%→${d.end_battery_level}%` : '--',
    displayEnergy: kwh(d.energy_used_kwh),
    dateKey,
    monthKey,
  }
}

function flatItemsFromMonths(months: MonthGroup[]): DriveDisplayItem[] {
  const result: DriveDisplayItem[] = []
  for (const m of months) {
    for (const d of m.days) {
      result.push(...d.items)
    }
  }
  return result
}

function buildMonths(items: DriveDisplayItem[]): MonthGroup[] {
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
        this.loadStats()
        this.loadDrives(true)
      }
    })
  },

  onPullDownRefresh() {
    this.setData({ page: 1, hasMore: true } as Partial<PageData>, () => {
      Promise.all([
        this.loadStats(),
        this.loadDrives(true),
      ]).finally(() => wx.stopPullDownRefresh())
    })
  },

  onReachBottom() {
    if (!this.data.hasMore || this.data.loading) return
    this.loadDrives(false)
  },

  onRangeChange(e: WechatMiniprogram.PickerChange) {
    const idx = Number(e.detail.value)
    if (idx === this.data.rangeIndex) return
    this.setData({ rangeIndex: idx })
    this.loadStats()
  },

  async loadStats() {
    const { from, to } = getDateRange(RANGE_OPTIONS[this.data.rangeIndex].key)
    this.setData({ statsLoading: true })
    try {
      const s = await getDriveRangeStats(from, to, 'brief', { silent: true })
      this.setData({ stats: formatStats(s) })
    } catch {
      this.setData({ stats: null })
    } finally {
      this.setData({ statsLoading: false })
    }
  },

  async loadDrives(refresh: boolean) {
    if (this.data.loading) return
    const { page, months, hasMore } = this.data
    if (!refresh && !hasMore) return

    this.setData({ loading: true })

    try {
      const res = await listDrives(refresh ? 1 : page, PAGE_SIZE) as ListDrivesResp
      const rawDrives = res.drives || []
      const existingItems = refresh ? [] : flatItemsFromMonths(months)

      const formatted: DriveDisplayItem[] = rawDrives.map((d) => {
        return buildDisplayItem(d)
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

  onDriveTap(e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id as string | undefined
    if (id) {
      wx.navigateTo({ url: `/pages/drives/detail?id=${id}` })
    }
  },

  onGoBind() {
    wx.navigateTo({ url: '/pages/tesla-bind/tesla-bind' })
  },
})
