import { getCarSummary, getTodayStats } from '../../utils/api'
import { km, kwh, temp, pressure, duration, durationParts } from '../../utils/format'
import { onLogin, isTeslaBound } from '../../utils/auth'

const STATE_LABELS: Record<string, string> = {
  online: '在线',
  asleep: '睡眠',
  offline: '离线',
  driving: '行驶中',
  charging: '充电中',
  updating: '更新中',
}

interface FormattedSummary {
  state_label: string
  battery_level: number | undefined
  rated_range_km: string
  charger_power: string
  charger_voltage: string
  charger_current: string
  charge_energy_added: string
  inside_temp: string
  outside_temp: string
  tpms_fl: string
  tpms_fr: string
  tpms_rl: string
  tpms_rr: string
  odometer: string
  version: string
  since: string
}

interface FormattedToday {
  distance: string
  duration: string
  durationPart1: string   // e.g. "38" or "1"
  durationUnit1: string   // e.g. "分"  or "时"
  durationPart2: string   // e.g. ""    or "12"
  durationUnit2: string   // e.g. ""    or "分"
  energy: string
  consumption: string
  peak_power: string
  avg_power: string
  charge_energy: string
  drive_count: string
  charge_count: number
  // unit labels for stat-unit display
  distanceUnit: string
  energyUnit: string
  consumptionUnit: string
  peakPowerUnit: string
  chargeEnergyUnit: string
}

interface ChargeSinceLast {
  kmSinceLast: string
  consumptionSinceLast: string
}

interface IndexData {
  teslaBound: boolean
  summary: CarSummary | null
  formatted: FormattedSummary | null
  today: FormattedToday | null
  chargeStats: ChargeSinceLast | null
  loading: boolean
}

function formatSince(val: string | number | undefined | null): string {
  if (val == null) return '--'
  if (typeof val === 'number') return duration(val)
  const d = new Date(val)
  if (isNaN(d.getTime())) return '--'
  const min = Math.floor((Date.now() - d.getTime()) / 60000)
  return duration(min)
}

function buildFormatted(s: CarSummary): FormattedSummary {
  const ch = s.charging
  return {
    state_label: STATE_LABELS[s.state] || s.state,
    battery_level: s.battery_level,
    rated_range_km: km(s.rated_range_km),
    charger_power: ch?.charger_power != null ? ch.charger_power + ' kW' : '--',
    charger_voltage: ch?.charger_voltage != null ? ch.charger_voltage + ' V' : '--',
    charger_current: ch?.charger_current != null ? ch.charger_current + ' A' : '--',
    charge_energy_added: kwh(ch?.charge_energy_added),
    inside_temp: temp(s.inside_temp),
    outside_temp: temp(s.outside_temp),
    tpms_fl: pressure(s.tpms_pressure_fl,false),
    tpms_fr: pressure(s.tpms_pressure_fr,false),
    tpms_rl: pressure(s.tpms_pressure_rl,false),
    tpms_rr: pressure(s.tpms_pressure_rr,false),
    odometer: s.odometer != null ? s.odometer.toFixed(0).replace(/\B(?=(\d{3})+(?!\d))/g, ',') : '--',
    version: s.version || '--',
    since: formatSince(s.since),
  }
}

function buildToday(s: DriveRangeStats): FormattedToday {
  const distVal = s.total_distance_km
  const enVal = s.total_energy_used_kwh
  const conVal = s.avg_consumption_wh_per_km
  const peakVal = s.peak_power_kw
  const chargeEnVal = s.charge_energy_added_kwh
  const dur = s.total_duration_min
  let durationPart1 = '--'
  let durationUnit1 = ''
  let durationPart2 = ''
  let durationUnit2 = ''
  if (dur != null) {
    if (dur < 60) {
      durationPart1 = String(dur)
      durationUnit1 = '分'
    } else {
      const h = Math.floor(dur / 60)
      const m = dur % 60
      durationPart1 = String(h)
      durationUnit1 = '时'
      if (m > 0) {
        durationPart2 = String(m)
        durationUnit2 = '分'
      }
    }
  }
  return {
    distance: distVal != null ? distVal.toFixed(1) : '--',
    distanceUnit: 'km',
    duration: duration(dur),
    durationPart1,
    durationUnit1,
    durationPart2,
    durationUnit2,
    energy: enVal != null ? enVal.toFixed(1) : '--',
    energyUnit: 'kWh',
    consumption: conVal > 0 ? conVal.toFixed(0) : '--',
    consumptionUnit: 'Wh/km',
    peak_power: peakVal ? String(peakVal) : '--',
    peakPowerUnit: 'kW',
    avg_power: s.avg_power_kw ? s.avg_power_kw.toFixed(1) + ' kW' : '--',
    charge_energy: chargeEnVal != null ? chargeEnVal.toFixed(1) : '--',
    chargeEnergyUnit:chargeEnVal!=null? 'kWh':"",
    drive_count: String(s.drive_count || 0),
    charge_count: s.charge_count || 0,
  }
}

function buildChargeStats(s: CarSummary): ChargeSinceLast | null {
  const kmVal = s.km_since_last_charge
  const conVal = s.consumption_since_last_wh_per_km
  if (kmVal === undefined && conVal === undefined) return null
  return {
    kmSinceLast: kmVal != null ? kmVal.toFixed(0) : '',
    consumptionSinceLast: conVal != null ? conVal.toFixed(0) : '',
  }
}

Page<IndexData, Record<string, unknown>>({
  data: {
    teslaBound: false,
    summary: null,
    formatted: null,
    today: null,
    chargeStats: null,
    loading: true,
  },

  onShow() {
    onLogin(() => {
      this.setData({ teslaBound: isTeslaBound() })
      if (isTeslaBound()) {
        this.refresh()
      } else {
        this.setData({ loading: false })
      }
    })
  },

  onPullDownRefresh() {
    this.refresh().finally(() => wx.stopPullDownRefresh())
  },

  refresh() {
    this.setData({ loading: true })
    return Promise.all([
      getCarSummary().then((summary) => {
        this.setData({ summary, formatted: buildFormatted(summary), chargeStats: buildChargeStats(summary) })
      }),
      getTodayStats({ silent: true }).then((stats) => {
        this.setData({ today: buildToday(stats) })
      }).catch(() => {}),
    ]).finally(() => {
      this.setData({ loading: false })
    })
  },

  onRetry() {
    this.refresh()
  },

  onGoBind() {
    wx.navigateTo({ url: '/pages/tesla-bind/tesla-bind' })
  },
})
